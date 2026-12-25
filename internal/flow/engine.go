package flow

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"slices"
	"sync"
	"time"

	"localai/internal/scheduler"
	"localai/internal/storage"
)

var errClosing = errors.New("the app is closing")

// maxForm is the most that can be filled in for one run.
const maxForm = 4 << 20

// Options connects the engine to the rest of the app.
type Options struct {
	Store *storage.Store
	Nodes *Registry
	// Heavy is shared with everything else that loads models in the background.
	Heavy *scheduler.Slot
	// KeepBytes is how much room stored results may take. It is asked each time; nil means 2 GB.
	KeepBytes func() int64
	// Usual names the model that does the work of a role now. A result belongs to its model; nil means that all models count as one.
	Usual func(ctx context.Context, role string) string
	// MinFree is how much of the disk must stay free when a file is taken in; nil means nothing.
	MinFree func() int64
	// Emit sends the events RunEvent, NodeEvent and AskEvent. It must return quickly and must not call the engine.
	Emit func(name string, data any)
}

// RunEvent is workflow.run: a run has another state or went on.
type RunEvent struct {
	Run      string  `json:"run"`
	Workflow string  `json:"workflow"`
	State    string  `json:"state"`
	Code     string  `json:"code,omitempty"`
	Progress float64 `json:"progress"`
}

// NodeEvent is workflow.node. Fraction is how far the node itself is.
type NodeEvent struct {
	Run string `json:"run"`
	NodeState
	Fraction float64 `json:"fraction"`
}

// AskEvent is workflow.asking: the page loads the question with Questions.
type AskEvent struct {
	Run  string `json:"run"`
	Node string `json:"node"`
	Item int    `json:"item"`
}

// Engine keeps the workflows and runs them in the background, one run after the other.
type Engine struct {
	*results
	o    Options
	life context.Context
	end  context.CancelCauseFunc
	work sync.WaitGroup
	bell chan struct{}

	turn  sync.Mutex // guards the state of runs in the database together with what follows
	shut  bool
	queue []string
	now   string
	stop  context.CancelCauseFunc
}

// Open starts the engine. Runs that were cut off by the end of the app are marked and wait for the person, because a long run heats the computer.
func Open(ctx context.Context, o Options) (*Engine, error) {
	if o.KeepBytes == nil {
		o.KeepBytes = func() int64 { return defaultBytes }
	}
	if o.MinFree == nil {
		o.MinFree = func() int64 { return 0 }
	}
	if o.Usual == nil {
		o.Usual = func(context.Context, string) string { return "" }
	}
	if o.Emit == nil {
		o.Emit = func(string, any) {}
	}
	if o.Heavy == nil {
		o.Heavy = scheduler.NewSlot()
	}
	e := &Engine{results: &results{library: library{o.Store.DB, o.Store, map[string]*Workflow{}}, reg: o.Nodes, most: o.KeepBytes, held: map[string]int{}, picked: map[string]bool{}}, o: o, bell: make(chan struct{}, 1)}
	if _, err := e.db.ExecContext(ctx, `UPDATE run SET state = 'interrupted' WHERE job_id = ? AND state IN ('running', 'queued')`, Job); err != nil {
		return nil, err
	}
	if err := e.sweep(ctx); err != nil {
		return nil, err
	}
	e.life, e.end = context.WithCancelCause(context.Background())
	e.work.Go(e.loop)
	return e, nil
}

// Close stops the work and waits for it. The run in work can be resumed later.
func (e *Engine) Close() {
	e.turn.Lock()
	e.shut = true
	e.turn.Unlock()
	e.end(errClosing)
	e.work.Wait()
}

// Start puts a run of the newest version of a workflow in the queue. With the error ErrProblems the list says what to repair first.
func (e *Engine) Start(ctx context.Context, workflow string, o StartOptions) (string, []Problem, error) {
	w, err := e.Get(ctx, workflow, 0)
	if err != nil {
		return "", nil, err
	}
	plan, problems := e.o.Nodes.Check(w)
	if plan == nil {
		return "", problems, ErrProblems
	}
	if o.Until != "" && plan.byID[o.Until] == nil {
		return "", problems, ErrNoNode
	}
	for _, a := range o.Again {
		if plan.byID[a.Node] == nil {
			return "", problems, ErrNoNode
		}
	}
	options := must(o)
	if len(options) > maxForm {
		return "", problems, ErrTooBig
	}
	pins, err := e.pins(ctx, workflow)
	if err != nil {
		return "", problems, err
	}
	bad := e.form(ctx, plan, o, func(s *step) bool { v := pins[s.ID]; return v != nil && s.takesPin(v) })
	if len(bad) > 0 {
		return "", append(problems, bad...), ErrProblems
	}
	id := rand.Text()
	e.turn.Lock()
	defer e.turn.Unlock()
	if e.shut {
		return "", problems, ErrRunState
	}
	if _, err := e.db.ExecContext(ctx, `INSERT INTO run (id, job_id, origin, state, options_json, created_at, workflow_id, workflow_rev) VALUES (?, ?, 'ui', 'queued', ?, ?, ?, ?)`, id, Job, string(options), time.Now().Unix(), workflow, w.Rev); err != nil {
		return "", problems, err
	}
	// From here on the run holds the files that were chosen for it.
	e.mu.Lock()
	for _, f := range idsIn(string(options)) {
		delete(e.picked, f)
	}
	e.mu.Unlock()
	e.push(id)
	return id, problems, nil
}

