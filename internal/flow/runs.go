package flow

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"
)

// Job is the id of workflows in the run table.
const Job = "workflow"

// StartOptions is what the person chose for a run.
type StartOptions struct {
	Form  map[string]json.RawMessage `json:"form,omitempty"`  // by node: what was filled in
	Until string                     `json:"until,omitempty"` // only this node and what it needs; empty: all results
	Again []Again                    `json:"again,omitempty"` // make another result here, although there is one
}

// Again names a node, or one thing of its list.
type Again struct {
	Node string `json:"node"`
	Item *int   `json:"item,omitempty"`
}

// RunInfo is a run in the list. State is queued, running, waiting_confirm, interrupted, done, failed or cancelled.
type RunInfo struct {
	ID         string    `json:"id"`
	Workflow   string    `json:"workflow"`
	Rev        int       `json:"rev"`
	State      string    `json:"state"`
	Code       string    `json:"code,omitempty"`       // why it failed; "partial" when it is done with errors
	Message    string    `json:"message_vi,omitempty"` // the same for the person
	Progress   float64   `json:"progress"`
	CreatedAt  time.Time `json:"created_at"`
	FinishedAt time.Time `json:"finished_at,omitzero"`
}

// NodeState is what a run did with one node. Reason says why it was skipped or waits.
type NodeState struct {
	Node   string `json:"node"`
	State  string `json:"state"`
	Reason Gap    `json:"reason,omitempty"`
	Items  *int   `json:"items,omitempty"` // the length of the list it went through; nil when it ran once
	Done   int    `json:"done"`
	Failed int    `json:"failed"`
}

// ItemError is a thing that failed.
type ItemError struct {
	Node     string `json:"node"`
	Item     int    `json:"item"`
	Attempts int    `json:"attempts"`
	Code     string `json:"code"`
	Message  string `json:"message_vi"`
}

// RunView is a run with its nodes. A node that is not in the list has not had its turn.
type RunView struct {
	RunInfo
	Options StartOptions `json:"options"`
	Nodes   []NodeState  `json:"nodes"`
	Errors  []ItemError  `json:"errors"`
}

// itemRow is what a run knows about one call of a node.
type itemRow struct {
	node     string
	item     int
	state    string // asking, done, failed or skipped
	hash     string
	try      int
	attempts int
	failure  *Failure
	reason   Gap
	took     time.Duration
}

type execer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

func (r itemRow) save(ctx context.Context, db execer, run string) error {
	why := string(r.reason)
	if r.failure != nil {
		why = string(must(r.failure))
	}
	_, err := db.ExecContext(ctx, `INSERT INTO run_item (run_id, node_id, item, state, input_hash, try, attempts, error_json, duration_ms) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT DO UPDATE SET state = excluded.state, input_hash = excluded.input_hash, try = excluded.try, attempts = excluded.attempts, error_json = excluded.error_json, duration_ms = excluded.duration_ms`,
		run, r.node, r.item, r.state, r.hash, r.try, r.attempts, why, r.took.Milliseconds())
	return err
}

func (n NodeState) save(ctx context.Context, db execer, run string) error {
	_, err := db.ExecContext(ctx, `INSERT INTO run_node (run_id, node_id, state, reason, items, done, failed) VALUES (?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT DO UPDATE SET state = excluded.state, reason = excluded.reason, items = excluded.items, done = excluded.done, failed = excluded.failed`, run, n.Node, n.State, n.Reason, n.Items, n.Done, n.Failed)
	return err
}

const runColumns = `SELECT id, workflow_id, workflow_rev, state, coalesce(error_code, ''), progress, created_at, coalesce(finished_at, 0), options_json FROM run WHERE job_id = '` + Job + `' `

