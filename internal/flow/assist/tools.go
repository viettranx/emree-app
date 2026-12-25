package assist

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"localai/internal/flow"
	"localai/internal/lang"
	"localai/internal/llm"
)

// The tools, with the word for them in a Step.
var stepOf = map[string]string{"find_nodes": "find", "start_from": "start_from", "add_node": "add", "remove_node": "remove", "connect": "connect", "disconnect": "disconnect", "change_node": "change", "rename_workflow": "rename"}

const askPerson = "ask_person"

func tool(name, about, required, props string) llm.Tool {
	return llm.Tool{Name: name, Description: lang.T(about), Parameters: json.RawMessage(`{"type":"object","properties":{` + props + `},"required":[` + required + `]}`)}
}

func prop(name, about string) string {
	return `"` + name + `":{"type":"string","description":"` + lang.T(about) + `"}`
}

// tools are what the model may use. fresh is for an empty workflow, which may begin with a built-in one.
func tools(fresh bool) []llm.Tool {
	settingsProp := `"settings":{"type":"object","description":"` + lang.T("Các mục cần đặt: tên mục và giá trị") + `"}`
	list := []llm.Tool{
		tool("find_nodes", "Tìm loại ô theo việc cần làm, xem cổng và các mục của nó. Đưa id của một ô trong bản nháp thì xem đủ các mục của ô đó.", `"words"`, prop("words", "Vài từ, tên loại ô, hoặc id của ô")),
		tool("add_node", "Thêm một ô. Có after thì ô mới nhận kết quả của ô đó, có before thì đưa kết quả sang ô đó, có cả hai thì chen vào giữa.", `"type","title"`,
			prop("type", "Loại ô, ví dụ ai.ask")+","+prop("title", "Tên ngắn, dễ hiểu")+","+settingsProp+","+prop("after", "id.cổng đứng trước, ví dụ read.t")+","+prop("before", "id.cổng đứng sau")),
		tool("change_node", "Đổi tên hoặc các mục của một ô.", `"node"`, prop("node", "id của ô")+","+prop("title", "Tên mới")+","+settingsProp),
		tool("remove_node", "Bỏ một ô. App tự nối ô trước với ô sau khi hợp.", `"node"`, prop("node", "id của ô")),
		tool("connect", "Nối một dây từ cổng ra tới cổng vào.", `"from","to"`, prop("from", "id.cổng ra, ví dụ read.t")+","+prop("to", "id.cổng vào, ví dụ sum.t")),
		tool("disconnect", "Bỏ một dây.", `"from","to"`, prop("from", "id.cổng ra")+","+prop("to", "id.cổng vào")),
		tool("rename_workflow", "Đổi tên quy trình.", `"name"`, prop("name", "Tên mới")),
		tool(askPerson, "Hỏi người dùng một câu khi thiếu điều quan trọng, trước khi sửa gì. Câu hỏi kết thúc lượt này.", `"question","choices"`,
			prop("question", "Câu hỏi ngắn")+`,"choices":{"type":"array","description":"`+lang.T("2 đến 4 lựa chọn")+`","items":{"type":"object","properties":{`+prop("text", "Lựa chọn, vài chữ")+","+prop("hint", "Một câu giải thích ngắn")+`},"required":["text"]}}`),
	}
	if fresh {
		list = append([]llm.Tool{tool("start_from", "Bắt đầu từ một mẫu có sẵn, rồi sửa tiếp. Hợp hơn là dựng từ đầu.", `"workflow"`, prop("workflow", "id của mẫu"))}, list...)
	}
	return list
}

// args are the words of a model: anything may be in them, or missing.
type args map[string]any

func (a args) text(names ...string) string {
	for _, n := range names {
		switch v := a[n].(type) {
		case string:
			if v = strings.TrimSpace(v); v != "" {
				return v
			}
		case []any:
			var list []string
			for _, x := range v {
				if s, ok := x.(string); ok {
					list = append(list, s)
				}
			}
			if len(list) > 0 {
				return strings.Join(list, " ")
			}
		}
	}
	return ""
}

// settings returns the values for a node. Small models also write them beside the other words, or as JSON in a text.
func (a args) settings(known ...string) map[string]any {
	out := map[string]any{}
	switch v := a["settings"].(type) {
	case map[string]any:
		out = v
	case string:
		_ = json.Unmarshal([]byte(v), &out) // anything else is left out, and the model sees what was not set
	}
	if out == nil {
		out = map[string]any{}
	}
	for k, v := range a {
		if k != "settings" && !slices.Contains(known, k) && out[k] == nil {
			out[k] = v
		}
	}
	return out
}

// asked is what ask_person ends with.
type asked struct {
	text    string
	choices []Choice
}

func ask(a args) (*asked, error) {
	q := &asked{text: shorten(a.text("question", "text"), 500, "…"), choices: []Choice{}}
	if q.text == "" {
		return nil, no("Thiếu question.")
	}
	list, _ := a["choices"].([]any)
	for _, x := range list {
		var c Choice
		switch v := x.(type) {
		case string:
			c.Text = v
		case map[string]any:
			c.Text, c.Hint = args(v).text("text", "title", "label"), args(v).text("hint", "description")
		}
		if c = (Choice{tidy(c.Text), shorten(c.Hint, 200, "…")}); c.Text != "" && len(q.choices) < 4 {
			q.choices = append(q.choices, c)
		}
	}
	if len(q.choices) == 1 { // one is no choice
		return nil, no("Cần 2 đến 4 lựa chọn trong choices.")
	}
	return q, nil
}

