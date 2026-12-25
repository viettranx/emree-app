package flow

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"time"

	"localai/internal/lang"
)

// Manifest is what a kind of node declares. The page draws the node and its panel from it, and the checks and the runner follow it.
type Manifest struct {
	Type     string    `json:"type"`
	Version  int       `json:"version"`
	Group    string    `json:"group"`
	Icon     string    `json:"icon"`
	Title    string    `json:"title_vi"`
	About    string    `json:"about_vi"`
	Words    []string  `json:"words,omitempty"` // more words people type when they look for it
	Inputs   []Port    `json:"inputs"`
	Outputs  []Output  `json:"outputs"`
	Settings []Setting `json:"settings"`
	Can      Can       `json:"can"`
}

// Can lists what a node needs or does beyond turning inputs into outputs.
type Can struct {
	Role   string `json:"role,omitempty"`   // the kind of model it works with
	Heavy  bool   `json:"heavy,omitempty"`  // runs alone, never beside another heavy task
	Form   bool   `json:"form,omitempty"`   // filled in by the person before a run
	Result bool   `json:"result,omitempty"` // its input is a result of the workflow
	Asks   bool   `json:"asks,omitempty"`   // may stop and wait for the person
	// Columns: before a run the person may say what the columns of the chosen tables mean. The page asks beside the files, and it is never required.
	Columns bool `json:"columns,omitempty"`
	// Pictures names the models for pictures and clips it works with. They need a strong graphics card, and do their own waiting for the turn.
	Pictures string `json:"pictures,omitempty"`
}

// Port takes one thing. A list wired into it makes the node run once for each thing in the list.
type Port struct {
	ID       string `json:"id"`
	Title    string `json:"title_vi"`
	Kinds    []Kind `json:"kinds"`
	Optional bool   `json:"optional,omitempty"`
	// List ports take a whole list. Several wires, each with one thing or a list, are put together in order.
	List bool `json:"list,omitempty"`
	// Repeat is the number of ports a new node shows. They are named id_1, id_2 and so on, and are put together like a list.
	Repeat int `json:"repeat,omitempty"`
	// Whole ports take whatever comes, also a list, as one thing.
	Whole bool `json:"whole,omitempty"`
	// Named ports tell the node the title of the node each thing came from.
	Named bool `json:"named,omitempty"`
	// Gaps ports keep a gap in the place of a thing that is missing. Other nodes only see what is there.
	Gaps bool `json:"gaps,omitempty"`
	// Some ports with Gaps still count as missing when nothing but gaps came.
	Some bool `json:"some,omitempty"`
}

func (p Port) gathers() bool { return p.List || p.Repeat > 0 }

const maxRepeat = 50

// Output is one thing or a list. Its kind is fixed, or follows an input or a setting.
type Output struct {
	ID    string `json:"id"`
	Title string `json:"title_vi"`
	Kind  Kind   `json:"kind,omitempty"`
	List  bool   `json:"list,omitempty"`
	// SameAs gives the kind of an input. A Whole input also passes on whether it is a list.
	SameAs string `json:"same_as,omitempty"`
	// KindFrom is a setting that names the kind, and ListIf one that makes it a list when it is on.
	KindFrom string `json:"kind_from,omitempty"`
	ListIf   string `json:"list_if,omitempty"`
}

// Definition is a kind of node with its code.
type Definition struct {
	Manifest
	// Run does the work for one thing. It must end early when ctx ends. It returns a *Failure for an expected error, and an *Ask to wait for the person.
	// An output that is left out counts as a way that was not taken.
	Run func(ctx context.Context, c *Call) (map[string]Value, error)
	// Verify finds what the manifest cannot say. It may be nil. A failure needs the word "setting" or "input" that names the place.
	Verify func(s Settings, wired func(port string) bool) []*Failure
}

// Call is one piece of work for a node.
type Call struct {
	Settings Settings
	In       map[string]Value // an optional port without a value is not in here
	From     map[string][]string
	Form     json.RawMessage // what the person filled in; nil when nothing
	Answer   *Reply
	Try      int                    // 1 for the first result of this input, higher when the person wants another
	Progress func(fraction float64) // from 0 to 1

	node string
	desk *desk
}

// Place says which node of which run this is, for what tells the page about its work.
func (c *Call) Place() string {
	if c.desk == nil {
		return ""
	}
	return c.desk.run + "/" + c.node
}

