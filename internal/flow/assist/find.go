package assist

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"localai/internal/flow"
	"localai/internal/lang"
	"localai/internal/llm"
)

const (
	mostFound = 4
	cutMark   = "[…]" // stands where a long value was cut
	wholeText = 6000  // letters of a value that the model asked to see
)

// lookup answers find_nodes: kinds of nodes that fit some words, or one node of the draft with all it has.
func (d *draft) lookup(words string) (string, error) {
	if strings.TrimSpace(words) == "" {
		return "", no("Thiếu words: vài từ về việc cần làm, tên loại ô, hoặc id của một ô.")
	}
	if n := node(d.now, strings.TrimSpace(words)); n != nil {
		text := llm.Frame(lang.T("Ô %s", label(n.ID)), d.line(n, wholeText))
		if m := d.of(n); m != nil {
			text += "\n" + lang.T("Loại ô này:") + "\n" + d.about(m, true)
		}
		return text, nil
	}
	found := d.search(words)
	if len(found) == 0 {
		return "", no("Không có loại ô nào hợp với «%s». Thử từ khác trong danh sách các loại ô. Nếu không ô nào làm được việc này thì nói thật với người dùng.", label(words))
	}
	var b strings.Builder
	for _, m := range found {
		b.WriteString(d.about(m, len(found) == 1) + "\n")
	}
	return b.String() + lang.T("Dùng add_node với type là tên ở đầu dòng."), nil
}

// search returns the kinds that fit best. An exact name stands alone.
func (d *draft) search(words string) []*flow.Manifest {
	type hit struct {
		m     *flow.Manifest
		score int
	}
	want := plain(words)
	parts := strings.Fields(want)
	var hits []hit
	for i := range d.list {
		m := &d.list[i]
		title := plain(m.Title)
		if name, _, _ := strings.Cut(want, "@"); name == m.Type || want == title {
			return []*flow.Manifest{m}
		}
		more := []string{plain(m.About), strings.ReplaceAll(m.Type, ".", " ")}
		for _, w := range m.Words {
			more = append(more, plain(w))
		}
		h := hit{m: m}
		if strings.Contains(want, title) {
			h.score += 6
		}
		for _, w := range more[2:] {
			if strings.Contains(want, w) {
				h.score += 5
			}
		}
		for _, p := range parts {
			if slices.Contains(strings.Fields(title), p) {
				h.score += 3
			}
			if slices.Contains(strings.Fields(strings.Join(more, " ")), p) {
				h.score += 2
			}
		}
		if h.score > 0 {
			hits = append(hits, h)
		}
	}
	slices.SortStableFunc(hits, func(a, b hit) int { return b.score - a.score })
	var out []*flow.Manifest
	for _, h := range hits[:min(len(hits), mostFound)] {
		if h.score*2 >= hits[0].score { // a common word alone says little beside a real hit
			out = append(out, h.m)
		}
	}
	return out
}

// kind reads the type of a new node.
func (d *draft) kind(words string) (*flow.Manifest, error) {
	found := d.search(words)
	if len(found) == 1 {
		return found[0], nil
	}
	var names []string
	for _, m := range found {
		names = append(names, m.Type+" ("+m.Title+")")
	}
	if len(names) > 0 {
		return nil, no("Không có loại ô «%s». Có thể là: %s.", label(words), strings.Join(names, ", "))
	}
	return nil, no("Không có loại ô «%s». Chỉ dùng các loại ô trong danh sách.", label(words))
}

// about describes a kind of node: its ports, and its settings with what they take.
func (d *draft) about(m *flow.Manifest, all bool) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s: %s. %s.\n  %s\n", m.Type, m.Title, m.About, portsOf(m, nil))
	var more []string
	for i := range m.Settings {
		s := &m.Settings[i]
		if !mayset(s) {
			continue
		}
		if s.Advanced && !all {
			more = append(more, s.ID+" ("+s.Title+")")
			continue
		}
		b.WriteString("  " + lang.T("mục %s (%s): %s", s.ID, s.Title, form(s)))
		if s.Default != nil {
			raw, _ := json.Marshal(s.Default) // the registry has read it before
			b.WriteString(", " + lang.T("mặc định %s", shorten(string(raw), 80, "…")))
		} else if s.Required {
			b.WriteString(", " + lang.T("bắt buộc"))
		}
		for id, v := range s.ShowIf {
			b.WriteString(", " + lang.T("chỉ khi %s=%s", id, v))
		}
		if s.Portable {
			b.WriteString(", " + lang.T("nhận được dây"))
		}
		b.WriteString("\n")
	}
	if len(more) > 0 {
		b.WriteString("  " + lang.T("mục khác: %s", strings.Join(more, ", ")) + "\n")
	}
	return b.String()
}