// use does one call. It fills in the step and returns what the model is told.
func (d *draft) use(name string, a args, s *Step) (string, error) {
	switch name {
	case "find_nodes":
		words := a.text("words", "query", "node", "type")
		s.Name = label(words)
		return d.lookup(words)
	case "start_from":
		ref := a.text("workflow", "name", "id")
		s.Name = label(ref)
		w, err := d.start(ref)
		if err != nil {
			return "", err
		}
		s.Name = w.Name
		return d.next(lang.T("Đã lấy mẫu. Bản nháp bây giờ:") + "\n" + llm.Frame(lang.T("Bản nháp"), d.describe(d.now, 200))), nil
	case "add_node":
		title, kind := a.text("title"), a.text("type", "kind")
		s.Name = label(title)
		id, err := d.add(kind, title, a.settings("type", "kind", "title", "after", "before"), a.text("after"), a.text("before"))
		if err != nil {
			return "", err
		}
		n := node(d.now, id)
		s.Name = d.title(n)
		text := lang.T("Đã thêm ô, id là %s. Ô này có %s.", id, d.ports(n))
		for _, e := range d.now.Edges {
			if e.From == id || e.To == id {
				text += " " + lang.T("Dây %s.", wire(e))
			}
		}
		return d.next(text), nil
	case "remove_node":
		ref := a.text("node", "id")
		s.Name = label(ref)
		title, joined, err := d.remove(ref)
		if title != "" {
			s.Name = title
		}
		if err != nil {
			return "", err
		}
		text := lang.T("Đã bỏ ô.")
		for _, e := range joined {
			text += " " + lang.T("Đã nối thẳng %s.", wire(e))
		}
		return d.next(text), nil
	case "connect", "disconnect":
		return d.rewire(name, a, s)
	case "change_node":
		ref := a.text("node", "id")
		s.Name = d.called(ref)
		id, err := d.change(ref, a.text("title"), a.settings("node", "id", "title"))
		if id != "" {
			s.Name = d.called(id)
		}
		if err != nil {
			return "", err
		}
		return d.next(lang.T("Đã đổi ô %s.", label(id))), nil
	case "rename_workflow":
		title := tidy(a.text("name", "title"))
		s.Name = title
		if title == "" {
			return "", no("Thiếu name.")
		}
		if err := d.apply(func(w *flow.Workflow) error { w.Name = title; return nil }); err != nil {
			return "", err
		}
		return d.next(lang.T("Đã đổi tên quy trình.")), nil
	}
	return "", no("Không có công cụ tên này.")
}

func (d *draft) rewire(name string, a args, s *Step) (string, error) {
	from, to := a.text("from", "from_node"), a.text("to", "to_node")
	if x, y, ok := strings.Cut(from, ">"); ok && to == "" { // the whole wire in one
		from, to = x, y
	}
	out, in := a.text("from_port", "out"), a.text("to_port", "in")
	s.Name, s.To = d.called(from), d.called(to)
	if name == "disconnect" {
		gone, err := d.disconnect(from, out, to, in)
		if err != nil {
			return "", err
		}
		var list []string
		for _, e := range gone {
			list = append(list, wire(e))
		}
		return d.next(lang.T("Đã bỏ dây %s.", strings.Join(list, " "))), nil
	}
	before := d.now
	e, err := d.connect(from, out, to, in)
	if err != nil {
		return "", err
	}
	text := lang.T("Đã nối %s.", wire(e))
	for _, x := range before.Edges {
		if x.To == e.To && x.In == e.In && !slices.Contains(d.now.Edges, x) {
			text += " " + lang.T("Dây cũ %s đã được thay.", wire(x))
		}
	}
	return d.next(text), nil
}

// called is the title of the node that the model means, for the person.
func (d *draft) called(ref string) string {
	if e, err := d.end(d.now, ref, ""); err == nil {
		return d.title(e.Node)
	}
	return label(ref)
}

// next adds to a result what is still to be done, so that a small model does not have to remember it.
func (d *draft) next(text string) string {
	for i := range d.now.Nodes {
		n := &d.now.Nodes[i]
		m := d.of(n)
		if node(d.was, n.ID) == nil && m != nil && !m.Can.Result && !slices.ContainsFunc(d.now.Edges, func(e flow.Edge) bool { return e.From == n.ID }) {
			text += "\n" + lang.T("Kết quả của ô %s chưa đi đâu.", n.ID)
		}
	}
	left := d.left()
	if len(left) == 0 {
		return text + "\n" + lang.T("Bản nháp không có lỗi mới. Đủ điều người dùng cần thì trả lời họ.")
	}
	return text + "\n" + lang.T("Còn phải làm:") + "\n" + d.bullets(left)
}

const mostListed = 8

func (d *draft) bullets(problems []flow.Problem) string {
	var b strings.Builder
	for _, p := range problems[:min(len(problems), mostListed)] {
		b.WriteString("- " + d.words(p, d.now) + "\n")
	}
	if n := len(problems) - mostListed; n > 0 {
		b.WriteString("- " + lang.T("và %d chỗ nữa", n) + "\n")
	}
	return b.String()
}

// told is what the model reads when a call did not work.
func told(err error) string {
	if r := refused(""); errors.As(err, &r) {
		return lang.T("Lỗi: %s", string(r))
	}
	return lang.T("Lỗi: không làm được việc này.")
}
