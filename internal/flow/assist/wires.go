package assist

import (
	"slices"
	"strings"

	"localai/internal/flow"
	"localai/internal/lang"
)

// end is one end of a wire as the model wrote it. The port may be left out.
type end struct {
	*flow.Node
	port string
}

func (d *draft) end(w *flow.Workflow, ref, port string) (end, error) {
	id, p, dotted := strings.Cut(strings.Trim(ref, " \t\r\n\"'`“”«»[]"), ".")
	if dotted && node(w, id) != nil {
		if port == "" {
			port = p
		}
		ref = id
	}
	n, err := d.find(w, ref)
	return end{n, strings.TrimSpace(port)}, err
}

// outs are the outputs that a wire may begin at.
func (d *draft) outs(e end) ([]string, error) {
	m := d.of(e.Node)
	if m == nil { // only its present wires say what it has
		if e.port != "" {
			return []string{e.port}, nil
		}
		return nil, no("App không biết loại của ô %s. Hãy ghi rõ cổng.", label(e.ID))
	}
	var all []string
	for _, o := range m.Outputs {
		if o.ID == e.port || e.port != "" && plain(o.Title) == plain(e.port) {
			return []string{o.ID}, nil
		}
		all = append(all, o.ID)
	}
	if e.port == "error" && e.Run != nil && e.Run.OnError == flow.Branch {
		return []string{"error"}, nil
	}
	if e.port != "" || len(all) == 0 {
		return nil, no("Ô %s không có cổng ra «%s». Ô này có %s.", label(e.ID), label(e.port), d.ports(e.Node))
	}
	return all, nil
}

// ins are the inputs that a wire may end at, the likely ones first. Without a named port only free ones are taken.
func (d *draft) ins(w *flow.Workflow, e end) ([]string, error) {
	taken := map[string]bool{}
	for _, x := range w.Edges {
		if x.To == e.ID {
			taken[x.In] = true
		}
	}
	m := d.of(e.Node)
	if m == nil {
		return nil, no("App không biết loại của ô %s nên không nối dây vào được.", label(e.ID))
	}
	next := func(p flow.Port) string {
		for n := 1; ; n++ {
			if id := p.ID + "_" + itoa(n); !taken[id] {
				return id
			}
		}
	}
	var likely, spare []string
	for _, p := range m.Inputs {
		_, numbered := p.Repeated(e.port)
		switch {
		case numbered, e.port == p.ID && p.Repeat == 0:
			return []string{e.port}, nil
		case e.port == p.ID || e.port != "" && plain(e.port) == plain(p.Title):
			if p.Repeat > 0 {
				return []string{next(p)}, nil
			}
			return []string{p.ID}, nil
		case p.Repeat > 0:
			likely = append(likely, next(p))
		case taken[p.ID] && !p.List:
		case p.Optional:
			spare = append(spare, p.ID)
		default:
			likely = append(likely, p.ID)
		}
	}
	for _, g := range d.gaps(e.Node) {
		if g.Var == e.port || e.port != "" && plain(g.Label) == plain(e.port) {
			return []string{g.Var}, nil
		}
		if !taken[g.Var] {
			spare = append(spare, g.Var)
		}
	}
	all, _ := d.reg.Settings(*e.Node)
	for i := range m.Settings {
		if s := &m.Settings[i]; e.port != "" && s.Portable && s.Shown(all) && (s.ID == e.port || plain(s.Title) == plain(e.port)) {
			return []string{s.ID}, nil
		}
	}
	if e.port != "" {
		text := lang.T("Ô %s không có cổng vào «%s». Ô này có %s.", label(e.ID), label(e.port), d.ports(e.Node))
		if strings.HasPrefix(e.port, "v_") {
			text += " " + lang.T("Muốn có cổng này thì đặt {{%s}} vào lời của ô bằng change_node trước.", label(e.port))
		}
		return nil, refused(text)
	}
	if likely = append(likely, spare...); len(likely) == 0 {
		return nil, no("Ô %s không còn cổng vào nào trống. Ghi rõ cổng để thay dây cũ. Ô này có %s.", label(e.ID), d.ports(e.Node))
	}
	return likely, nil
}

// link puts in the first wire that fits. A port for one thing lets go of what it had, as in the editor.
func (d *draft) link(w *flow.Workflow, from, to end) (flow.Edge, error) {
	outs, err := d.outs(from)
	if err != nil {
		return flow.Edge{}, err
	}
	ins, err := d.ins(w, to)
	if err != nil {
		return flow.Edge{}, err
	}
	var why error
	for _, in := range ins {
		several := slices.ContainsFunc(d.of(to.Node).Inputs, func(p flow.Port) bool { return p.ID == in && p.List })
		for _, out := range outs {
			e := flow.Edge{From: from.ID, Out: out, To: to.ID, In: in}
			if slices.Contains(w.Edges, e) {
				return e, no("Dây %s đã có rồi.", wire(e))
			}
			try := *w
			try.Edges = append(slices.DeleteFunc(slices.Clone(w.Edges), func(x flow.Edge) bool { return !several && x.To == e.To && x.In == e.In }), e)
			p := d.wrong(w, &try)
			if p == nil {
				w.Edges = try.Edges
				return e, nil
			}
			if why == nil {
				why = refused(d.words(*p, &try))
			}
		}
	}
	return flow.Edge{}, why
}

// connect adds one wire.
func (d *draft) connect(from, outPort, to, inPort string) (e flow.Edge, err error) {
	err = d.apply(func(w *flow.Workflow) error {
		a, err := d.end(w, from, outPort)
		if err != nil {
			return err
		}
		b, err := d.end(w, to, inPort)
		if err != nil {
			return err
		}
		if e, err = d.link(w, a, b); err != nil {
			return err
		}
		for _, id := range []string{b.ID, a.ID} {
			if d.loose[id] {
				d.put(w, id)
			}
		}
		return nil
	})
	return e, err
}

// disconnect takes away the wires between two nodes, or the one at the named ports. Either end may be a node that is not there.
func (d *draft) disconnect(from, outPort, to, inPort string) (gone []flow.Edge, err error) {
	err = d.apply(func(w *flow.Workflow) error {
		read := func(ref, port string) (string, string) {
			if e, err := d.end(w, ref, port); err == nil {
				return e.ID, e.port
			}
			id, p, _ := strings.Cut(strings.TrimSpace(ref), ".")
			if port == "" {
				port = p
			}
			return id, port
		}
		a, out := read(from, outPort)
		b, in := read(to, inPort)
		w.Edges = slices.DeleteFunc(w.Edges, func(e flow.Edge) bool {
			hit := e.From == a && e.To == b && (out == "" || e.Out == out) && (in == "" || e.In == in)
			if hit {
				gone = append(gone, e)
			}
			return hit
		})
		if len(gone) > 0 {
			return nil
		}
		var near []string
		for _, e := range w.Edges {
			if e.From == a || e.To == b {
				near = append(near, wire(e))
			}
		}
		if len(near) == 0 {
			return no("Không có dây nào như vậy. Dây viết theo id của ô, ví dụ from \"a.t\", to \"b.t\".")
		}
		return no("Không có dây nào như vậy. Các dây gần đó: %s.", strings.Join(near[:min(len(near), 12)], " "))
	})
	return gone, err
}
