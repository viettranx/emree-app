package flow

import (
	"cmp"
	"encoding/json"
	"slices"

	"localai/internal/lang"
)

// Problem is something to repair before a workflow can run. A warning does not stop it.
type Problem struct {
	Code    string            `json:"code"`
	Node    string            `json:"node,omitempty"`
	Port    string            `json:"port,omitempty"` // an input or a setting
	Warning bool              `json:"warning,omitempty"`
	Values  map[string]string `json:"values,omitempty"`
	Message string            `json:"message_vi"`
}

// Blocked says whether there is a problem that is more than a warning.
func Blocked(list []Problem) bool {
	return slices.ContainsFunc(list, func(p Problem) bool { return !p.Warning })
}

// input is a port of a node with the wires into it. Repeated ports are one input here.
type input struct {
	id     string
	title  string
	port   Port     // zero for a setting or a variable
	set    *Setting // the setting that the wire feeds
	isVar  bool
	wires  []Edge
	typ    Type // of what one call gets
	mapped bool // a list one level deeper comes in: one call for each thing
}

func (in *input) optional() bool { return in.set != nil || in.isVar || in.port.Optional }

// step is a node that is ready to run.
type step struct {
	Node
	def      *Definition
	settings Settings
	inputs   []*input
	outs     map[string]Type // of the whole node
	each     map[string]Type // of one call
	mapped   bool
}

// Plan is a checked workflow, with the nodes in an order in which they can run.
type Plan struct {
	steps []*step
	byID  map[string]*step
}

type checker struct {
	reg      *Registry
	w        *Workflow
	problems []Problem
	steps    map[string]*step
	broken   bool // some node could not be read, so missing ports and nodes may only follow from that
}

func (c *checker) say(node, port string, f *Failure, warning bool) {
	v := map[string]string{"node": node, "port": port}
	if s := c.steps[node]; s != nil {
		v["node"] = s.title()
		v["port"] = s.portTitle(port)
	}
	for k, x := range f.Values {
		v[k] = x
	}
	c.problems = append(c.problems, Problem{Code: f.Code, Node: node, Port: port, Warning: warning, Values: v, Message: (&Failure{Code: f.Code, Values: v}).Message()})
}

func (s *step) title() string {
	switch {
	case s.Title != "":
		return s.Title
	case s.def != nil:
		return lang.T(s.def.Manifest.Title)
	}
	return s.ID
}

func (s *step) portTitle(id string) string {
	if s.def == nil {
		return id
	}
	for _, p := range s.def.Inputs {
		if _, ok := repeated(p, id); ok || p.ID == id {
			return lang.T(p.Title)
		}
	}
	if x := s.def.setting(id); x != nil {
		return lang.T(x.Title)
	}
	for _, in := range s.inputs {
		if in.id == id && in.title != "" {
			return in.title
		}
	}
	return id
}

// Check looks a workflow over. The plan is nil when the workflow cannot run.
func (r *Registry) Check(w *Workflow) (*Plan, []Problem) {
	c := &checker{reg: r, w: w, problems: []Problem{}, steps: map[string]*step{}}
	if w.limits() != nil {
		c.say("", "", ErrTooBig, false)
		return nil, c.problems
	}
	if len(w.Nodes) == 0 {
		c.say("", "", Fail("empty"), false)
		return nil, c.problems
	}
	order := c.follow()
	for _, n := range w.Nodes {
		if s := c.steps[n.ID]; s != nil && s.def != nil && s.Disabled == "" {
			c.complete(s)
		}
	}
	if Blocked(c.problems) {
		return nil, c.problems
	}
	return &Plan{order, c.steps}, c.problems
}

// follow reads the nodes and goes along the wires to work out what each node takes and gives.
func (c *checker) follow() []*step {
	for _, n := range c.w.Nodes {
		c.node(n)
	}
	c.wires()
	order := c.sort()
	for _, s := range order {
		c.types(s)
	}
	return order
}

// Gives returns what comes out of each node, by its ports. An output is left out while its type is not known.
func (r *Registry) Gives(w *Workflow) map[string]map[string]Type {
	c := &checker{reg: r, w: w, steps: map[string]*step{}}
	c.follow()
	out := map[string]map[string]Type{}
	for id, s := range c.steps {
		out[id] = s.outs
	}
	return out
}

