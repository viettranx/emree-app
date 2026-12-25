package assist

import (
	"encoding/json"
	"regexp"
	"slices"
	"strings"

	"localai/internal/flow"
)

// A text with variables is written for the model as one text: {{v_name}} is a port, {{v_name.Field}} a part of what comes there, {{Field}} a part of the data of the node, and {{date}}, {{month}} and {{index}} come from the app.

var (
	autos    = []string{"date", "month", "index"}
	varIn    = regexp.MustCompile(`\{\{\s*([^{}\n]{1,200}?)\s*\}\}|\{(v_[A-Za-z0-9_-]{1,60})\}`)
	varShape = regexp.MustCompile(`^v_[A-Za-z0-9_-]{1,60}$`)
)

func written(g flow.Segment) string {
	switch {
	case g.Auto != "":
		return "{{" + g.Auto + "}}"
	case g.Var != "" && g.Field != "":
		return "{{" + g.Var + "." + g.Field + "}}"
	case g.Var+g.Field != "":
		return "{{" + g.Var + g.Field + "}}"
	}
	return g.Text
}

func flat(raw json.RawMessage) string {
	var list []flow.Segment
	_ = json.Unmarshal(raw, &list) // what cannot be read is a problem of the workflow and is shown as one
	var b strings.Builder
	for _, g := range list {
		b.WriteString(written(g))
	}
	return b.String()
}

// segments reads such a text. A variable that was there before keeps its look and its name.
func (d *draft) segments(w *flow.Workflow, m *flow.Manifest, id, text string, old json.RawMessage) ([]flow.Segment, error) {
	var before []flow.Segment
	_ = json.Unmarshal(old, &before) // see flat
	out := []flow.Segment{}
	at := 0
	add := func(s string) {
		if s != "" {
			out = append(out, flow.Segment{Text: s})
		}
	}
	for _, x := range varIn.FindAllStringSubmatchIndex(text, -1) {
		add(text[at:x[0]])
		at = x[1]
		name := ""
		if x[2] >= 0 {
			name = text[x[2]:x[3]]
		} else {
			name = text[x[4]:x[5]]
		}
		if i := slices.IndexFunc(before, func(g flow.Segment) bool { return written(g) == "{{"+name+"}}" && g.Var+g.Field+g.Auto != "" }); i >= 0 {
			out = append(out, before[i])
			continue
		}
		port, field, _ := strings.Cut(name, ".")
		switch {
		case slices.Contains(autos, name):
			out = append(out, flow.Segment{Auto: name})
		case varShape.MatchString(port):
			out = append(out, flow.Segment{Var: port, Field: field, Label: strings.ReplaceAll(strings.TrimPrefix(port, "v_"), "_", " ")})
		case node(w, port) != nil && varShape.MatchString("v_"+port): // it named the node whose result it wants
			out = append(out, flow.Segment{Var: "v_" + port, Label: shorten(d.title(node(w, port)), maxLabel, "")})
		case !slices.ContainsFunc(m.Inputs, func(p flow.Port) bool { return p.ID == "d" }):
			return nil, no("Mục %s: không có dữ liệu «%s». Chỗ trống phải viết {{v_ten}}, rồi nối dây tới cổng v_ten.", id, label(name))
		default:
			out = append(out, flow.Segment{Field: name})
		}
	}
	add(text[at:])
	return out, nil
}
