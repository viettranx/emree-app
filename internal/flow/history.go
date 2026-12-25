package flow

import (
	"context"
	"database/sql"
	"errors"
	"slices"

	"localai/internal/storage"
)

func storageFull(err error) bool { return storage.IsFull(err) }

// Outputs returns what a node gave in a run, by port. The result of a workflow is at ResultPort.
func (e *Engine) Outputs(ctx context.Context, run, node string) (map[string]Value, error) {
	_, s, out, err := e.outputs(ctx, run, node)
	if err != nil {
		return nil, err
	}
	for id := range out {
		if _, ok := s.outs[id]; !ok && id != ResultPort {
			delete(out, id)
		}
	}
	return out, nil
}

func (e *Engine) outputs(ctx context.Context, run, node string) (RunInfo, *step, outputs, error) {
	i, _, err := e.run(ctx, run)
	if err != nil {
		return i, nil, nil, err
	}
	w, err := e.Get(ctx, i.Workflow, i.Rev)
	if err != nil {
		return i, nil, nil, err
	}
	plan, _ := e.o.Nodes.Check(w)
	if plan == nil {
		return i, nil, nil, ErrProblems
	}
	s := plan.byID[node]
	if s == nil {
		return i, nil, nil, ErrNoNode
	}
	nodes, err := e.nodes(ctx, run)
	if err != nil {
		return i, nil, nil, err
	}
	st := nodes[node]
	switch st.State {
	case "pinned":
		pins, err := e.pins(ctx, i.Workflow)
		if err == nil && pins[node] == nil {
			err = ErrNoResult
		}
		return i, s, pins[node], err
	case "done", "cached", "asking", "failed", "waiting", "running": // of one in work, what is finished
	default: // nothing came out
		return i, nil, nil, ErrNoResult
	}
	rows, err := e.items(ctx, run)
	if err != nil {
		return i, nil, nil, err
	}
	one := func(item int) (outputs, error) {
		r := rows[place{node, item}]
		switch r.state {
		case "done":
			out, try, err := e.load(ctx, r.hash, r.try)
			if err == nil && try == 0 {
				err = ErrNoResult
			}
			return out, err
		case "failed":
			return s.instead(r.failure), nil
		}
		return s.gaps(GapBranch), nil
	}
	if st.Items == nil {
		out, err := one(0)
		return i, s, out, err
	}
	all := outputs{}
	for n := range *st.Items {
		out, err := one(n)
		if err != nil {
			return i, nil, nil, err
		}
		for id := range s.each {
			v, ok := out[id]
			if !ok {
				v = gapValue(GapBranch)
			}
			l := all[id]
			all[id] = ListValue(append(l.Items, v)...)
		}
	}
	return i, s, all, nil
}

// Pin keeps what a node gave in a run: until Unpin it does not run again, whatever changes before it.
func (e *Engine) Pin(ctx context.Context, run, node string) error {
	i, s, out, err := e.outputs(ctx, run, node)
	if err != nil {
		return err
	}
	now, err := e.Get(ctx, i.Workflow, 0)
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(now.Nodes, func(n Node) bool { return n.ID == node && n.Type == s.Type }) {
		return ErrNoNode
	}
	return e.pin(ctx, i.Workflow, s.Node, out)
}

// Unpin lets a node run again.
func (e *Engine) Unpin(ctx context.Context, workflow, node string) error {
	return e.unpin(ctx, workflow, node)
}

// Pinned returns the nodes of a workflow that are pinned.
func (e *Engine) Pinned(ctx context.Context, workflow string) ([]string, error) {
	rows, err := e.db.QueryContext(ctx, `SELECT node_id FROM node_pin WHERE workflow_id = ? ORDER BY node_id`, workflow)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// Remove deletes a run, with the results that no other run uses.
func (e *Engine) Remove(ctx context.Context, run string) error {
	e.turn.Lock()
	defer e.turn.Unlock()
	if run == e.now {
		return ErrRunState
	}
	if _, _, err := e.run(ctx, run); err != nil {
		return err
	}
	return e.remove(ctx, run)
}

// remove does the work of Remove. e.turn is held.
func (e *Engine) remove(ctx context.Context, run string) error {
	e.queue = slices.DeleteFunc(e.queue, func(id string) bool { return id == run })
	e.mu.Lock()
	defer e.mu.Unlock()
	// The run goes last, so that a failure can be tried again.
	if err := e.drop(ctx, `DELETE FROM node_result WHERE rowid IN (SELECT n.rowid FROM node_result n JOIN run_item i ON i.input_hash = n.input_hash AND i.try = n.try WHERE i.run_id = ?1)
		AND NOT EXISTS (SELECT 1 FROM run_item i WHERE i.input_hash = node_result.input_hash AND i.try = node_result.try AND i.run_id <> ?1)`, run); err != nil {
		return err
	}
	var options string
	if err := e.db.QueryRowContext(ctx, `DELETE FROM run WHERE id = ? RETURNING options_json`, run).Scan(&options); err != nil {
		return err
	}
	return e.unlink(ctx, idsIn(options))
}

// Delete removes a workflow with its versions, runs, pins and results. While it runs, it cannot be deleted.
func (e *Engine) Delete(ctx context.Context, workflow string) error {
	e.turn.Lock()
	defer e.turn.Unlock()
	var source string
	if err := e.db.QueryRowContext(ctx, `SELECT source FROM workflow WHERE id = ?`, workflow).Scan(&source); errors.Is(err, sql.ErrNoRows) {
		return ErrNoWorkflow
	} else if err != nil {
		return err
	}
	if source == BuiltIn {
		return ErrBuiltIn
	}
	rows, err := e.db.QueryContext(ctx, `SELECT id FROM run WHERE workflow_id = ?`, workflow)
	if err != nil {
		return err
	}
	var runs []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			_ = rows.Close()
			return err
		}
		runs = append(runs, id)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if slices.Contains(runs, e.now) {
		return ErrRunState
	}
	for _, id := range runs {
		if err := e.remove(ctx, id); err != nil {
			return err
		}
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if err := e.drop(ctx, `DELETE FROM node_pin WHERE workflow_id = ?`, workflow); err != nil {
		return err
	}
	_, err = e.db.ExecContext(ctx, `DELETE FROM workflow WHERE id = ?`, workflow)
	return err
}
