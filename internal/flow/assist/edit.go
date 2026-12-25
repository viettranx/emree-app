package assist

import (
	"encoding/json"
	"maps"
	"slices"
	"strings"

	"localai/internal/flow"
)

// add makes a node. With after it stands behind a port, with before it feeds one, and with both it goes into the wire between them.
func (d *draft) add(kind, title string, settings map[string]any, after, before string) (id string, err error) {
	m, err := d.kind(kind)
	if err != nil {
		return "", err
	}
	id = d.freeID(m.Type)
	return id, d.apply(func(w *flow.Workflow) error {
		var a, b end // looked for before the new node is there, which may have the same name
		var err error
		if after != "" {
			if a, err = d.end(w, after, ""); err != nil {
				return err
			}
		}
		if before != "" {
			if b, err = d.end(w, before, ""); err != nil {
				return err
			}
		}
		w.Nodes = append(w.Nodes, flow.Node{ID: id, Type: m.Type + "@" + itoa(m.Version)})
		if title = tidy(title); title == "" {
			title = m.Title
		}
		if err := d.set(w, id, title, settings); err != nil {
			return err
		}
		var between []flow.Edge
		if a.Node != nil && b.Node != nil {
			w.Edges = slices.DeleteFunc(w.Edges, func(e flow.Edge) bool {
				hit := e.From == a.ID && e.To == b.ID && (a.port == "" || a.port == e.Out) && (b.port == "" || b.port == e.In)
				if hit {
					between = append(between, e)
				}
				return hit
			})
			if len(between) > 0 {
				a.port, b.port = between[0].Out, between[0].In
			}
		}
		n := end{Node: node(w, id)}
		if a.Node != nil {
			if _, err := d.link(w, a, n); err != nil {
				return err
			}
		}
		if b.Node != nil {
			if _, err := d.link(w, n, b); err != nil {
				return err
			}
		}
		for i, e := range between {
			if i > 0 { // the other wires between the two go through the new node as well
				if _, err := d.link(w, n, end{b.Node, e.In}); err != nil {
					return err
				}
			}
		}
		d.put(w, id)
		return nil
	})
}

// remove takes a node away. What it only passed on goes from the node before it to the ones behind it.
func (d *draft) remove(ref string) (name string, joined []flow.Edge, err error) {
	err = d.apply(func(w *flow.Workflow) error {
		n, err := d.find(w, ref)
		if err != nil {
			return err
		}
		id := n.ID
		name = d.title(n)
		gives := d.reg.Gives(w)
		var into, from []flow.Edge
		w.Edges = slices.DeleteFunc(w.Edges, func(e flow.Edge) bool {
			switch {
			case e.To == id:
				into = append(into, e)
			case e.From == id:
				from = append(from, e)
			default:
				return false
			}
			return true
		})
		w.Nodes = slices.DeleteFunc(w.Nodes, func(n flow.Node) bool { return n.ID == id })
		for i, g := range w.Groups {
			if slices.Contains(g.Nodes, id) {
				w.Groups[i].Nodes = slices.DeleteFunc(slices.Clone(g.Nodes), func(x string) bool { return x == id })
			}
		}
		w.Groups = slices.DeleteFunc(w.Groups, func(g flow.Group) bool { return len(g.Nodes) == 0 })
		for _, b := range from {
			for _, a := range into {
				e := flow.Edge{From: a.From, Out: a.Out, To: b.To, In: b.In}
				if a.From == id || !alike(gives[a.From][a.Out].Kind, gives[id][b.Out].Kind) || slices.Contains(w.Edges, e) {
					continue
				}
				try := *w
				try.Edges = append(slices.Clone(w.Edges), e)
				if d.wrong(w, &try) == nil {
					w.Edges, joined = try.Edges, append(joined, e)
					break
				}
			}
		}
		delete(d.loose, id)
		return nil
	})
	return name, joined, err
}

// alike says whether one thing can stand in for the other: a transcript is also a text.
func alike(a, b flow.Kind) bool {
	words := []flow.Kind{flow.Text, flow.Transcript}
	return a != "" && (a == b || slices.Contains(words, a) && slices.Contains(words, b))
}

// change gives a node another name or other settings.
func (d *draft) change(ref, title string, settings map[string]any) (id string, err error) {
	err = d.apply(func(w *flow.Workflow) error {
		n, err := d.find(w, ref)
		if err != nil {
			return err
		}
		id = n.ID
		if title = tidy(title); title == "" && len(settings) == 0 {
			return no("Chưa nói đổi gì. Cần title hoặc settings.")
		}
		was := copyOf(w)
		if err := d.set(w, id, title, settings); err != nil {
			return err
		}
		// A wire into a port that went away with a setting goes too.
		_, list := d.reg.Check(was)
		had := func(port string) bool {
			return !slices.ContainsFunc(list, func(p flow.Problem) bool { return p.Code == "wire_port" && p.Node == id && p.Port == port })
		}
		_, now := d.reg.Check(w)
		for _, p := range now {
			if p.Code == "wire_port" && p.Node == id && had(p.Port) {
				w.Edges = slices.DeleteFunc(w.Edges, func(e flow.Edge) bool { return e.To == id && e.In == p.Port })
			}
		}
		return nil
	})
	return id, err
}

