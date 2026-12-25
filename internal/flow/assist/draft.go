package assist

import (
	"cmp"
	"maps"
	"slices"
	"strings"

	"localai/internal/flow"
	"localai/internal/lang"
)

// maxDraft is the most bytes of a workflow that is worked on. The whole of it goes to the page after every step.
const maxDraft = 512 << 10

// refused is what the model is told when something cannot be done. It says what to do instead.
type refused string

func (r refused) Error() string { return string(r) }

// no is refused in the language of the app.
func no(text string, args ...any) error { return refused(lang.T(text, args...)) }

// catalogue is what is known about the kinds of nodes and the built-in workflows, in the language that the app has while an answer is made.
type catalogue struct {
	reg   *flow.Registry
	list  []flow.Manifest
	kinds map[string]*flow.Manifest
	ready []*flow.Workflow
}

func newCatalogue(reg *flow.Registry, ready []*flow.Workflow) *catalogue {
	c := &catalogue{reg: reg, list: reg.Manifests(), kinds: map[string]*flow.Manifest{}, ready: lang.Data(ready)}
	for i := range c.list {
		c.kinds[c.list[i].Type] = &c.list[i]
	}
	return c
}

// of returns what is declared for a node; nil when this app does not know its kind or version.
func (c *catalogue) of(n *flow.Node) *flow.Manifest {
	if _, ok := c.reg.Settings(*n); !ok {
		return nil
	}
	name, _, _ := strings.Cut(n.Type, "@")
	return c.kinds[name]
}

func (c *catalogue) title(n *flow.Node) string {
	if n.Title != "" {
		return n.Title
	}
	if m := c.of(n); m != nil {
		return m.Title
	}
	return n.ID
}

// draft is the workflow the assistant works on. A graph is never changed in place: the page may be reading it.
type draft struct {
	*catalogue
	was, now *flow.Workflow
	before   map[place]bool  // what kept the workflow from running already
	loose    map[string]bool // new nodes that got their position before their first wire
}

// place is where a problem is.
type place struct{ code, node, port string }

func newDraft(c *catalogue, w *flow.Workflow) *draft {
	d := &draft{catalogue: c, was: w, now: w, before: map[place]bool{}, loose: map[string]bool{}}
	for _, p := range d.faults(w) {
		d.before[place{p.Code, p.Node, p.Port}] = true
	}
	return d
}

// copyOf copies everything that a tool may change. Settings and members of groups are copied when they are written.
func copyOf(w *flow.Workflow) *flow.Workflow {
	c := *w
	c.Nodes, c.Edges, c.Groups = append([]flow.Node{}, w.Nodes...), append([]flow.Edge{}, w.Edges...), slices.Clone(w.Groups)
	return &c
}

func node(w *flow.Workflow, id string) *flow.Node {
	if i := slices.IndexFunc(w.Nodes, func(n flow.Node) bool { return n.ID == id }); i >= 0 {
		return &w.Nodes[i]
	}
	return nil
}

// apply lets edit work on a copy and keeps it only when nothing in it contradicts itself. What is merely missing may come with a later step.
func (d *draft) apply(edit func(w *flow.Workflow) error) error {
	w := copyOf(d.now)
	if err := edit(w); err != nil {
		return err
	}
	if p := d.wrong(d.now, w); p != nil {
		return refused(d.words(*p, w))
	}
	if b, err := flow.Encode(w); err != nil || len(b) > maxDraft {
		return no("Quy trình đã quá lớn, không thêm được nữa.")
	}
	d.now = w
	return nil
}

// wrong returns the first contradiction that is in b and not in a.
func (d *draft) wrong(a, b *flow.Workflow) *flow.Problem {
	seen := map[place]bool{}
	_, list := d.reg.Check(a)
	for _, p := range list {
		seen[place{p.Code, p.Node, p.Port}] = true
	}
	_, list = d.reg.Check(b)
	for _, p := range list {
		if p.Warning || seen[place{p.Code, p.Node, p.Port}] || slices.Contains([]string{"input_missing", "setting_missing", "empty"}, p.Code) {
			continue
		}
		return &p
	}
	return nil
}

// faults are the blocking problems that the assistant could mend. A gap in a prompt without a wire counts too: it stops the run later.
func (d *draft) faults(w *flow.Workflow) []flow.Problem {
	_, list := d.reg.Check(w)
	list = slices.DeleteFunc(list, func(p flow.Problem) bool { return p.Warning || d.personal(w, p) })
	wired := map[[2]string]bool{}
	for _, e := range w.Edges {
		wired[[2]string{e.To, e.In}] = true
	}
	for i := range w.Nodes {
		n := &w.Nodes[i]
		for _, g := range d.gaps(n) {
			if n.Disabled == "" && g.Empty == "" && !wired[[2]string{n.ID, g.Var}] {
				list = append(list, flow.Problem{Code: "variable_empty", Node: n.ID, Port: g.Var, Values: map[string]string{"name": g.Var}})
			}
		}
	}
	return list
}

// personal says whether only the person can mend it.
func (d *draft) personal(w *flow.Workflow, p flow.Problem) bool {
	n := node(w, p.Node)
	if n == nil {
		return false
	}
	m := d.of(n)
	if m == nil {
		return false
	}
	s := setting(m, p.Port)
	return s != nil && !mayset(s)
}

// left are the faults that came with the draft.
func (d *draft) left() []flow.Problem {
	return slices.DeleteFunc(d.faults(d.now), func(p flow.Problem) bool { return d.before[place{p.Code, p.Node, p.Port}] })
}

// gaps are the variables in the texts of a node, each once.
func (d *draft) gaps(n *flow.Node) []flow.Segment {
	m := d.of(n)
	if m == nil {
		return nil
	}
	raw, _ := d.reg.Settings(*n)
	var out []flow.Segment
	for _, s := range m.Settings {
		if s.Control != flow.CtlPrompt {
			continue
		}
		for _, g := range flow.Settings(raw).Segments(s.ID) {
			if g.Var != "" && !slices.ContainsFunc(out, func(o flow.Segment) bool { return o.Var == g.Var }) {
				out = append(out, g)
			}
		}
	}
	return out
}

func setting(m *flow.Manifest, id string) *flow.Setting {
	if i := slices.IndexFunc(m.Settings, func(s flow.Setting) bool { return s.ID == id }); i >= 0 {
		return &m.Settings[i]
	}
	return nil
}

// words tells the model about a problem. Nodes are named by their ids: titles may come from a stranger.
func (d *draft) words(p flow.Problem, w *flow.Workflow) string {
	v := maps.Clone(p.Values)
	if v == nil {
		v = map[string]string{}
	}
	v["node"], v["port"] = label(p.Node), label(p.Port)
	if t, ok := v["type"]; ok {
		v["type"] = label(t)
	}
	text := (&flow.Failure{Code: p.Code, Values: v}).Message()
	n := node(w, p.Node)
	if p.Code == "variable_empty" {
		return text + " " + lang.T("Hãy nối dây tới %s.%s, hoặc bỏ chỗ trống đó khỏi lời.", label(p.Node), p.Port)
	}
	if n == nil {
		return text
	}
	if m := d.of(n); m != nil {
		if s := setting(m, p.Port); s != nil {
			return text + " " + lang.T("Cần: %s.", form(s))
		}
		if p.Code == "wire_port" || p.Code == "input_missing" {
			return text + " " + lang.T("Ô này có %s.", d.ports(n))
		}
	}
	return text
}

func byPort(a, b flow.Edge) int {
	return cmp.Or(cmp.Compare(a.From, b.From), cmp.Compare(a.Out, b.Out))
}