// form tries out what the person filled in, so that a mistake shows before anything runs.
func (e *Engine) form(ctx context.Context, plan *Plan, o StartOptions, pinned func(*step) bool) []Problem {
	c := &checker{steps: plan.byID}
	for _, s := range plan.need(plan.goals(o.Until), pinned) {
		if !s.def.Can.Form || s.Disabled != "" || pinned(s) {
			continue
		}
		if _, err := s.def.Run(ctx, &Call{Settings: s.settings, Form: o.Form[s.ID], Try: 1, Progress: func(float64) {}, desk: &desk{r: e.results, left: new(int64)}}); err != nil {
			c.say(s.ID, "", asFailure(err), false)
		}
	}
	for id := range o.Form {
		if s := plan.byID[id]; s == nil || !s.def.Can.Form && !s.def.Can.Columns {
			c.say(id, "", Fail("form_unknown", "node", id), false)
		}
	}
	return c.problems
}

// push adds a run to the queue. e.turn is held.
func (e *Engine) push(run string) {
	e.queue = append(e.queue, run)
	e.ring()
}

func (e *Engine) ring() {
	select {
	case e.bell <- struct{}{}:
	default:
	}
}

// Resume goes on with a run that was cut off. In a run that is over, only what failed is tried again.
func (e *Engine) Resume(ctx context.Context, run string) error {
	e.turn.Lock()
	defer e.turn.Unlock()
	i, _, err := e.run(ctx, run)
	if err != nil {
		return err
	}
	again := i.State == "failed" || i.State == "done" && i.Code != ""
	if e.shut || !again && i.State != "interrupted" {
		return ErrRunState
	}
	err = e.tx(ctx, func(tx *sql.Tx) error {
		if again {
			if _, err := tx.ExecContext(ctx, `DELETE FROM run_item WHERE run_id = ? AND state = 'failed'`, run); err != nil {
				return err
			}
			// A "no" ended the run, so the question comes again.
			if _, err := tx.ExecContext(ctx, `UPDATE run_ask SET answer_json = NULL, due_at = NULL WHERE run_id = ? AND answer_json ->> '$.ok' = 0`, run); err != nil {
				return err
			}
		}
		_, err := tx.ExecContext(ctx, `UPDATE run SET state = 'queued', error_code = NULL, finished_at = NULL WHERE id = ?`, run)
		return err
	})
	if err == nil {
		e.push(run)
	}
	return err
}

// Cancel gives a run up. What is finished stays and is used by the next run.
func (e *Engine) Cancel(ctx context.Context, run string) error {
	e.turn.Lock()
	defer e.turn.Unlock()
	if run == e.now {
		e.stop(context.Canceled)
		return nil
	}
	i, _, err := e.run(ctx, run)
	if err != nil {
		return err
	}
	if !slices.Contains([]string{"queued", "waiting_confirm", "interrupted"}, i.State) {
		return ErrRunState
	}
	e.queue = slices.DeleteFunc(e.queue, func(id string) bool { return id == run })
	return e.settle(ctx, i, "cancelled", "")
}

// Answer gives the person's answer to a question. The run goes on with it.
func (e *Engine) Answer(ctx context.Context, run, node string, item int, r Reply) error {
	q, err := e.open(ctx, run, node, item)
	if err != nil {
		return err
	}
	if r, err = r.clean(q); err != nil {
		return err
	}
	return e.answer(ctx, run, node, item, r)
}

func (e *Engine) answer(ctx context.Context, run, node string, item int, r Reply) error {
	e.turn.Lock()
	defer e.turn.Unlock()
	i, _, err := e.run(ctx, run)
	if err != nil {
		return err
	}
	if !slices.Contains([]string{"running", "queued", "interrupted", "waiting_confirm"}, i.State) {
		return ErrNotAsked
	}
	res, err := e.db.ExecContext(ctx, `UPDATE run_ask SET answer_json = ? WHERE run_id = ? AND node_id = ? AND item = ? AND answer_json IS NULL`, string(must(r)), run, node, item)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n != 1 {
		return errors.Join(ErrNotAsked, err)
	}
	if i.State != "waiting_confirm" || e.shut {
		return nil // the run finds the answer when it gets there
	}
	return e.requeue(ctx, i)
}

// requeue lets a waiting run go on. e.turn is held.
func (e *Engine) requeue(ctx context.Context, i RunInfo) error {
	if _, err := e.db.ExecContext(ctx, `UPDATE run SET state = 'queued' WHERE id = ?`, i.ID); err != nil {
		return err
	}
	i.State = "queued"
	e.push(i.ID)
	e.tell(i)
	return nil
}

func (e *Engine) tell(i RunInfo) {
	e.o.Emit("workflow.run", RunEvent{i.ID, i.Workflow, i.State, i.Code, i.Progress})
}