func portsOf(m *flow.Manifest, gaps []flow.Segment) string {
	var in, out []string
	for _, p := range m.Inputs {
		var kinds []string
		for _, k := range p.Kinds {
			kinds = append(kinds, k.Name())
		}
		text := p.ID
		if p.Repeat > 0 {
			text += "_1, " + p.ID + "_2…"
		}
		text += " (" + p.Title + ": " + strings.Join(kinds, lang.T(" hoặc "))
		if p.List {
			text += ", " + lang.T("nhiều dây")
		}
		if p.Optional {
			text += ", " + lang.T("không bắt buộc")
		}
		in = append(in, text+")")
	}
	for _, g := range gaps {
		in = append(in, g.Var)
	}
	for _, o := range m.Outputs {
		kind := o.Kind.Name()
		if o.SameAs != "" {
			kind = lang.T("cùng loại với %s", o.SameAs)
		} else if o.Kind == "" {
			kind = lang.T("tuỳ mục %s", o.KindFrom)
		}
		if o.List {
			kind = lang.T("danh sách %s", kind)
		}
		out = append(out, o.ID+" ("+o.Title+": "+kind+")")
	}
	text := lang.T("cổng vào: không có")
	if len(in) > 0 {
		text = lang.T("cổng vào: %s", strings.Join(in, ", "))
	}
	if len(out) == 0 {
		return text + "; " + lang.T("không có cổng ra")
	}
	return text + "; " + lang.T("cổng ra: %s", strings.Join(out, ", "))
}

// ports describes the ports of a node in the draft.
func (d *draft) ports(n *flow.Node) string {
	if m := d.of(n); m != nil {
		return portsOf(m, d.gaps(n))
	}
	return lang.T("loại lạ, app không biết các cổng")
}

// line describes a node with the settings that were chosen, each up to a number of letters.
func (d *draft) line(n *flow.Node, most int) string {
	name, _, _ := strings.Cut(n.Type, "@")
	b := label(n.ID) + " | " + label(name) + " | " + label(d.title(n))
	if n.Disabled != "" {
		b += " | " + lang.T("đang tắt")
	}
	m := d.of(n)
	if m == nil || most == 0 {
		return b
	}
	var set []string
	for i := range m.Settings {
		s := &m.Settings[i]
		raw := n.Params[s.ID]
		if len(raw) == 0 || string(raw) == "null" {
			continue
		}
		text := lang.T("(người dùng đã chọn)")
		if s.Control == flow.CtlPrompt {
			quote, _ := json.Marshal(shorten(flat(raw), most, cutMark)) // a string
			text = string(quote)
		} else if mayset(s) {
			var tight bytes.Buffer
			_ = json.Compact(&tight, raw) // it was read as JSON before
			text = shorten(tight.String(), most, cutMark)
		}
		set = append(set, s.ID+"="+text)
	}
	if len(set) > 0 {
		b += " | " + strings.Join(set, "; ")
	}
	return b
}

// describe writes the workflow down for the model.
func (d *draft) describe(w *flow.Workflow, most int) string {
	var b strings.Builder
	b.WriteString(lang.T("Tên: %s", label(w.Name)) + "\n")
	if w.About != "" {
		b.WriteString(lang.T("Mô tả: %s", shorten(w.About, 200, "…")) + "\n")
	}
	if len(w.Nodes) == 0 {
		return b.String() + lang.T("Chưa có ô nào.")
	}
	b.WriteString(lang.T("Các ô (id | loại | tên | các mục đã đặt):") + "\n")
	for i := range w.Nodes {
		b.WriteString(d.line(&w.Nodes[i], most) + "\n")
	}
	b.WriteString(lang.T("Dây:"))
	for _, e := range w.Edges {
		b.WriteString(" " + wire(e))
	}
	return b.String()
}

func wire(e flow.Edge) string { return e.From + "." + e.Out + ">" + e.To + "." + e.In }
