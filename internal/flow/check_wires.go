package flow

import (
	"cmp"
	"slices"
	"strconv"
	"strings"

	"localai/internal/lang"
)

func (s *step) input(id string) *input {
	for _, in := range s.inputs {
		if in.id == id && in.port.Repeat == 0 {
			return in
		}
		if _, ok := repeated(in.port, id); ok {
			return in
		}
	}
	if s.def == nil {
		return nil
	}
	if x := s.def.setting(id); x != nil && x.Portable && shown(x, s.settings) {
		in := &input{id: id, title: lang.T(x.Title), set: x}
		s.inputs = append(s.inputs, in)
		return in
	}
	return nil
}

// wires ties the edges to the ports.
func (c *checker) wires() {
	seen, taken := map[Edge]bool{}, map[[2]string]bool{}
	for _, e := range c.w.Edges {
		from, to := c.steps[e.From], c.steps[e.To]
		if from == nil || to == nil {
			if !c.broken {
				here, port := e.To, e.In
				if to == nil {
					here, port = e.From, e.Out
				}
				c.say(here, port, Fail("wire_node"), false)
			}
			continue
		}
		if seen[e] {
			c.say(e.To, e.In, Fail("wire_duplicate"), false)
			continue
		}
		seen[e] = true
		if from.def != nil && !from.gives(e.Out) {
			c.say(e.From, e.Out, Fail("wire_port", "port", e.Out), false)
			continue
		}
		if to.def == nil { // its ports are not known, and it is a problem already
			continue
		}
		in := to.input(e.In)
		if in == nil {
			c.say(e.To, e.In, Fail("wire_port", "port", e.In), false)
			continue
		}
		if spot := [2]string{e.To, e.In}; !in.port.List {
			if taken[spot] {
				c.say(e.To, e.In, Fail("port_taken"), false)
				continue
			}
			taken[spot] = true
		}
		in.wires = append(in.wires, e)
	}
	for _, s := range c.steps {
		for _, in := range s.inputs {
			if in.port.Repeat > 0 { // the numbers of the ports give the order
				slices.SortStableFunc(in.wires, func(a, b Edge) int {
					x, _ := repeated(in.port, a.In)
					y, _ := repeated(in.port, b.In)
					return cmp.Compare(x, y)
				})
			}
		}
	}
}

func (s *step) gives(out string) bool {
	return out == errorPort && s.policy().OnError == Branch || slices.ContainsFunc(s.def.Outputs, func(o Output) bool { return o.ID == out })
}

// Repeated reads the number in the name of a port that a node has several times, as in "t_2".
func (p Port) Repeated(id string) (int, bool) { return repeated(p, id) }

// repeated reads the number in the name of a repeated port, as in "t_2".
func repeated(p Port, id string) (int, bool) {
	tail, ok := strings.CutPrefix(id, p.ID+"_")
	n, err := strconv.Atoi(tail)
	return n, p.Repeat > 0 && ok && err == nil && n >= 1 && n <= maxRepeat && strconv.Itoa(n) == tail
}