// set writes the name and the settings of a node in w.
func (d *draft) set(w *flow.Workflow, id, title string, settings map[string]any) error {
	n := node(w, id)
	m := d.of(n)
	if m == nil && len(settings) > 0 {
		return no("App không biết loại của ô %s nên không đổi mục nào của nó được.", label(id))
	}
	params, changed := maps.Clone(n.Params), false
	if params == nil {
		params = map[string]json.RawMessage{}
	}
	given := map[string]any{}
	for k, v := range settings {
		s, err := settingFor(m, k)
		if err != nil {
			return err
		}
		given[s.ID] = v
	}
	if title != "" && title != n.Title {
		// What the person sees when running is named after the node, unless somebody named it otherwise.
		if m != nil && (m.Can.Form || m.Can.Result) && given["name"] == nil {
			if s := setting(m, "name"); s != nil && s.Control == flow.CtlText && (len(n.Params["name"]) == 0 || same(n.Params["name"], quoted(n.Title))) {
				given["name"] = title
			}
		}
		n.Title = title
	}
	if m == nil {
		return nil
	}
	effective, _ := d.reg.Settings(*n)
	for i := range m.Settings {
		s := &m.Settings[i]
		v, ok := given[s.ID]
		if !ok {
			continue
		}
		raw, err := d.read(w, m, s, v, params[s.ID])
		if err != nil {
			return err
		}
		if raw == nil {
			delete(params, s.ID)
			changed = true
		} else if !same(raw, effective[s.ID]) {
			params[s.ID], changed = raw, true
		}
	}
	if changed {
		n.Params = params
	}
	effective, _ = d.reg.Settings(*n)
	for i := range m.Settings {
		if s := &m.Settings[i]; given[s.ID] != nil && !s.Shown(effective) {
			for other, v := range s.ShowIf {
				return no("Mục %s chỉ có tác dụng khi mục %s là %s. Hãy đặt cả hai, hoặc bỏ mục này.", s.ID, other, v)
			}
		}
	}
	return nil
}

func settingFor(m *flow.Manifest, name string) (*flow.Setting, error) {
	var ids []string
	for i := range m.Settings {
		s := &m.Settings[i]
		if s.ID == name || plain(s.ID) == plain(name) || plain(s.Title) == plain(name) {
			return s, nil
		}
		if mayset(s) {
			ids = append(ids, s.ID+" ("+s.Title+")")
		}
	}
	for _, w := range []string{"folder", "path", "dir", "file", "thu muc", "duong dan", "noi luu", "tep"} {
		if strings.Contains(plain(name), w) {
			return nil, no("«%s»: chọn tệp hay thư mục trên máy là việc của người dùng, bạn không đặt được. Đừng thử lại, cuối cùng hãy nhắc họ chọn.", label(name))
		}
	}
	return nil, no("Ô loại %s không có mục «%s». Các mục: %s.", m.Type, label(name), strings.Join(ids, ", "))
}

// tidy brings a name onto one line, with the length that the app allows.
func tidy(s string) string { return shorten(strings.Join(strings.Fields(s), " "), 100, "") }

// start puts a built-in workflow into an empty draft. The draft stays the person's own: its id and name do not change.
func (d *draft) start(ref string) (*flow.Workflow, error) {
	var names []string
	for _, r := range d.ready {
		if r.ID == strings.TrimSpace(ref) || plain(r.Name) == plain(ref) {
			return r, d.apply(func(w *flow.Workflow) error {
				if len(w.Nodes) > 0 {
					return no("Bản nháp đã có ô rồi nên không thay bằng mẫu được. Hãy sửa tiếp trên bản nháp.")
				}
				c := copyOf(r)
				w.Nodes, w.Edges, w.Groups = c.Nodes, c.Edges, c.Groups
				w.Base = r.ID
				w.Notes = append(slices.Clone(w.Notes), r.Notes...)
				if w.About == "" {
					w.About = r.About
				}
				if w.Icon == "" {
					w.Icon = r.Icon
				}
				if w.Group == "" {
					w.Group = r.Group
				}
				return nil
			})
		}
		names = append(names, r.ID+" ("+r.Name+")")
	}
	return nil, no("Không có mẫu «%s». Các mẫu: %s.", label(ref), strings.Join(names, ", "))
}
