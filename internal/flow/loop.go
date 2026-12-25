package flow

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

func (e *Engine) loop() {
	for {
		later := e.expire()
		ctx, stop := context.WithCancelCause(e.life)
		run := e.take(stop)
		if run == "" {
			stop(nil)
			var due <-chan time.Time
			if !later.IsZero() {
				due = time.After(max(time.Until(later), 0) + time.Second) // times are stored in whole seconds
			}
			select {
			case <-e.bell:
			case <-due:
			case <-e.life.Done():
				return
			}
			continue
		}
		e.serve(ctx, run)
		stop(nil)
	}
}

// take takes the first run of the queue.
func (e *Engine) take(stop context.CancelCauseFunc) string {
	e.turn.Lock()
	defer e.turn.Unlock()
	if e.shut || len(e.queue) == 0 {
		return ""
	}
	e.now, e.stop = e.queue[0], stop
	e.queue = e.queue[1:]
	return e.now
}

func (e *Engine) serve(ctx context.Context, run string) {
	i, err := e.onePass(ctx, run)
	keep := context.WithoutCancel(ctx)
	e.turn.Lock()
	defer e.turn.Unlock()
	e.now = ""
	if i.ID == "" {
		return // the run is gone
	}
	h := halt{}
	switch {
	case errors.As(err, &h): // the reason counts, also when the person pressed stop meanwhile
		err = e.settle(keep, i, "failed", h.Code)
	case ctx.Err() != nil && (err != nil || i.State == "waiting_confirm"):
		if errors.Is(context.Cause(ctx), errClosing) {
			if err == nil { // it only waits for the person, and can go on doing so
				err = e.settle(keep, i, "waiting_confirm", "")
				break
			}
			err = e.settle(keep, i, "interrupted", "")
			break
		}
		err = e.settle(keep, i, "cancelled", "")
	case err != nil:
		code := asFailure(err).Code
		if storageFull(err) {
			code = "disk_full"
		}
		err = e.settle(keep, i, "failed", code)
	case i.State == "waiting_confirm":
		var ready int
		err = e.db.QueryRowContext(keep, `SELECT count(*) FROM run_ask a JOIN run_item r USING (run_id, node_id, item) WHERE a.run_id = ? AND a.answer_json IS NOT NULL AND r.state = 'asking'`, i.ID).Scan(&ready)
		if err == nil && ready > 0 { // answered while other nodes were still running
			err = e.requeue(keep, i)
			break
		}
		err = errors.Join(err, e.settle(keep, i, "waiting_confirm", ""))
	default:
		err = e.settle(keep, i, "done", i.Code)
	}
	if err != nil { // the database cannot be written; at the next start the run shows as cut off
		i.State = "interrupted"
		e.tell(i)
	}
}

// onePass runs what can run now. The state of the result is waiting_confirm or done; an error says why it ended early.
func (e *Engine) onePass(ctx context.Context, run string) (RunInfo, error) {
	keep := context.WithoutCancel(ctx)
	i, o, err := e.run(keep, run)
	if err != nil {
		return RunInfo{}, err
	}
	if _, err := e.db.ExecContext(keep, `UPDATE run SET state = 'running', started_at = coalesce(started_at, ?) WHERE id = ?`, time.Now().Unix(), run); err != nil {
		return i, err
	}
	i.State, i.Code = "running", ""
	e.tell(i)
	w, err := e.Get(ctx, i.Workflow, i.Rev)
	if err != nil {
		return i, err
	}
	plan, _ := e.o.Nodes.Check(w)
	if plan == nil { // another version of the app knew these nodes
		return i, ErrProblems
	}
	p, err := e.newPass(ctx, i, o, plan)
	if err != nil {
		return i, err
	}
	err = p.run(ctx)
	i.Progress = p.info.Progress
	if err != nil {
		return i, err
	}
	switch i.State = "done"; {
	case p.asking:
		i.State = "waiting_confirm"
	case p.failures > 0:
		i.Code = "partial"
	}
	return i, nil
}

// settle writes the state a run stops in. e.turn is held.
func (e *Engine) settle(ctx context.Context, i RunInfo, state, code string) error {
	var ended any
	switch state {
	case "done", "failed", "cancelled":
		ended = time.Now().Unix()
	}
	if state == "done" {
		i.Progress = 1
	}
	i.State, i.Code = state, code
	err := e.tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `UPDATE run_node SET state = 'waiting' WHERE run_id = ? AND state = 'running'`, i.ID); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `UPDATE run SET state = ?, error_code = nullif(?, ''), progress = ?, finished_at = ? WHERE id = ?`, state, code, i.Progress, ended, i.ID)
		return err
	})
	if err == nil {
		e.tell(i)
	}
	return err
}

// expire answers questions that waited too long, and returns when the next one is due.
func (e *Engine) expire() time.Time {
	type late struct {
		place
		run string
		due int64
	}
	var list []late
	rows, err := e.db.QueryContext(e.life, `SELECT a.run_id, a.node_id, a.item, a.due_at FROM run_ask a JOIN run r ON r.id = a.run_id WHERE a.answer_json IS NULL AND a.due_at IS NOT NULL AND r.state = 'waiting_confirm' ORDER BY a.due_at`)
	if err != nil {
		return time.Time{}
	}
	for rows.Next() {
		var l late
		if rows.Scan(&l.run, &l.node, &l.item, &l.due) == nil {
			list = append(list, l)
		}
	}
	_ = rows.Close()
	for _, l := range list {
		if due := time.Unix(l.due, 0); due.After(time.Now()) {
			return due
		}
		q, err := e.open(e.life, l.run, l.node, l.item)
		if err == nil {
			_ = e.answer(e.life, l.run, l.node, l.item, Reply{OK: q.Late == LateUse, Late: true})
		}
	}
	return time.Time{}
}
