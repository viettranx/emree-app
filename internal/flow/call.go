package flow

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// call does one piece of work of a node, or finds its result. An error ends the pass.
func (p *pass) call(ctx context.Context, s *step, i int, ins []arrived, misfit *Failure, t *tally, progress func(float64)) (outputs, error) {
	row := itemRow{node: s.ID, item: i}
	if misfit != nil {
		return p.fail(ctx, s, row, misfit, t)
	}
	c, gap, bad := p.fill(s, i, ins)
	if gap == GapAsking {
		t.blocked, t.reason = t.blocked+1, gap
		return s.gaps(gap), nil
	}
	if gap != "" {
		t.skipped, t.reason = t.skipped+1, worse(t.reason, gap)
		row.state, row.reason = "skipped", gap
		return s.gaps(gap), row.save(ctx, p.e.db, p.info.ID)
	}
	if bad != nil {
		return p.fail(ctx, s, row, bad, t)
	}
	row.hash = p.hash(ctx, s, c)
	if old := p.items[place{s.ID, i}]; old.hash == row.hash {
		switch old.state {
		case "done":
			out, try, err := p.e.load(ctx, row.hash, old.try)
			if err != nil {
				return nil, err
			}
			if try > 0 {
				t.resumed++
				return p.took(s, out, t), nil
			}
		case "failed":
			row = old
			return p.fail(ctx, s, row, old.failure, t)
		}
	}
	if r, ok := p.replies[place{s.ID, i}]; ok && p.replyTo[place{s.ID, i}] == row.hash {
		c.Answer = &r
	}
	if c.Answer == nil && !s.policy().Always && !p.another(s.ID, i) {
		out, try, err := p.e.load(ctx, row.hash, 0)
		if err != nil {
			return nil, err
		}
		if try > 0 {
			t.cached++
			row.state, row.try = "done", try
			return p.took(s, out, t), row.save(ctx, p.e.db, p.info.ID)
		}
	}
	var err error
	if c.Try, err = p.e.next(ctx, row.hash); err != nil {
		return nil, err
	}
	c.Progress = progress
	c.desk = &desk{r: p.e.results, run: p.info.ID, hash: row.hash, left: &p.room}
	defer func() { _ = p.e.letGo(context.WithoutCancel(ctx), c.desk.made) }() // what stays behind goes with the next start
	start := time.Now()
	out, tries, err := p.attempts(ctx, s, c, t)
	row.attempts, row.took = tries, time.Since(start)
	if err == nil {
		// Finished work is kept, also when the person pressed stop in the last moment.
		row.state, row.try = "done", c.Try
		t.fresh++
		kept := s.def.Can.Asks && c.Answer != nil
		err = p.e.put(context.WithoutCancel(ctx), row.hash, row.try, kept, out, func(tx *sql.Tx) error { return row.save(ctx, tx, p.info.ID) })
		if err == nil {
			err = p.e.makeRoom(context.WithoutCancel(ctx))
		}
		return p.took(s, out, t), err
	}
	if ctx.Err() != nil {
		return nil, context.Cause(ctx)
	}
	if ask := (*Ask)(nil); errors.As(err, &ask) && s.def.Can.Asks {
		t.asking++
		row.state = "asking"
		typ := Type{Any, 0}
		for _, in := range ins {
			if in.port.Whole {
				typ = in.typ
			}
		}
		if err := p.e.ask(ctx, p.info.ID, row, storedAsk{*ask, typ.Kind, typ.Depth}); err != nil {
			return nil, err
		}
		p.e.o.Emit("workflow.asking", AskEvent{p.info.ID, s.ID, i})
		return s.gaps(GapAsking), nil
	}
	return p.fail(ctx, s, row, asFailure(err), t)
}

// gaps is the output of one call that gave nothing.
func (s *step) gaps(why Gap) outputs {
	out := outputs{}
	for id := range s.each {
		out[id] = gapValue(why)
	}
	return out
}

// took completes the outputs of a call that went well.
func (p *pass) took(s *step, v outputs, t *tally) outputs {
	out := s.gaps(GapBranch)
	for id, x := range v {
		if _, ok := s.each[id]; ok {
			out[id] = x
			t.bytes += size(x)
		}
	}
	return out
}

func size(v Value) int {
	n := len(v.Data)
	for _, i := range v.Items {
		n += size(i)
	}
	return n
}

// fail notes a failure and does what the node says about errors.
func (p *pass) fail(ctx context.Context, s *step, row itemRow, f *Failure, t *tally) (outputs, error) {
	t.failed++
	if p.first == nil {
		p.first = f
	}
	row.state, row.failure = "failed", f
	if err := row.save(ctx, p.e.db, p.info.ID); err != nil {
		return nil, err
	}
	if f.Halt || s.policy().OnError == Stop {
		return nil, halt{f}
	}
	return s.instead(f), nil
}

// instead is what a call gives that failed.
func (s *step) instead(f *Failure) outputs {
	out := s.gaps(GapFailed)
	switch pol := s.policy(); pol.OnError {
	case Use:
		for id, raw := range pol.Value {
			if v, ok := NewValue(s.each[id].Kind, raw); ok {
				out[id] = v
			}
		}
	case Branch:
		for id := range out { // the other ways were not taken
			out[id] = gapValue(GapBranch)
		}
		out[errorPort] = TextValue(f.Message())
	}
	return out
}

func (p *pass) another(node string, item int) bool {
	for _, a := range p.o.Again {
		if a.Node == node && (a.Item == nil || *a.Item == item) {
			return true
		}
	}
	return false
}
