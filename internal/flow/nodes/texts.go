package nodes

import (
	"bytes"
	"context"
	"encoding/json"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"localai/internal/flow"
	"localai/internal/lang"
)

func textTemplate() flow.Definition {
	return flow.Definition{
		Manifest: flow.Manifest{Type: "text.template", Version: 1, Group: "doc", Icon: "layout-template", Title: "Điền vào mẫu chữ", About: "Đặt dữ liệu vào chỗ trống",
			// Optional, because a template may live from its variables alone. Verify asks for it when a field of it is used.
			Inputs:  []flow.Port{{ID: "d", Title: "Dữ liệu", Kinds: []flow.Kind{flow.JSON}, Optional: true}},
			Outputs: []flow.Output{{ID: "t", Title: "Chữ", Kind: flow.Text}},
			Settings: []flow.Setting{
				{ID: "template", Title: "Mẫu", Control: flow.CtlPrompt, Required: true},
				{ID: "lists", Title: "Kiểu danh sách", Advanced: true, Control: flow.CtlSegmented, Default: "bullets", Options: []flow.Option{{ID: "bullets", Title: "Gạch đầu dòng"}, {ID: "table", Title: "Bảng"}, {ID: "numbers", Title: "Đánh số"}}},
				{ID: "empty", Title: "Mục nào trống thì", Advanced: true, Control: flow.CtlSelect, Default: "drop", Options: []flow.Option{{ID: "drop", Title: "Bỏ cả mục"}, {ID: "unknown", Title: "Ghi “Chưa rõ”"}}},
			}},
		Run: func(_ context.Context, c *flow.Call) (map[string]flow.Value, error) {
			s, ok := compose(c)
			if !ok {
				return nil, flow.Fail("value_too_big")
			}
			return out("t", flow.TextValue(s)), nil
		},
		Verify: func(s flow.Settings, wired func(string) bool) []*flow.Failure {
			for _, g := range s.Segments("template") {
				if g.Field != "" && g.Var == "" && !wired("d") {
					return []*flow.Failure{flow.Fail("input_missing", "input", "d")}
				}
			}
			return nil
		},
	}
}

// paragraph is what stands between two empty lines. It goes when it has variables and none of them has a value.
type paragraph struct {
	text          strings.Builder
	chips, filled int
}

func (p *paragraph) gone() bool { return p.chips > 0 && p.filled == 0 }
func (p *paragraph) heading() bool {
	return p.chips == 0 && strings.HasPrefix(p.text.String(), "#") && !strings.Contains(strings.TrimSpace(p.text.String()), "\n")
}

// cellBar stands for a bar inside a cell: the writer of Word files takes every real one for the edge of a cell.
const cellBar = "¦"

// compose returns false when the text gets too long: a template can name the same long text many times.
func compose(c *flow.Call) (string, bool) {
	size := 0
	list := []*paragraph{{}}
	last := func() *paragraph { return list[len(list)-1] }
	style, unknown := c.Settings.Text("lists"), c.Settings.Text("empty") == "unknown"
	for _, g := range c.Settings.Segments("template") {
		if g.Var == "" && g.Field == "" {
			for i, t := range strings.Split(g.Text, "\n\n") {
				if i > 0 {
					list = append(list, &paragraph{})
				}
				last().text.WriteString(t)
			}
			continue
		}
		s := lookup(c, g, style)
		if s == "" {
			if s = g.Empty; s == "" && unknown {
				s = lang.T("Chưa rõ")
			}
		}
		if size += len(s); size > flow.MaxResult {
			return "", false
		}
		last().chips++
		if s != "" {
			last().filled++
			if now := last().text.String(); strings.HasPrefix(now[strings.LastIndexByte(now, '\n')+1:], "|") { // a cell of a table in the template
				s = strings.ReplaceAll(oneLine(s), "|", cellBar)
			}
			last().text.WriteString(s)
		}
	}
	var kept []string
	for i, p := range list {
		if p.gone() || p.heading() && nothingUnder(list[i+1:]) {
			continue
		}
		kept = append(kept, p.text.String())
	}
	return strings.Join(kept, "\n\n"), true
}

// nothingUnder says whether everything up to the next heading is gone.
func nothingUnder(list []*paragraph) bool {
	for i, p := range list {
		if p.heading() {
			return i > 0
		}
		if !p.gone() {
			return false
		}
	}
	return len(list) > 0
}

func lookup(c *flow.Call, g flow.Segment, style string) string {
	port := g.Var
	if port == "" {
		port = "d"
	}
	v, ok := c.In[port]
	if !ok {
		return ""
	}
	raw := v.Data
	switch v.Kind {
	case flow.Transcript:
		return look(v.Text(), g.Format)
	case flow.File:
		if f := v.Files(); len(f) == 1 {
			return f[0].Name
		}
		return ""
	case flow.Table:
		if t, ok := v.Grid(); ok {
			head, rows := markdown(t, cellBar)
			return head + "\n" + strings.Join(rows, "\n")
		}
		return ""
	}
	if g.Field != "" {
		if raw, ok = v.Field(g.Field); !ok {
			return ""
		}
	}
	return look(show(raw, g.Format, style), g.Format)
}

