package assist

import (
	"encoding/json"
	"maps"
	"reflect"
	"slices"

	"localai/internal/flow"
	"localai/internal/lang"
)

// changes compares the workflow with the draft.
func (d *draft) changes() []Change {
	out := []Change{}
	if d.was == d.now {
		return out
	}
	rewired := d.rewired()
	seen := map[string]bool{}
	for i := range d.now.Nodes {
		n := &d.now.Nodes[i]
		if seen[n.ID] {
			continue
		}
		seen[n.ID] = true
		c := Change{Kind: "change", Node: n.ID, Name: d.title(n)}
		old := node(d.was, n.ID)
		if old == nil {
			c.Kind, old = "add", &flow.Node{Title: n.Title}
		}
		c.Wired = c.Kind == "change" && rewired[n.ID]
		if c.Settings = d.differences(old, n); c.Kind == "add" || c.Wired || len(c.Settings) > 0 {
			out = append(out, c)
		}
	}
	for i := range d.was.Nodes {
		if n := &d.was.Nodes[i]; !seen[n.ID] {
			seen[n.ID] = true
			out = append(out, Change{Kind: "remove", Node: n.ID, Name: d.title(n), Settings: []Difference{}})
		}
	}
	if d.was.Name != d.now.Name {
		out = append(out, Change{Kind: "rename", Name: d.now.Name, Settings: []Difference{}})
	}
	return out
}

func (d *draft) differences(old, now *flow.Node) []Difference {
	out := []Difference{}
	if old.Title != now.Title {
		out = append(out, Difference{"title", lang.T("Tên ô"), quoted(old.Title), quoted(now.Title)})
	}
	add := func(id, title string) {
		if a, b := old.Params[id], now.Params[id]; !same(a, b) {
			out = append(out, Difference{id, title, a, b})
		}
	}
	known := map[string]bool{}
	if m := d.of(now); m != nil {
		for _, s := range m.Settings { // in the order of the panel
			known[s.ID] = true
			add(s.ID, s.Title)
		}
	}
	all := maps.Clone(old.Params)
	if all == nil {
		all = map[string]json.RawMessage{}
	}
	maps.Copy(all, now.Params)
	for _, id := range slices.Sorted(maps.Keys(all)) {
		if !known[id] {
			add(id, id)
		}
	}
	return out
}

func quoted(s string) json.RawMessage {
	if s == "" {
		return nil
	}
	b, _ := json.Marshal(s) // a string
	return b
}

func same(a, b json.RawMessage) bool {
	var x, y any
	_, _ = json.Unmarshal(orNull(a), &x), json.Unmarshal(orNull(b), &y)
	return reflect.DeepEqual(x, y)
}

func orNull(raw json.RawMessage) json.RawMessage {
	if len(raw) == 0 {
		return json.RawMessage("null")
	}
	return raw
}

// rewired finds the nodes that stay and get something else. When the other end is new or gone, the wire only follows from that and is not counted.
func (d *draft) rewired() map[string]bool {
	type spot struct{ node, port string }
	collect := func(w *flow.Workflow) map[spot][]flow.Edge {
		m := map[spot][]flow.Edge{}
		for _, e := range w.Edges {
			m[spot{e.To, e.In}] = append(m[spot{e.To, e.In}], e)
		}
		for _, l := range m {
			slices.SortFunc(l, byPort)
		}
		return m
	}
	a, b := collect(d.was), collect(d.now)
	out := map[string]bool{}
	look := func(s spot) {
		if slices.Equal(a[s], b[s]) {
			return
		}
		for _, e := range a[s] {
			if !slices.Contains(b[s], e) && node(d.was, e.From) != nil && node(d.now, e.From) == nil {
				return
			}
		}
		for _, e := range b[s] {
			if !slices.Contains(a[s], e) && node(d.was, e.From) == nil {
				return
			}
		}
		if node(d.was, s.node) != nil {
			out[s.node] = true
			return
		}
		for _, e := range a[s] { // it led to a node that was never there
			if !slices.Contains(b[s], e) {
				out[e.From] = true
			}
		}
	}
	for s := range a {
		look(s)
	}
	for s := range b {
		look(s)
	}
	return out
}
