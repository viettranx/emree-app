package flow

import (
	"context"
	"time"
)

// passOn is what a node gives that is switched off or bypassed.
func (p *pass) passOn(s *step) outputs {
	out := outputs{}
	for _, o := range s.def.Outputs {
		out[o.ID] = gapValue(GapOff)
		if in := s.handOn(o); in != nil {
			out[o.ID] = p.out[in.wires[0].From][in.wires[0].Out]
		}
	}
	return out
}

// full gives every output a value, or the gap.
func (s *step) full(v outputs, why Gap) outputs {
	out := outputs{}
	for id := range s.outs {
		if x, ok := v[id]; ok {
			out[id] = x
		} else {
			out[id] = gapValue(why)
		}
	}
	return out
}

func worse(a, b Gap) Gap {
	for _, g := range []Gap{GapAsking, GapFailed, GapOff} {
		if a == g || b == g {
			return g
		}
	}
	return GapBranch
}

// length is the number of calls for the lists that came in. They must belong together thing by thing.
func length(ins []arrived) (int, *Failure) {
	n := -1
	for _, a := range ins {
		if !a.mapped {
			continue
		}
		if n >= 0 && len(a.v.Items) != n {
			return 0, Fail("list_length")
		}
		n = len(a.v.Items)
	}
	if n < 0 { // the only list was an optional one that did not come
		n = 1
	}
	return n, nil
}

// tally collects the calls of one node.
type tally struct {
	outs                   []outputs
	fresh, cached, resumed int // gave something: made now, known from another run, or made earlier in this one
	skipped, failed        int
	asking, blocked        int // waits for an answer itself, or for a node before it that does
	reason                 Gap
	bytes                  int
}

func (t *tally) state(n NodeState, before string) string {
	switch {
	case t.asking > 0:
		return "asking"
	case t.blocked > 0:
		return "waiting"
	case n.Done == 0 && t.failed > 0:
		return "failed"
	case n.Done == 0 && t.skipped > 0:
		return "skipped"
	case t.fresh == 0 && t.resumed > 0 && before == "cached", t.fresh == 0 && t.resumed == 0 && t.cached > 0:
		return "cached"
	}
	return "done"
}

const progressEvery = 200 * time.Millisecond

func (p *pass) calls(ctx context.Context, s *step, st *NodeState, ins []arrived, calls int, misfit *Failure) (*tally, error) {
	t := &tally{}
	var last time.Time
	report := func(done float64, now bool) {
		if now || time.Since(last) >= progressEvery {
			last = time.Now()
			p.e.o.Emit("workflow.node", NodeEvent{p.info.ID, *st, done / float64(max(calls, 1))})
		}
	}
	for i := range calls {
		if ctx.Err() != nil {
			return nil, context.Cause(ctx)
		}
		report(float64(i), i == 0)
		out, err := p.call(ctx, s, i, ins, misfit, t, func(f float64) { report(float64(i)+min(max(f, 0), 1), false) })
		st.Done, st.Failed = t.fresh+t.cached+t.resumed, t.failed
		if err != nil {
			return nil, err
		}
		t.outs = append(t.outs, out)
	}
	p.asking = p.asking || t.asking > 0
	p.failures += t.failed
	return t, nil
}

func (p *pass) save(ctx context.Context, st NodeState) error {
	return st.save(ctx, p.e.db, p.info.ID)
}

func (p *pass) finish(ctx context.Context, s *step, st NodeState, state string, out outputs) error {
	st.State = state
	p.out[s.ID] = out
	if err := p.save(ctx, st); err != nil {
		return err
	}
	p.e.o.Emit("workflow.node", NodeEvent{p.info.ID, st, 1})
	return nil
}