func look(s, format string) string {
	switch format {
	case "upper":
		return strings.ToUpper(s)
	case "date":
		for _, l := range []string{time.DateOnly, time.RFC3339} {
			if t, err := time.Parse(l, s); err == nil {
				return lang.Day(t)
			}
		}
	}
	return s
}

// show writes a value for people.
func show(raw json.RawMessage, format, style string) string {
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	var v any
	if d.Decode(&v) != nil {
		return ""
	}
	return write(v, format, style)
}

func write(v any, format, style string) string {
	switch v := v.(type) {
	case string:
		return v
	case bool:
		return yesNo(v)
	case json.Number:
		if format == "number" {
			return shownNumber(v)
		}
		return v.String()
	case []any:
		return writeList(v, format, style)
	case map[string]any:
		var lines []string
		for _, k := range slices.Sorted(maps.Keys(v)) {
			lines = append(lines, k+": "+oneLine(write(v[k], format, "")))
		}
		return strings.Join(lines, "\n")
	}
	return ""
}

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

func writeList(list []any, format, style string) string {
	if style == "table" {
		if t := writeTable(list, format); t != "" {
			return t
		}
	}
	var lines []string
	for i, x := range list {
		mark := "- "
		if style == "numbers" {
			mark = strconv.Itoa(i+1) + ". "
		}
		if m, ok := x.(map[string]any); ok && len(m) == 1 { // the name says nothing that the heading does not say
			for _, only := range m {
				x = only
			}
		}
		s := strings.ReplaceAll(write(x, format, ""), "\n", ", ")
		lines = append(lines, mark+oneLine(s))
	}
	return strings.Join(lines, "\n")
}

// writeTable needs records; anything else stays a list.
func writeTable(list []any, format string) string {
	columns := map[string]bool{}
	for _, x := range list {
		m, ok := x.(map[string]any)
		if !ok {
			return ""
		}
		for k := range m {
			columns[k] = true
		}
	}
	if len(columns) == 0 {
		return ""
	}
	names := slices.Sorted(maps.Keys(columns))
	row := func(cell func(string) string) string {
		s := "|"
		for _, n := range names {
			s += " " + strings.ReplaceAll(oneLine(cell(n)), "|", `\|`) + " |"
		}
		return s
	}
	lines := []string{row(func(n string) string { return n }), row(func(string) string { return "---" })}
	for _, x := range list {
		m := x.(map[string]any)
		lines = append(lines, row(func(n string) string { return write(m[n], format, "") }))
	}
	return strings.Join(lines, "\n")
}

func yesNo(v bool) string {
	if v {
		return lang.T("Có")
	}
	return lang.T("Không")
}

func shownNumber(n json.Number) string {
	f, err := n.Float64()
	if err != nil {
		return n.String()
	}
	return lang.Number(f)
}

func textJoin() flow.Definition {
	return flow.Definition{
		Manifest: flow.Manifest{Type: "text.join", Version: 1, Group: "doc", Icon: "combine", Title: "Nối chữ", About: "Nhiều đoạn thành một",
			Inputs:  []flow.Port{{ID: "t", Title: "Đoạn", Kinds: []flow.Kind{flow.Text}, Repeat: 2, Named: true}},
			Outputs: []flow.Output{{ID: "o", Title: "Chữ", Kind: flow.Text}},
			Settings: []flow.Setting{
				{ID: "separator", Title: "Ngăn cách bằng", Control: flow.CtlSelect, Default: "blank", Options: []flow.Option{{ID: "blank", Title: "Dòng trống"}, {ID: "line", Title: "Xuống dòng"}, {ID: "comma", Title: "Dấu phẩy"}, {ID: "custom", Title: "Tự đặt"}}},
				{ID: "custom", Title: "Ngăn cách tự đặt", Control: flow.CtlText, Max: num(200), ShowIf: map[string]string{"separator": "custom"}},
				{ID: "titles", Title: "Thêm tên mục làm tiêu đề", Advanced: true, Control: flow.CtlToggle, Default: false},
			}},
		Run: func(_ context.Context, c *flow.Call) (map[string]flow.Value, error) {
			by := map[string]string{"blank": "\n\n", "line": "\n", "comma": ", ", "custom": c.Settings.Text("custom")}[c.Settings.Text("separator")]
			var parts []string
			for i, v := range c.In["t"].Items {
				s := v.Text()
				if c.Settings.On("titles") {
					s = "## " + c.From["t"][i] + "\n\n" + s
				}
				parts = append(parts, s)
			}
			return out("o", flow.TextValue(strings.Join(parts, by))), nil
		},
	}
}
