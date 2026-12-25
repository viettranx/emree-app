package flow

import (
	"context"
	"slices"
)

// pass goes once through the nodes of a run. What an earlier pass of the same run did is taken over from the database, so a run that waited or was cut off goes on where it was.
type pass struct {
	e        *Engine
	plan     *Plan
	info     RunInfo
	o        StartOptions
	pins     map[string]outputs
	nodes    map[string]NodeState // from an earlier pass
	items    map[place]itemRow    // the same
	replies  map[place]Reply
	replyTo  map[place]string
	out      map[string]outputs
	good     map[string]bool // gave something
	asking   bool
	failures int
	first    *Failure
	bytes    int   // what all nodes gave so far; it is in memory
	room     int64 // bytes of files that nodes may still make
}

// halt ends a run because of one node.
type halt struct{ *Failure }

func (h halt) Unwrap() error { return h.Failure }

func (e *Engine) newPass(ctx context.Context, info RunInfo, o StartOptions, plan *Plan) (*pass, error) {
	p := &pass{e: e, plan: plan, info: info, o: o, out: map[string]outputs{}, good: map[string]bool{}, room: maxMade}
	var err error
	if p.pins, err = e.pins(ctx, info.Workflow); err != nil {
		return nil, err
	}
	for id, v := range p.pins {
		if s := plan.byID[id]; s == nil || !s.takesPin(v) {
			delete(p.pins, id)
		}
	}
	if p.nodes, err = e.nodes(ctx, info.ID); err != nil {
		return nil, err
	}
	if p.items, err = e.items(ctx, info.ID); err != nil {
		return nil, err
	}
	p.replies, p.replyTo, err = e.replies(ctx, info.ID)
	return p, err
}

// takesPin says whether stored outputs still have the shape that the nodes behind expect.
func (s *step) takesPin(v outputs) bool {
	if s.Disabled != "" {
		return false
	}
	for id, t := range s.outs {
		if x, ok := v[id]; ok && !x.fits(t) {
			return false
		}
	}
	return true
}

func (p *pass) run(ctx context.Context) error {
	goals := p.plan.goals(p.o.Until)
	todo := p.plan.need(goals, func(s *step) bool { return p.pins[s.ID] != nil })
	for i, s := range todo {
		if ctx.Err() != nil {
			return context.Cause(ctx)
		}
		if err := p.node(ctx, s); err != nil {
			return err
		}
		p.info.Progress = float64(i+1) / float64(len(todo))
		if _, err := p.e.db.ExecContext(ctx, `UPDATE run SET progress = ? WHERE id = ?`, p.info.Progress, p.info.ID); err != nil {
			return err
		}
		p.e.tell(p.info)
	}
	if p.failures > 0 && !p.asking && !slices.ContainsFunc(goals, func(id string) bool { return p.good[id] }) {
		return halt{p.first}
	}
	return nil
}

// arrived is what came to an input. For a mapped one it is the list to go through.
type arrived struct {
	*input
	v    Value
	from []string
}

func (p *pass) arrive(s *step, in *input) arrived {
	a := arrived{input: in}
	if !in.port.gathers() || in.mapped {
		e := in.wires[0]
		a.v = p.out[e.From][e.Out]
		if in.port.Named {
			a.from = []string{p.title(e.From)}
		}
		return a
	}
	a.v = ListValue()
	for _, e := range in.wires {
		v := p.out[e.From][e.Out]
		items := []Value{v}
		if v.List {
			items = v.Items
		}
		for _, x := range items {
			a.v.Items = append(a.v.Items, x)
			if in.port.Named && x.Gap == "" {
				a.from = append(a.from, p.title(e.From))
			}
		}
	}
	return a
}

func (p *pass) title(node string) string { return p.plan.byID[node].title() }

func (p *pass) node(ctx context.Context, s *step) error {
	st := NodeState{Node: s.ID, State: "running"}
	if v := p.pins[s.ID]; v != nil {
		p.good[s.ID] = true
		return p.finish(ctx, s, st, "pinned", s.full(v, GapBranch))
	}
	if s.Disabled != "" {
		return p.finish(ctx, s, st, map[string]string{Off: "off", Bypass: "bypassed"}[s.Disabled], p.passOn(s))
	}
	var ins []arrived
	var wait Gap
	for _, in := range s.inputs {
		if len(in.wires) == 0 {
			continue
		}
		a := p.arrive(s, in)
		// Without the list to go through, nothing is known about the things in it.
		if in.mapped && a.v.Gap != "" {
			if !in.optional() || a.v.Gap == GapFailed || a.v.Gap == GapAsking {
				wait = worse(wait, a.v.Gap)
			}
			continue
		}
		ins = append(ins, a)
	}
	if wait != "" {
		st.Reason = wait
		state := "skipped"
		if wait == GapAsking {
			state = "waiting"
		}
		return p.finish(ctx, s, st, state, s.full(nil, wait))
	}
	calls, misfit := 1, (*Failure)(nil)
	if s.mapped {
		calls, misfit = length(ins)
		if misfit == nil {
			st.Items = &calls
		} else {
			calls = 1
		}
	}
	if err := p.save(ctx, st); err != nil {
		return err
	}
	parts, err := p.calls(ctx, s, &st, ins, calls, misfit)
	if err != nil {
		if st.Failed > 0 { // the end of the run is this node's doing
			_ = p.finish(context.WithoutCancel(ctx), s, st, "failed", nil)
		}
		return err
	}
	if p.bytes += parts.bytes; p.bytes > maxRun { // a small file can make a text double at every node
		return halt{Fail("value_too_big")}
	}
	out := outputs{}
	for id := range s.each {
		if !s.mapped {
			out[id] = parts.outs[0][id]
			continue
		}
		l := ListValue()
		for _, o := range parts.outs {
			l.Items = append(l.Items, o[id])
		}
		out[id] = l
	}
	p.good[s.ID] = st.Done > 0
	st.Reason = parts.reason
	return p.finish(ctx, s, st, parts.state(st, p.nodes[s.ID].State), out)
}
