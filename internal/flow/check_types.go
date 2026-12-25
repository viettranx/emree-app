package flow

import "slices"

// sort puts the nodes into an order in which every node comes after the ones it needs. Nodes in a loop are reported and left out.
func (c *checker) sort() []*step {
	into, from := map[string][]string{}, map[string][]string{}
	for _, n := range c.w.Nodes {
		if s := c.steps[n.ID]; s != nil && into[n.ID] == nil {
			into[n.ID], from[n.ID] = []string{}, append([]string{}, from[n.ID]...)
			for _, in := range s.inputs {
				for _, e := range in.wires {
					into[n.ID] = append(into[n.ID], e.From)
					from[e.From] = append(from[e.From], n.ID)
				}
			}
		}
	}
	order := c.peel(into, from)
	if len(order) == len(c.steps) {
		return order
	}
	done := map[string]bool{}
	for _, s := range order {
		done[s.ID] = true
	}
	// What only hangs behind a loop goes away when the same is done from the other end.
	for _, s := range c.peel(from, into) {
		done[s.ID] = true
	}
	told := map[string]bool{}
	for _, n := range c.w.Nodes {
		if done[n.ID] || told[n.ID] || c.steps[n.ID] == nil {
			continue
		}
		told[n.ID] = true
		port := ""
		for _, in := range c.steps[n.ID].inputs {
			for _, e := range in.wires {
				if !done[e.From] {
					port = e.In
				}
			}
		}
		c.say(n.ID, port, Fail("cycle"), false)
	}
	return order
}

// peel takes away nodes that need nothing that is left, in the order of the file.
func (c *checker) peel(needs, needed map[string][]string) []*step {
	left := map[string]int{}
	var ready []string
	for _, n := range c.w.Nodes {
		if _, again := left[n.ID]; again || c.steps[n.ID] == nil {
			continue
		}
		if left[n.ID] = len(needs[n.ID]); left[n.ID] == 0 {
			ready = append(ready, n.ID)
		}
	}
	var out []*step
	for ; len(ready) > 0; ready = ready[1:] {
		out = append(out, c.steps[ready[0]])
		for _, id := range needed[ready[0]] {
			if left[id]--; left[id] == 0 {
				ready = append(ready, id)
			}
		}
	}
	return out
}

// types works out what goes into and comes out of a node. An unknown type is left out, so that one mistake is not reported at every node behind it.
func (c *checker) types(s *step) {
	if s.def == nil {
		return
	}
	for _, in := range s.inputs {
		var got []Type
		for _, e := range in.wires {
			if t, ok := c.steps[e.From].outs[e.Out]; ok {
				got = append(got, t)
			}
		}
		if len(got) == 0 || len(got) != len(in.wires) {
			continue
		}
		if s.Disabled == "" && !c.accept(s, in, got) {
			continue
		}
		if s.Disabled != "" {
			in.typ = got[0]
		}
		s.mapped = s.mapped || in.mapped
	}
	if s.Disabled != "" {
		s.mapped = false
		for _, o := range s.def.Outputs {
			if in := s.handOn(o); in != nil && in.typ.Kind != "" {
				s.outs[o.ID] = in.typ
			} else if o.Kind != "" {
				s.outs[o.ID] = Type{o.Kind, depth(o.List)}
			}
		}
		return
	}
	for _, o := range s.def.Outputs {
		t := Type{o.Kind, depth(o.List || o.ListIf != "" && s.settings.On(o.ListIf))}
		if o.KindFrom != "" {
			t.Kind = Kind(s.settings.Text(o.KindFrom))
		}
		if o.SameAs != "" {
			in := s.inputs[slices.IndexFunc(s.inputs, func(in *input) bool { return in.id == o.SameAs })] // the registry made sure that it is there
			if in.typ.Kind == "" {
				continue
			}
			t.Kind = in.typ.Kind
			if in.port.Whole {
				t.Depth = in.typ.Depth
			}
		}
		c.give(s, o.ID, t)
	}
	if p := s.policy(); p.OnError == Use {
		for id, raw := range p.Value {
			t, known := s.each[id]
			if _, ok := NewValue(t.Kind, raw); known && (!ok || t.Depth > 0) {
				c.say(s.ID, "", Fail("policy_invalid"), false)
				break
			}
		}
	}
	if s.policy().OnError == Branch {
		c.give(s, errorPort, Type{Text, 0})
	}
}

