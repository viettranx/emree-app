package flow

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"regexp"
	"strconv"
	"strings"
)

// Format is the version of the file that this app writes.
const Format = 1

// MaxGraph is the most bytes of a workflow file.
const MaxGraph = 4 << 20

// A workflow file may come from a stranger, so everything in it is limited.
const (
	maxNodes  = 500
	maxEdges  = 2000
	maxExtras = 500 // groups and notes
	maxName   = 200
	maxAbout  = 2000
)

var idShape = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

// Workflow is the file. Parts that this version does not know are kept in Extra and written back as they were.
type Workflow struct {
	Format int     `json:"format"`
	ID     string  `json:"id"`
	Rev    int     `json:"rev"`
	Name   string  `json:"name"`
	About  string  `json:"about,omitempty"`
	Icon   string  `json:"icon,omitempty"`
	Group  string  `json:"group,omitempty"` // the part of the list where it stands
	Base   string  `json:"base,omitempty"`  // the id of the built-in workflow it was made from; only a name, also in a file of a stranger
	Nodes  []Node  `json:"nodes"`
	Edges  []Edge  `json:"edges"`
	Groups []Group `json:"groups,omitempty"`
	Notes  []Note  `json:"notes,omitempty"`

	Extra map[string]json.RawMessage `json:"-"`
}

// Node is one box on the canvas. Type is the kind of node with its version, as in "text.join@1".
type Node struct {
	ID       string                     `json:"id"`
	Type     string                     `json:"type"`
	Title    string                     `json:"title,omitempty"`
	Params   map[string]json.RawMessage `json:"params,omitempty"`
	Pos      [2]float64                 `json:"pos"`
	Disabled string                     `json:"disabled,omitempty"` // "bypass" hands the input on, "off" gives nothing
	Run      *Policy                    `json:"run,omitempty"`

	Extra map[string]json.RawMessage `json:"-"`
}

const (
	Bypass = "bypass"
	Off    = "off"
)

// OnError says what happens when a node still fails after its last try.
type OnError string

const (
	Skip   OnError = "skip"   // leave this thing out and go on with the others
	Stop   OnError = "stop"   // end the run
	Use    OnError = "value"  // go on with the fallback
	Branch OnError = "branch" // hand the reason to the port "error"
)

// Policy is how a node runs. Without one it is tried twice, and a thing that fails is left out.
type Policy struct {
	Retry   int                        `json:"retry"`               // more tries after the first
	Pause   int                        `json:"pause_s,omitempty"`   // seconds between tries
	Timeout int                        `json:"timeout_s,omitempty"` // seconds for one try; 0: no limit
	OnError OnError                    `json:"on_error,omitempty"`
	Value   map[string]json.RawMessage `json:"value,omitempty"` // for Use: what each output gives
	Always  bool                       `json:"always,omitempty"`
}

func (n Node) policy() Policy {
	p := Policy{Retry: 1}
	if n.Run != nil {
		p = *n.Run
	}
	if p.OnError == "" {
		p.OnError = Skip
	}
	return p
}

// kindOf splits the type into its name and version. Version 0 means that it cannot be read.
func (n Node) kindOf() (string, int) {
	name, v, _ := strings.Cut(n.Type, "@")
	version, err := strconv.Atoi(v)
	if err != nil || version < 1 {
		return name, 0
	}
	return name, version
}

// Group is a frame around nodes, and Note a piece of text beside them. Neither changes a run.
type Group struct {
	Title string   `json:"title"`
	Nodes []string `json:"nodes"`
	Color string   `json:"color,omitempty"`
}
type Note struct {
	Text  string     `json:"text"`
	Pos   [2]float64 `json:"pos"`
	Color string     `json:"color,omitempty"`
}

// Edge is a wire, written as "from.port>to.port".
type Edge struct{ From, Out, To, In string }

func (e Edge) MarshalText() ([]byte, error) {
	return []byte(e.From + "." + e.Out + ">" + e.To + "." + e.In), nil
}