// Registry knows the kinds of nodes.
type Registry struct {
	byType map[string]*Definition
	order  []string
}

// NewRegistry checks and collects definitions.
func NewRegistry(list ...Definition) (*Registry, error) {
	r := &Registry{byType: map[string]*Definition{}}
	for _, d := range list {
		if err := d.check(); err != nil {
			return nil, fmt.Errorf("node %s: %w", d.Type, err)
		}
		if r.byType[d.Type] != nil {
			return nil, fmt.Errorf("node %s is there twice", d.Type)
		}
		r.byType[d.Type] = &d
		r.order = append(r.order, d.Type)
	}
	return r, nil
}

// Manifests returns all kinds of nodes in the order they were given.
func (r *Registry) Manifests() []Manifest {
	out := make([]Manifest, 0, len(r.order))
	for _, t := range r.order {
		def := r.byType[t]
		m := lang.Data(def.Manifest) // the page gets empty lists, not null
		if lang.IsEnglish() {        // words of either language find it
			m.Words = slices.Concat(m.Words, []string{def.Title}, def.Words)
		}
		m.Inputs, m.Outputs, m.Settings = append([]Port{}, m.Inputs...), append([]Output{}, m.Outputs...), append([]Setting{}, m.Settings...)
		for i := range m.Settings {
			m.Settings[i].Options, m.Settings[i].Default = def.Settings[i].choices(), def.Settings[i].start()
		}
		out = append(out, m)
	}
	return out
}

// errorPort is added to a node that hands its errors on.
const errorPort = "error"

func (d *Definition) check() error {
	if d.Type == "" || d.Version < 1 || d.Title == "" || d.Run == nil {
		return fmt.Errorf("type, version, title or code is missing")
	}
	seen := map[string]bool{}
	for _, p := range d.Inputs {
		if !idShape.MatchString(p.ID) || seen[p.ID] || len(p.Kinds) == 0 || p.Repeat > maxRepeat || p.Whole && p.gathers() {
			return fmt.Errorf("bad input %q", p.ID)
		}
		seen[p.ID] = true
	}
	// A setting can become an input, so the two share their names.
	for i := range d.Settings {
		s := &d.Settings[i]
		if !idShape.MatchString(s.ID) || seen[s.ID] || controls[s.Control] == nil {
			return fmt.Errorf("bad setting %q", s.ID)
		}
		if _, ok := portKinds[s.Control]; s.Portable && !ok {
			return fmt.Errorf("setting %q cannot be a port", s.ID)
		}
		if raw := s.def(); s.check(raw) != nil {
			return fmt.Errorf("the default of setting %q does not suit it", s.ID)
		}
		seen[s.ID] = true
	}
	outs := map[string]bool{errorPort: true}
	for _, o := range d.Outputs {
		from := slices.ContainsFunc(d.Inputs, func(p Port) bool { return p.ID == o.SameAs })
		if !idShape.MatchString(o.ID) || outs[o.ID] || o.Kind == "" && o.KindFrom == "" && !from || o.Kind != "" && !slices.Contains(kinds, o.Kind) {
			return fmt.Errorf("bad output %q", o.ID)
		}
		outs[o.ID] = true
	}
	return nil
}

// Ask is returned by Run to wait for the person. The answer comes with a later call for the same input.
type Ask struct {
	Question string   `json:"question"`
	Value    Value    `json:"value"`
	Editable bool     `json:"editable"`
	Fields   []Field  `json:"fields,omitempty"`
	Check    []string `json:"check,omitempty"`
	// Late is what happens when nobody answers within Wait: LateWait, LateUse or LateStop.
	Late string        `json:"late,omitempty"`
	Wait time.Duration `json:"-"`
}

const (
	LateWait = "wait"
	LateUse  = "use"
	LateStop = "stop"
)

func (a *Ask) Error() string { return "waiting for the person" }

// Reply is the answer to an Ask. OK false ends the run.
type Reply struct {
	OK     bool                       `json:"ok"`
	Value  *Value                     `json:"value,omitempty"` // the changed value; nil when it was right
	Keep   []int                      `json:"keep,omitempty"`  // the places of the files to go on with, from 0; empty means all
	Fields map[string]json.RawMessage `json:"fields,omitempty"`
	Late   bool                       `json:"late,omitempty"` // nobody answered in time
}
