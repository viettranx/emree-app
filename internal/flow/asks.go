package flow

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"time"
)

// Question is an Ask of a run that nobody has answered yet.
type Question struct {
	Run  string `json:"run"`
	Node string `json:"node"`
	Item int    `json:"item"`
	Ask
	Type    string    `json:"type"` // of the value, as in "text[]"
	AskedAt time.Time `json:"asked_at"`
	DueAt   time.Time `json:"due_at,omitzero"`
}

// storedAsk keeps the type beside the question: an empty list does not show what belongs into it.
type storedAsk struct {
	Ask
	Kind  Kind `json:"kind"`
	Depth int  `json:"depth"`
}

func (l library) ask(ctx context.Context, run string, r itemRow, a storedAsk) error {
	now := time.Now()
	var due any
	if a.Late != "" && a.Late != LateWait {
		due = now.Add(a.Wait).Unix()
	}
	return l.tx(ctx, func(tx *sql.Tx) error {
		// The same question stays as it is, so that its time goes on running.
		if _, err := tx.ExecContext(ctx, `INSERT INTO run_ask (run_id, node_id, item, input_hash, ask_json, asked_at, due_at) VALUES (?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT DO UPDATE SET input_hash = excluded.input_hash, ask_json = excluded.ask_json, answer_json = NULL, asked_at = excluded.asked_at, due_at = excluded.due_at WHERE input_hash <> excluded.input_hash`,
			run, r.node, r.item, r.hash, string(must(a)), now.Unix(), due); err != nil {
			return err
		}
		return r.save(ctx, tx, run)
	})
}

// replies returns the answers a run got, with the input each one is for.
func (l library) replies(ctx context.Context, run string) (map[place]Reply, map[place]string, error) {
	rows, err := l.db.QueryContext(ctx, `SELECT node_id, item, input_hash, answer_json FROM run_ask WHERE run_id = ? AND answer_json IS NOT NULL`, run)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	out, hashes := map[place]Reply{}, map[place]string{}
	for rows.Next() {
		var p place
		var hash, raw string
		var r Reply
		if err := rows.Scan(&p.node, &p.item, &hash, &raw); err != nil {
			return nil, nil, err
		}
		if err := json.Unmarshal([]byte(raw), &r); err != nil {
			return nil, nil, err
		}
		out[p], hashes[p] = r, hash
	}
	return out, hashes, rows.Err()
}

// Questions returns what a run wants to know. An empty id means all runs.
func (l library) Questions(ctx context.Context, run string) ([]Question, error) {
	rows, err := l.db.QueryContext(ctx, `SELECT a.run_id, a.node_id, a.item, a.ask_json, a.asked_at, coalesce(a.due_at, 0) FROM run_ask a JOIN run r ON r.id = a.run_id
		WHERE (?1 = '' OR a.run_id = ?1) AND a.answer_json IS NULL AND r.state IN ('running', 'queued', 'interrupted', 'waiting_confirm') ORDER BY a.asked_at, a.rowid`, run)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Question{}
	for rows.Next() {
		var q Question
		var raw string
		var asked, due int64
		if err := rows.Scan(&q.Run, &q.Node, &q.Item, &raw, &asked, &due); err != nil {
			return nil, err
		}
		var s storedAsk
		if err := json.Unmarshal([]byte(raw), &s); err != nil {
			return nil, err
		}
		q.Ask, q.Type, q.AskedAt = s.Ask, Type{s.Kind, s.Depth}.String(), time.Unix(asked, 0)
		if due > 0 {
			q.DueAt = time.Unix(due, 0)
		}
		out = append(out, q)
	}
	return out, rows.Err()
}

func (l library) open(ctx context.Context, run, node string, item int) (storedAsk, error) {
	var raw string
	var s storedAsk
	err := l.db.QueryRowContext(ctx, `SELECT ask_json FROM run_ask WHERE run_id = ? AND node_id = ? AND item = ? AND answer_json IS NULL`, run, node, item).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return s, ErrNotAsked
	}
	if err != nil {
		return s, err
	}
	return s, json.Unmarshal([]byte(raw), &s)
}

// clean checks an answer against its question and brings it into the stored form.
func (r Reply) clean(a storedAsk) (Reply, error) {
	out := Reply{OK: r.OK}
	if !r.OK {
		return out, nil
	}
	if r.Value != nil {
		v, ok := r.Value.clean(Type{a.Kind, a.Depth})
		if !a.Editable || !ok || v.longest() > MaxItems || len(must(v)) > MaxResult {
			return out, Fail("answer_invalid", "field", a.Question)
		}
		out.Value = &v
	}
	if len(r.Keep) > 0 {
		for i, at := range r.Keep {
			if r.Value != nil || at < 0 || at >= len(a.Value.Items) || a.Value.Items[at].Gap != "" || i > 0 && at <= r.Keep[i-1] {
				return out, Fail("answer_invalid", "field", a.Question)
			}
		}
		out.Keep = r.Keep
	}
	for _, f := range a.Fields {
		raw := r.Fields[f.ID]
		if empty(raw) {
			if f.Required {
				return out, Fail("answer_missing", "field", f.Title)
			}
			continue
		}
		if !f.accepts(raw) {
			return out, Fail("answer_invalid", "field", f.Title)
		}
		if out.Fields == nil {
			out.Fields = map[string]json.RawMessage{}
		}
		out.Fields[f.ID] = must(raw)
	}
	return out, nil
}

func (f Field) accepts(raw json.RawMessage) bool {
	switch f.Kind {
	case "number":
		_, ok := NewValue(Number, raw)
		return ok
	case "bool":
		_, ok := NewValue(Bool, raw)
		return ok
	}
	v, ok := NewValue(Text, raw)
	if !ok || len(raw) > maxText {
		return false
	}
	switch f.Kind {
	case "date":
		_, err := time.Parse(time.DateOnly, v.Text())
		return err == nil
	case "choice":
		return slices.Contains(f.Options, v.Text())
	}
	return true
}

// clean rebuilds a value that came from the page. Nothing but its data and its shape is taken over.
func (v Value) clean(t Type) (Value, bool) {
	if t.Depth == 0 {
		if v.List || v.Gap != "" {
			return Value{}, false
		}
		return NewValue(t.Kind, v.Data)
	}
	out := Value{List: true, Items: []Value{}}
	for _, i := range v.Items {
		c, ok := i.clean(Type{t.Kind, t.Depth - 1})
		if !ok {
			return Value{}, false
		}
		out.Items = append(out.Items, c)
	}
	return out, v.List
}