func (c *checker) node(n Node) {
	if !idShape.MatchString(n.ID) {
		c.say("", "", Fail("node_id_invalid"), false)
		c.broken = true
		return
	}
	if c.steps[n.ID] != nil {
		c.say(n.ID, "", Fail("node_duplicate", "node", n.ID), false)
		return
	}
	s := &step{Node: n, outs: map[string]Type{}, each: map[string]Type{}}
	c.steps[n.ID] = s
	name, version := n.kindOf()
	d := c.reg.byType[name]
	switch {
	case d == nil || version == 0:
		c.say(n.ID, "", Fail("type_unknown", "type", n.Type), false)
		return
	case version > d.Version:
		c.say(n.ID, "", Fail("type_newer"), false)
		return
	case version < d.Version: // comes with the first node that gets a second version, and its way to move old settings over
		c.say(n.ID, "", Fail("type_unknown", "type", n.Type), false)
		return
	}
	s.def = d
	var bad []*Failure
	s.settings, bad = d.resolve(n.Params)
	for _, f := range bad {
		c.say(n.ID, f.Values["setting"], f, false)
	}
	for id := range n.Params {
		if d.setting(id) == nil {
			c.say(n.ID, id, Fail("setting_unknown"), true)
		}
	}
	for _, p := range d.Inputs {
		s.inputs = append(s.inputs, &input{id: p.ID, title: lang.T(p.Title), port: p})
	}
	for i := range d.Settings {
		if d.Settings[i].Control != CtlPrompt {
			continue
		}
		for _, g := range s.settings.Segments(d.Settings[i].ID) {
			if g.Var != "" && s.input(g.Var) == nil {
				s.inputs = append(s.inputs, &input{id: g.Var, title: g.Label, isVar: true})
			}
		}
	}
	if !n.policy().valid(d) || n.Disabled != "" && n.Disabled != Bypass && n.Disabled != Off {
		c.say(n.ID, "", Fail("policy_invalid"), false)
	}
}

func (p Policy) valid(d *Definition) bool {
	if p.Retry < 0 || p.Retry > 3 || p.Pause < 0 || p.Pause > 600 || p.Timeout < 0 || p.Timeout > 24*3600 || !slices.Contains([]OnError{Skip, Stop, Use, Branch}, p.OnError) {
		return false
	}
	if p.OnError == Use && len(p.Value) == 0 {
		return false
	}
	for id, raw := range p.Value {
		if !slices.ContainsFunc(d.Outputs, func(o Output) bool { return o.ID == id }) || !scalar(raw) {
			return false
		}
	}
	return true
}

// complete looks for what is still missing in a node.
func (c *checker) complete(s *step) {
	wired := func(id string) bool {
		return slices.ContainsFunc(s.inputs, func(in *input) bool { return in.id == id && len(in.wires) > 0 })
	}
	for _, in := range s.inputs {
		if len(in.wires) == 0 && !in.optional() {
			c.say(s.ID, in.id, Fail("input_missing"), false)
		}
	}
	for i := range s.def.Settings {
		told := func(p Problem) bool { return p.Node == s.ID && p.Port == s.def.Settings[i].ID }
		if x := &s.def.Settings[i]; x.Required && !slices.ContainsFunc(c.problems, told) && !s.settings.Has(x.ID) && !wired(x.ID) && shown(x, s.settings) {
			c.say(s.ID, x.ID, Fail("setting_missing"), false)
		}
	}
	if s.def.Verify == nil {
		return
	}
	for _, f := range s.def.Verify(s.settings, wired) {
		c.say(s.ID, cmp.Or(f.Values["setting"], f.Values["input"]), f, false)
	}
}

// Settings of a node as the runner sees them, for the page: defaults filled in, and only what suits.
func (r *Registry) Settings(n Node) (map[string]json.RawMessage, bool) {
	name, version := n.kindOf()
	d := r.byType[name]
	if d == nil || version != d.Version {
		return nil, false
	}
	s, _ := d.resolve(n.Params)
	return s, true
}
