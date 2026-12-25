package flow

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"localai/internal/scheduler"
	"localai/internal/storage"
)

// bench is a set of small nodes and a count of what they did.
type bench struct {
	mu      sync.Mutex
	ran     map[string]int // by type and text
	heavy   int            // heavy nodes at work now
	clash   bool           // two were
	hold    chan struct{}  // "slow" waits here
	started chan struct{}
	allowed int // words that "long" may write
	flaky   int // "work" fails this many times
}

func (b *bench) count(name string) int { b.mu.Lock(); defer b.mu.Unlock(); return b.ran[name] }
func (b *bench) did(name string)       { b.mu.Lock(); defer b.mu.Unlock(); b.ran[name]++ }

func one(id string, k Kind) []Output { return []Output{{ID: id, Title: id, Kind: k}} }

func (b *bench) nodes(t *testing.T) *Registry {
	t.Helper()
	def := func(m Manifest, run func(context.Context, *Call) (map[string]Value, error)) Definition {
		m.Version, m.Title = 1, m.Type
		return Definition{Manifest: m, Run: func(ctx context.Context, c *Call) (map[string]Value, error) {
			b.did(m.Type)
			return run(ctx, c)
		}}
	}
	text := []Port{{ID: "t", Title: "Chữ", Kinds: []Kind{Text}}}
	r, err := NewRegistry(
		def(Manifest{Type: "text", Outputs: one("t", Text), Settings: []Setting{{ID: "v", Title: "Chữ", Control: CtlText, Portable: true}}, Can: Can{Form: true}}, func(_ context.Context, c *Call) (map[string]Value, error) {
			if len(c.Form) > 0 {
				v, ok := NewValue(Text, c.Form)
				if !ok {
					return nil, Fail("form_invalid", "port", "Chữ")
				}
				return map[string]Value{"t": v}, nil
			}
			return map[string]Value{"t": TextValue(c.Settings.Text("v"))}, nil
		}),
		def(Manifest{Type: "words", Outputs: []Output{{ID: "l", Title: "Các chữ", Kind: Text, List: true}}, Settings: []Setting{{ID: "v", Title: "Chữ", Control: CtlText, Portable: true}}}, func(_ context.Context, c *Call) (map[string]Value, error) {
			l := ListValue()
			for w := range strings.FieldsSeq(c.Settings.Text("v")) {
				l.Items = append(l.Items, TextValue(w))
			}
			return map[string]Value{"l": l}, nil
		}),
		// work writes "text!" and fails for a text that starts with "bad".
		def(Manifest{Type: "work", Inputs: append(text[:1:1], Port{ID: "o", Title: "Thêm", Kinds: []Kind{Text}, Optional: true}), Outputs: one("t", Text), Settings: []Setting{{ID: "must", Title: "Phải có", Control: CtlText}, {ID: "n", Title: "Số", Control: CtlNumber, Default: 1, Min: new(1.0), Portable: true}}}, func(_ context.Context, c *Call) (map[string]Value, error) {
			s := c.In["t"].Text()
			b.did("work " + s)
			b.mu.Lock()
			defer b.mu.Unlock()
			if b.flaky > 0 {
				b.flaky--
				return nil, errors.New("a hiccup")
			}
			if strings.HasPrefix(s, "bad") {
				return nil, errors.New("broken")
			}
			if s == "panic" {
				panic(s)
			}
			s += strings.Repeat("!", c.Try)
			if o, ok := c.In["o"]; ok {
				s += "+" + o.Text()
			}
			return map[string]Value{"t": TextValue(s)}, nil
		}),
		def(Manifest{Type: "slow", Inputs: text, Outputs: one("t", Text), Can: Can{Heavy: true}}, func(ctx context.Context, c *Call) (map[string]Value, error) {
			b.mu.Lock()
			b.heavy++
			b.clash = b.clash || b.heavy > 1
			b.mu.Unlock()
			defer func() { b.mu.Lock(); b.heavy--; b.mu.Unlock() }()
			b.started <- struct{}{}
			select {
			case <-b.hold:
				return map[string]Value{"t": c.In["t"]}, nil
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}),
		// long writes one word after the other and fails when the words in "allowed" are used up.
		def(Manifest{Type: "long", Inputs: text, Outputs: one("t", Text)}, func(ctx context.Context, c *Call) (map[string]Value, error) {
			parts, err := c.Kept(ctx)
			if err != nil {
				return nil, err
			}
			words := strings.Fields(c.In["t"].Text())
			for _, w := range words[len(parts):] {
				b.mu.Lock()
				b.allowed--
				over := b.allowed < 0
				b.mu.Unlock()
				if over {
					return nil, errors.New("the engine is gone")
				}
				b.did("word " + w)
				if err := c.Keep(ctx, w); err != nil {
					return nil, err
				}
			}
			if parts, err = c.Kept(ctx); err != nil {
				return nil, err
			}
			var all []string
			for _, p := range parts {
				var w string
				if err := json.Unmarshal(p, &w); err != nil {
					return nil, err
				}
				all = append(all, w)
			}
			return map[string]Value{"t": TextValue(strings.Join(all, " "))}, nil
		}),
		def(Manifest{Type: "choose", Inputs: text, Outputs: []Output{{ID: "y", Title: "Đúng", SameAs: "t"}, {ID: "n", Title: "Sai", SameAs: "t"}}}, func(_ context.Context, c *Call) (map[string]Value, error) {
			if strings.HasPrefix(c.In["t"].Text(), "y") {
				return map[string]Value{"y": c.In["t"]}, nil
			}
			return map[string]Value{"n": c.In["t"]}, nil
		}),
		def(Manifest{Type: "ask", Inputs: []Port{{ID: "v", Title: "Vào", Kinds: []Kind{Any}, Whole: true}}, Outputs: []Output{{ID: "o", Title: "Ra", SameAs: "v"}}, Settings: []Setting{{ID: "late", Title: "Trễ", Control: CtlText}}, Can: Can{Asks: true}}, func(_ context.Context, c *Call) (map[string]Value, error) {
			if c.Answer == nil {
				return nil, &Ask{Question: "Đúng chưa?", Value: c.In["v"], Editable: true, Fields: []Field{{ID: "f", Title: "Ghi chú", Kind: "text", Required: true}}, Late: c.Settings.Text("late"), Wait: time.Millisecond}
			}
			if !c.Answer.OK {
				f := Fail("rejected")
				f.Halt = true
				return nil, f
			}
			if c.Answer.Value != nil {
				return map[string]Value{"o": *c.Answer.Value}, nil
			}
			return map[string]Value{"o": c.In["v"]}, nil
		}),
		def(Manifest{Type: "join", Inputs: []Port{{ID: "t", Title: "Đoạn", Kinds: []Kind{Text}, Repeat: 2}}, Outputs: one("t", Text)}, func(_ context.Context, c *Call) (map[string]Value, error) {
			var l []string
			for _, v := range c.In["t"].Items {
				l = append(l, v.Text())
			}
			return map[string]Value{"t": TextValue(strings.Join(l, " "))}, nil
		}),
		def(Manifest{Type: "think", Inputs: text, Outputs: one("t", Text), Settings: []Setting{{ID: "model", Title: "Mô hình", Control: CtlModel}}, Can: Can{Role: "chat"}}, func(_ context.Context, c *Call) (map[string]Value, error) {
			b.did("think " + c.Settings.Text("model"))
			return map[string]Value{"t": c.In["t"]}, nil
		}),
		def(Manifest{Type: "number", Outputs: one("n", Number)}, func(context.Context, *Call) (map[string]Value, error) {
			return map[string]Value{"n": NumberValue(3)}, nil
		}),
		def(Manifest{Type: "prompt", Outputs: one("t", Text), Settings: []Setting{{ID: "p", Title: "Lời", Control: CtlPrompt, Required: true, Portable: true}}}, func(_ context.Context, c *Call) (map[string]Value, error) {
			s := ""
			for _, g := range c.Settings.Segments("p") {
				s += g.Text + c.In[g.Var].Text()
			}
			return map[string]Value{"t": TextValue(s)}, nil
		}),
		def(Manifest{Type: "pick", Outputs: one("f", File), Can: Can{Form: true}}, func(_ context.Context, c *Call) (map[string]Value, error) {
			v, err := c.Chosen(c.Form)
			return map[string]Value{"f": v}, err
		}),
		// copy makes a file with "copy of" in front.
		def(Manifest{Type: "copy", Inputs: []Port{{ID: "f", Title: "Tệp", Kinds: []Kind{File}}}, Outputs: one("f", File)}, func(_ context.Context, c *Call) (map[string]Value, error) {
			f, b, err := c.Open(c.In["f"])
			if err != nil {
				return nil, err
			}
			v, err := c.Save("../copy "+f.Name, append([]byte("copy of "), b...))
			return map[string]Value{"f": v}, err
		}),
		def(Manifest{Type: "show", Inputs: []Port{{ID: "v", Title: "Kết quả", Kinds: []Kind{Any}, Whole: true}}, Can: Can{Result: true}}, func(_ context.Context, c *Call) (map[string]Value, error) {
			return map[string]Value{ResultPort: c.In["v"]}, nil
		}),
	)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

type rig struct {
	*Engine
	b     *bench
	store *storage.Store
	keep  atomic.Int64
	usual atomic.Value // the name of the model for every role
}

func newRig(t *testing.T) *rig {
	t.Helper()
	s, err := storage.Open(t.Context(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	r := &rig{b: &bench{ran: map[string]int{}, hold: make(chan struct{}, 100), started: make(chan struct{}, 100)}, store: s}
	r.keep.Store(1 << 30)
	r.open(t)
	t.Cleanup(func() { r.Close() })
	return r
}

func (r *rig) open(t *testing.T) {
	t.Helper()
	e, err := Open(t.Context(), Options{Store: r.store, Nodes: r.b.nodes(t), Heavy: scheduler.NewSlot(), KeepBytes: r.keep.Load, Usual: func(context.Context, string) string { s, _ := r.usual.Load().(string); return s }})
	if err != nil {
		t.Fatal(err)
	}
	r.Engine = e
}

// graph reads a workflow from its nodes and wires.
func graph(t *testing.T, nodes string, wires ...string) *Workflow {
	t.Helper()
	w, err := Decode([]byte(`{"format":1,"id":"x","rev":1,"name":"Thử","nodes":[` + nodes + `],"edges":` + string(must(append([]string{}, wires...))) + `}`))
	if err != nil {
		t.Fatal(err)
	}
	return w
}

func (r *rig) add(t *testing.T, nodes string, wires ...string) string {
	t.Helper()
	w, err := r.Create(t.Context(), graph(t, nodes, wires...), Mine)
	if err != nil {
		t.Fatal(err)
	}
	return w.ID
}

func (r *rig) start(t *testing.T, workflow string, o StartOptions) string {
	t.Helper()
	run, problems, err := r.Start(t.Context(), workflow, o)
	if err != nil {
		t.Fatal(err, problems)
	}
	return run
}

func (r *rig) reaches(t *testing.T, run, state string) RunView {
	t.Helper()
	var v RunView
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(2 * time.Millisecond) {
		var err error
		if v, err = r.View(context.Background(), run); err != nil {
			t.Fatal(err)
		}
		if v.State == state {
			return v
		}
	}
	t.Fatalf("the run is %s %s, not %s: %+v %+v", v.State, v.Code, state, v.Nodes, v.Errors)
	return v
}

func (r *rig) do(t *testing.T, workflow string, o StartOptions) RunView {
	t.Helper()
	return r.reaches(t, r.start(t, workflow, o), "done")
}

func (v RunView) node(id string) NodeState {
	for _, n := range v.Nodes {
		if n.Node == id {
			return n
		}
	}
	return NodeState{}
}

// said is what a node gave, with "-" for a gap and brackets around lists.
func (r *rig) said(t *testing.T, run, node, port string) string {
	t.Helper()
	out, err := r.Outputs(t.Context(), run, node)
	if err != nil {
		return asFailure(err).Code
	}
	return say(out[port])
}

func say(v Value) string {
	switch {
	case v.Gap != "":
		return "-"
	case v.List:
		var l []string
		for _, i := range v.Items {
			l = append(l, say(i))
		}
		return "[" + strings.Join(l, " ") + "]"
	}
	return v.Text()
}

func text(s string) json.RawMessage { return must(s) }