func (c *checker) give(s *step, id string, t Type) {
	s.each[id] = t
	if s.mapped {
		t.Depth++
	}
	if t.Depth > maxDepth {
		c.say(s.ID, id, Fail("list_too_deep"), false)
		return
	}
	s.outs[id] = t
}

func depth(list bool) int {
	if list {
		return 1
	}
	return 0
}

// accept compares what comes through the wires with what the port takes.
func (c *checker) accept(s *step, in *input, got []Type) bool {
	takes := in.port.Kinds
	switch {
	case in.set != nil:
		takes = []Kind{portKinds[in.set.Control]}
	case in.isVar:
		takes = []Kind{Text, Number, Bool, JSON, Transcript, Table, File}
	}
	for i, t := range got {
		port := in.wires[i].In
		if !slices.Contains(takes, Any) && !slices.Contains(takes, t.Kind) {
			c.say(s.ID, port, Fail("kind_mismatch", "want", takes[0].Name(), "got", t.Kind.Name()), false)
			return false
		}
		if t.Kind != got[0].Kind {
			c.say(s.ID, port, Fail("kinds_mixed"), false)
			return false
		}
		if deep := t.Depth > 1; deep && !in.port.Whole && (!in.port.gathers() || len(got) > 1) {
			c.say(s.ID, port, Fail("list_too_deep"), false)
			return false
		}
	}
	in.typ = Type{got[0].Kind, 0}
	switch {
	case in.port.Whole:
		in.typ = got[0]
	case in.port.gathers():
		in.typ.Depth, in.mapped = 1, got[0].Depth > 1
	default:
		in.mapped = got[0].Depth > 0
	}
	return true
}

// handOn is the input that a bypassed node gives out again in the place of an output.
func (s *step) handOn(o Output) *input {
	if s.Disabled != Bypass {
		return nil
	}
	for _, in := range s.inputs {
		if len(in.wires) == 1 && in.set == nil && !in.isVar && (in.id == o.SameAs || o.SameAs == "" && in.typ.Kind == o.Kind) {
			return in
		}
	}
	return nil
}

// need returns the steps that lead to the wanted nodes, in order. Behind a node for which stop is true nothing more is needed.
func (p *Plan) need(want []string, stop func(*step) bool) []*step {
	needed := map[string]bool{}
	for _, id := range want {
		needed[id] = true
	}
	for _, s := range slices.Backward(p.steps) {
		if !needed[s.ID] || s.Disabled == Off || stop(s) {
			continue
		}
		for _, in := range s.inputs {
			for _, e := range in.wires {
				needed[e.From] = true
			}
		}
	}
	return slices.DeleteFunc(slices.Clone(p.steps), func(s *step) bool { return !needed[s.ID] })
}

// goals are the nodes a run is for: the results of the workflow, or the ends of the graph when it has none.
func (p *Plan) goals(until string) []string {
	if until != "" {
		return []string{until}
	}
	used := map[string]bool{}
	var results, ends []string
	for _, s := range slices.Backward(p.steps) {
		if s.def.Can.Result && s.Disabled == "" {
			results = append(results, s.ID)
		}
		if !used[s.ID] {
			ends = append(ends, s.ID)
		}
		for _, in := range s.inputs {
			for _, e := range in.wires {
				used[e.From] = true
			}
		}
	}
	if len(results) > 0 {
		return results
	}
	return ends
}