func (e *Edge) UnmarshalText(b []byte) error {
	from, to, ok := strings.Cut(string(b), ">")
	a, out, ok1 := strings.Cut(from, ".")
	z, in, ok2 := strings.Cut(to, ".")
	for _, s := range []string{a, out, z, in} {
		ok = ok && idShape.MatchString(s)
	}
	if !ok || !ok1 || !ok2 {
		return fmt.Errorf("a wire cannot be read")
	}
	*e = Edge{a, out, z, in}
	return nil
}

// extras returns the parts of a JSON object that are not among the known ones.
func extras(b []byte, known ...string) (map[string]json.RawMessage, error) {
	var m map[string]json.RawMessage
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, err
	}
	for k := range m {
		for _, n := range known { // the decoder does not care about upper and lower case either
			if strings.EqualFold(k, n) {
				delete(m, k)
			}
		}
	}
	if len(m) == 0 {
		return nil, nil
	}
	return m, nil
}

// encode writes JSON that people can read: the usual way turns every ">" of a wire into a code.
func encode(v any) ([]byte, error) {
	var b bytes.Buffer
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	err := e.Encode(v)
	return bytes.TrimSpace(b.Bytes()), err
}

func withExtras(v any, extra map[string]json.RawMessage) ([]byte, error) {
	b, err := encode(v)
	if err != nil || len(extra) == 0 {
		return b, err
	}
	all := maps.Clone(extra)
	if err := json.Unmarshal(b, &all); err != nil {
		return nil, err
	}
	return encode(all)
}

type (
	plainWorkflow Workflow
	plainNode     Node
)

func (w Workflow) MarshalJSON() ([]byte, error) { return withExtras(plainWorkflow(w), w.Extra) }
func (n Node) MarshalJSON() ([]byte, error)     { return withExtras(plainNode(n), n.Extra) }

func (w *Workflow) UnmarshalJSON(b []byte) (err error) {
	if err = json.Unmarshal(b, (*plainWorkflow)(w)); err == nil {
		w.Extra, err = extras(b, "format", "id", "rev", "name", "about", "icon", "group", "base", "nodes", "edges", "groups", "notes")
	}
	return err
}

func (n *Node) UnmarshalJSON(b []byte) (err error) {
	if err = json.Unmarshal(b, (*plainNode)(n)); err == nil {
		n.Extra, err = extras(b, "id", "type", "title", "params", "pos", "disabled", "run")
	}
	return err
}

// Decode reads a workflow file. What it says is not checked yet; see Registry.Check.
func Decode(b []byte) (*Workflow, error) {
	if len(b) > MaxGraph {
		return nil, ErrTooBig
	}
	// The version comes first: a newer file may have another shape.
	var head struct {
		Format int `json:"format"`
	}
	if json.Unmarshal(b, &head) != nil || head.Format < 1 {
		return nil, ErrFormat
	}
	if head.Format > Format {
		return nil, ErrNewer
	}
	var w Workflow
	if json.Unmarshal(b, &w) != nil {
		return nil, ErrFormat
	}
	w.Nodes, w.Edges = append([]Node{}, w.Nodes...), append([]Edge{}, w.Edges...) // never null for the page
	return &w, w.limits()
}

// Encode writes a workflow file.
func Encode(w *Workflow) ([]byte, error) {
	if w.Format != Format {
		return nil, ErrFormat
	}
	if err := w.limits(); err != nil {
		return nil, err
	}
	b, err := encode(w)
	if err == nil && len(b) > MaxGraph {
		err = ErrTooBig
	}
	return b, err
}

func (w *Workflow) limits() error {
	if len(w.Nodes) > maxNodes || len(w.Edges) > maxEdges || len(w.Groups) > maxExtras || len(w.Notes) > maxExtras || len([]rune(w.Name)) > maxName || len([]rune(w.About)) > maxAbout || len(w.Icon) > maxName || len(w.Group) > maxName || len(w.Base) > maxName {
		return ErrTooBig
	}
	for _, n := range w.Nodes {
		if len([]rune(n.Title)) > maxName || len(n.Type) > maxName {
			return ErrTooBig
		}
	}
	return nil
}