func scanRun(row interface{ Scan(...any) error }) (RunInfo, StartOptions, error) {
	var i RunInfo
	var o StartOptions
	var options string
	var made, ended int64
	err := row.Scan(&i.ID, &i.Workflow, &i.Rev, &i.State, &i.Code, &i.Progress, &made, &ended, &options)
	if errors.Is(err, sql.ErrNoRows) {
		return i, o, ErrNoRun
	}
	if err != nil {
		return i, o, err
	}
	if i.Code != "" {
		i.Message = (&Failure{Code: i.Code}).Message()
	}
	i.CreatedAt = time.Unix(made, 0)
	if ended > 0 {
		i.FinishedAt = time.Unix(ended, 0)
	}
	return i, o, json.Unmarshal([]byte(options), &o)
}

func (l library) run(ctx context.Context, id string) (RunInfo, StartOptions, error) {
	return scanRun(l.db.QueryRowContext(ctx, runColumns+`AND id = ?`, id))
}

// Runs returns the runs of a workflow, newest first. An empty id means all workflows.
func (l library) Runs(ctx context.Context, workflow string) ([]RunInfo, error) {
	rows, err := l.db.QueryContext(ctx, runColumns+`AND (?1 = '' OR workflow_id = ?1) ORDER BY created_at DESC, rowid DESC LIMIT 200`, workflow)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []RunInfo{}
	for rows.Next() {
		i, _, err := scanRun(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, i)
	}
	return out, rows.Err()
}

func (l library) nodes(ctx context.Context, run string) (map[string]NodeState, error) {
	rows, err := l.db.QueryContext(ctx, `SELECT node_id, state, reason, items, done, failed FROM run_node WHERE run_id = ?`, run)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]NodeState{}
	for rows.Next() {
		var n NodeState
		if err := rows.Scan(&n.Node, &n.State, &n.Reason, &n.Items, &n.Done, &n.Failed); err != nil {
			return nil, err
		}
		out[n.Node] = n
	}
	return out, rows.Err()
}

type place struct {
	node string
	item int
}

func (l library) items(ctx context.Context, run string) (map[place]itemRow, error) {
	rows, err := l.db.QueryContext(ctx, `SELECT node_id, item, state, input_hash, try, attempts, error_json FROM run_item WHERE run_id = ?`, run)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[place]itemRow{}
	for rows.Next() {
		var r itemRow
		var why string
		if err := rows.Scan(&r.node, &r.item, &r.state, &r.hash, &r.try, &r.attempts, &why); err != nil {
			return nil, err
		}
		if r.state == "failed" {
			r.failure = &Failure{Code: "unexpected"}
			_ = json.Unmarshal([]byte(why), r.failure)
		} else {
			r.reason = Gap(why)
		}
		out[place{r.node, r.item}] = r
	}
	return out, rows.Err()
}

// View returns a run with everything it did.
func (l library) View(ctx context.Context, id string) (RunView, error) {
	v := RunView{Nodes: []NodeState{}, Errors: []ItemError{}}
	var err error
	if v.RunInfo, v.Options, err = l.run(ctx, id); err != nil {
		return v, err
	}
	w, err := l.Get(ctx, v.Workflow, v.Rev)
	if err != nil {
		return v, err
	}
	nodes, err := l.nodes(ctx, id)
	if err != nil {
		return v, err
	}
	items, err := l.items(ctx, id)
	if err != nil {
		return v, err
	}
	for _, n := range w.Nodes { // in the order of the file, so that the page does not jump
		s, ok := nodes[n.ID]
		if !ok {
			continue
		}
		v.Nodes = append(v.Nodes, s)
		most := 1
		if s.Items != nil {
			most = max(1, *s.Items) // a list that did not fit has one error and no length
		}
		for i := range most {
			if r, ok := items[place{n.ID, i}]; ok && r.failure != nil {
				v.Errors = append(v.Errors, ItemError{n.ID, i, r.attempts, r.failure.Code, r.failure.Message()})
				if v.State == "failed" && r.failure.Code == v.Code { // here the words are known, such as the name of a column
					v.Message = r.failure.Message()
				}
			}
		}
	}
	return v, nil
}
