package nodes

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"localai/internal/flow"
	"localai/internal/grounding"
	"localai/internal/lang"
	"localai/internal/llm"
)

const unknown = "Chưa rõ"

func aiExtract(source llm.Source) flow.Definition {
	return flow.Definition{
		Manifest: aiNode(flow.Manifest{Type: "ai.extract", Icon: "list-checks", Title: "Rút thông tin", About: "Lấy đúng các mục cần thiết", Words: []string{"hoá đơn", "hợp đồng", "lấy mục"},
			Inputs:  one("t", "Chữ", flow.Text, flow.Transcript),
			Outputs: []flow.Output{{ID: "d", Title: "Dữ liệu", Kind: flow.JSON}, {ID: "r", Title: "Các dòng", Kind: flow.Table}},
			Settings: append([]flow.Setting{
				modelSetting(),
				{ID: "take", Title: "Lấy", Control: flow.CtlSegmented, Default: "one", Options: options("one", "Một bộ", "many", "Nhiều dòng")},
				{ID: "fields", Title: "Các mục cần lấy", Control: flow.CtlShape, Required: true},
				{ID: "extra", Title: "Dặn thêm", Control: flow.CtlPrompt, Max: num(5000)},
			}, advanced(
				flow.Setting{ID: "grounded", Title: "Chỉ lấy điều có trong bản gốc", Hint: "Số, ngày và tên phải tìm thấy được trong tài liệu", Control: flow.CtlToggle, Default: true},
				flow.Setting{ID: "missing", Title: "Không thấy thì", Hint: "Ô số không thấy thì để trống, để vẫn tính toán được", Control: flow.CtlSelect, Default: "unknown", Options: options("unknown", "Ghi “Chưa rõ”", "error", "Báo lỗi")},
				longText("split", "Chia phần, làm từng phần rồi gộp", "head", "Chỉ lấy phần đầu", "fail", "Dừng và báo lỗi"),
			)...)}),
		Run: func(ctx context.Context, c *flow.Call) (map[string]flow.Value, error) {
			text := strings.TrimSpace(c.In["t"].Text())
			if text == "" {
				return nil, flow.Fail("text_empty")
			}
			extra, more, err := instruction(c, "extra")
			if err != nil {
				return nil, err
			}
			fields, many := c.Settings.Fields("fields"), c.Settings.Text("take") == "many"
			x := &extraction{fields: fields, many: many, extra: extra, more: more}
			if c.Settings.On("grounded") {
				x.source = grounding.New(text + "\n" + textOf(more))
			}
			t, release, err := open(ctx, source, c, lang.T(extractSystem), 8192)
			if err != nil {
				return nil, err
			}
			defer release()
			t.Schema = schemaOf(fields, many)
			x.talk = t
			parts, err := x.parts(text, c.Settings.Text("too_long"))
			if err != nil {
				return nil, err
			}
			var all []map[string]any
			for i, p := range parts {
				list, err := x.part(p, 0)
				if err != nil {
					return nil, err
				}
				all = append(all, list...)
				if c.Progress != nil {
					c.Progress(float64(i+1) / float64(len(parts)))
				}
			}
			if !many {
				all = []map[string]any{merge(fields, all)}
			}
			for _, m := range all {
				if err := complete(fields, m, c.Settings.Text("missing") == "error"); err != nil {
					return nil, err
				}
			}
			return extracted(fields, all, many)
		},
	}
}

const extractSystem = `Bạn rút thông tin từ tài liệu và chỉ trả lời bằng JSON.
- Chỉ lấy điều có ghi trong tài liệu. Không thấy thì ghi null, không đoán.
- Mục kiểu số hoặc số tiền: viết bằng chữ số, không có dấu ngăn cách hàng nghìn, không kèm đơn vị. Ví dụ 1.250.000 đồng thì ghi 1250000.
- Con số nằm trong mục kiểu chữ: chép đúng như trong tài liệu, ví dụ 1.250.000 đồng.
- Mục kiểu ngày: viết theo dạng năm-tháng-ngày, ví dụ 2026-12-31.
- Tên và chữ chép đúng như trong tài liệu.`

var kindWords = map[string]string{"text": "chữ", "number": "số", "money": "số tiền", "date": "ngày", "bool": "đúng hoặc sai", "choice": "một trong các lựa chọn", "group": "danh sách"}

// describe tells the model about the fields; the schema alone only holds the answer in shape.
func describe(fields []flow.Field, indent string) string {
	var b strings.Builder
	for _, f := range fields {
		b.WriteString(indent + "- " + f.Title + " (" + lang.As("kind", kindWords[f.Kind]))
		if f.Kind == "choice" {
			b.WriteString(": " + strings.Join(f.Options, ", "))
		}
		if f.Free {
			b.WriteString(lang.T(", được viết gọn lại bằng lời khác"))
		}
		b.WriteString(")")
		if f.About != "" {
			b.WriteString(": " + oneLine(f.About))
		}
		b.WriteString("\n" + describe(f.Fields, indent+"  "))
	}
	return b.String()
}

// schemaOf writes the fields in their order: a model answers better when what comes first in the document is asked first.
func schemaOf(fields []flow.Field, many bool) json.RawMessage {
	quote := func(v any) string { b, _ := json.Marshal(v); return string(b) } // texts
	var record func(list []flow.Field) string
	record = func(list []flow.Field) string {
		var parts, names []string
		for _, f := range list {
			s := ""
			switch f.Kind {
			case "number", "money":
				s = `{"type":["number","null"]}`
			case "bool":
				s = `{"type":["boolean","null"]}`
			case "choice":
				o := make([]any, 0, len(f.Options)+1)
				for _, x := range f.Options {
					o = append(o, x)
				}
				s = `{"enum":` + quote(append(o, nil)) + `}`
			case "group":
				s = `{"type":"array","items":` + record(f.Fields) + `}`
			default:
				s = `{"type":["string","null"]}`
			}
			parts, names = append(parts, quote(f.Title)+":"+s), append(names, f.Title)
		}
		return `{"type":"object","properties":{` + strings.Join(parts, ",") + `},"required":` + quote(names) + `,"additionalProperties":false}`
	}
	s := record(fields)
	if many {
		s = `{"type":"object","properties":{"rows":{"type":"array","items":` + s + `}},"required":["rows"],"additionalProperties":false}`
	}
	return json.RawMessage(s)
}

type extraction struct {
	*talk
	fields []flow.Field
	many   bool
	extra  string
	more   []material
	source *grounding.Source // nil: anything is taken
}

func textOf(list []material) string {
	var b strings.Builder
	for _, m := range list {
		b.WriteString(m.text + "\n")
	}
	return b.String()
}

func (x *extraction) question(text, note string) string {
	ask := lang.T("Lấy các mục sau từ tài liệu:")
	if x.many {
		ask = lang.T("Tài liệu có nhiều dòng cùng loại. Lấy từng dòng một, theo đúng thứ tự, không bỏ dòng nào. Mỗi dòng có các mục sau:")
	}
	ask += "\n" + describe(x.fields, "")
	if x.extra != "" {
		ask += lang.T("Dặn thêm: %s", x.extra) + "\n"
	}
	return question(append(slices.Clone(x.more), material{name: lang.T("Tài liệu"), text: text}), ask+note)
}

func (x *extraction) parts(text, way string) ([]string, error) {
	if ok, err := x.fits(x.question(text, "")); ok || err != nil {
		return []string{text}, err
	}
	if way == "fail" {
		return nil, flow.Fail("too_long")
	}
	size, err := x.bytesFor(text, x.room()/2) // the other half is for the fields and what was added
	if err != nil {
		return nil, err
	}
	parts := chop(text, size, 0) // without overlap, or a row would be there twice
	if way == "head" {
		parts = parts[:1]
	}
	if len(parts) > mostParts {
		return nil, flow.Fail("too_long")
	}
	return parts, nil
}

// part asks for one part. When the answer is too long for one go, it asks for each half.
func (x *extraction) part(text string, depth int) ([]map[string]any, error) {
	list, wrong, err := x.once(text, "")
	if f := (*flow.Failure)(nil); errors.As(err, &f) && f.Code == "answer_cut" && depth < 4 && len(text) > 1000 {
		var all []map[string]any
		for _, half := range chop(text, len(text)*6/10, 0) {
			l, err := x.part(half, depth+1)
			if err != nil {
				return nil, err
			}
			all = append(all, l...)
		}
		return all, nil
	}
	if err != nil || len(wrong) == 0 || x.many {
		return list, err
	}
	// Once more for what is not in the document. Only the names of the fields are said, never the words of the answer.
	again, _, err := x.once(text, lang.T("Ở lần trả lời trước, giá trị của các mục này không có trong tài liệu: %s. Hãy tìm lại, không thấy thì ghi null. Mục được viết bằng lời khác thì viết lại, chỉ dùng con số có trong tài liệu.", strings.Join(wrong, ", "))+"\n")
	if err != nil {
		return nil, err
	}
	for _, name := range wrong {
		first, _ := list[0][name].(string) // the sentences of a text that could stay
		if second, _ := again[0][name].(string); first == "" || len(second) > len(first) {
			list[0][name] = again[0][name]
		}
	}
	return list, nil
}

// once returns the records and the names of fields whose values were made up.
func (x *extraction) once(text, note string) ([]map[string]any, []string, error) {
	answer, err := x.say(x.question(text, note))
	if err != nil {
		return nil, nil, err
	}
	d := json.NewDecoder(bytes.NewReader([]byte(answer)))
	d.UseNumber()
	var raw map[string]any
	if d.Decode(&raw) != nil || raw == nil {
		return nil, nil, &flow.Failure{Code: "answer_odd"}
	}
	list := []any{raw}
	if x.many {
		var ok bool
		if list, ok = raw["rows"].([]any); !ok {
			return nil, nil, &flow.Failure{Code: "answer_odd"}
		}
	}
	var out []map[string]any
	var wrong []string
	for _, r := range list {
		m, _ := r.(map[string]any)
		got, bad := x.read(x.fields, m)
		if wrong = append(wrong, bad...); !x.many || slices.ContainsFunc(x.fields, func(f flow.Field) bool { return got[f.Title] != nil }) {
			out = append(out, got)
		}
	}
	return out, wrong, nil
}

// read takes over what suits the fields, and leaves out what is not in the document.
func (x *extraction) read(fields []flow.Field, m map[string]any) (out map[string]any, wrong []string) {
	out = map[string]any{}
	for _, f := range fields {
		if f.Kind == "group" {
			rows, _ := m[f.Title].([]any)
			list := []any{}
			for _, r := range rows {
				part, _ := r.(map[string]any)
				got, _ := x.read(f.Fields, part)
				if slices.ContainsFunc(f.Fields, func(g flow.Field) bool { return got[g.Title] != nil }) {
					list = append(list, got)
				}
			}
			out[f.Title] = list
			continue
		}
		v := typed(f, m[f.Title])
		if text, ok := v.(string); ok && x.source != nil && f.Kind == "text" && f.Free { // the words are the model's own: one wrong figure costs its sentence, not the others
			kept, missing := x.source.Keep(text, 0)
			if v = kept; len(missing) > 0 {
				wrong = append(wrong, f.Title)
			}
			if kept == "" {
				v = nil
			}
		} else if v != nil && x.source != nil && !stands(x.source, f, v) {
			v, wrong = nil, append(wrong, f.Title)
		}
		out[f.Title] = v
	}
	return out, wrong
}

// typed gives an answer the kind of its field, or nothing.
func typed(f flow.Field, v any) any {
	s, isText := v.(string)
	s = strings.TrimSpace(s)
	style := commaIsDot
	if lang.IsEnglish() { // as the model was told to write
		style = dotIsDot
	}
	switch f.Kind {
	case "number", "money":
		if n, ok := v.(json.Number); ok {
			if x, err := n.Float64(); err == nil {
				return x
			}
		}
		if x, ok := number(s, style); isText && ok {
			return x
		}
		return nil
	case "bool":
		if b, ok := v.(bool); ok {
			return b
		}
		return nil
	case "date":
		if d, ok := date(s, false); ok {
			return d
		}
		return nil
	case "choice":
		if slices.Contains(f.Options, s) {
			return s
		}
		return nil
	}
	if n, ok := v.(json.Number); ok {
		return n.String()
	}
	if s == "" || folded(s) == folded(unknown) || folded(s) == folded(lang.T(unknown)) {
		return nil
	}
	return s
}

// merge makes one record from those of the parts: the first value that was found, and all rows of the groups.
func merge(fields []flow.Field, list []map[string]any) map[string]any {
	out := map[string]any{}
	for _, f := range fields {
		rows := []any{}
		for _, m := range list {
			if l, ok := m[f.Title].([]any); ok {
				rows = append(rows, l...)
			} else if out[f.Title] == nil {
				out[f.Title] = m[f.Title]
			}
		}
		if f.Kind == "group" {
			out[f.Title] = rows
		}
	}
	return out
}

// complete says what was not found. A number stays empty, because a word in its place would break every sum.
func complete(fields []flow.Field, m map[string]any, strict bool) error {
	for _, f := range fields {
		rows, isGroup := m[f.Title].([]any)
		if f.Required && strict && (m[f.Title] == nil || isGroup && len(rows) == 0) {
			return flow.Fail("extract_missing", "field", f.Title)
		}
		for _, r := range rows {
			if err := complete(f.Fields, r.(map[string]any), strict); err != nil {
				return err
			}
		}
		if m[f.Title] == nil && slices.Contains([]string{"text", "date", "choice"}, f.Kind) {
			m[f.Title] = lang.T(unknown)
		}
	}
	return nil
}

// extracted gives the data, and a table: of the records, or of the rows of the first group.
func extracted(fields []flow.Field, all []map[string]any, many bool) (map[string]flow.Value, error) {
	var data any = all
	columns, rows := fields, all
	if many && all == nil {
		data = []any{}
	}
	if !many {
		data = all[0]
		if i := slices.IndexFunc(fields, func(f flow.Field) bool { return f.Kind == "group" }); i >= 0 {
			columns, rows = fields[i].Fields, nil
			list, _ := all[0][fields[i].Title].([]any)
			for _, r := range list {
				rows = append(rows, r.(map[string]any))
			}
		}
	}
	raw, err := json.Marshal(data)
	if err != nil {
		return nil, fmt.Errorf("writing what was found: %w", err)
	}
	d, _ := flow.NewValue(flow.JSON, raw)
	var g flow.Grid
	for _, f := range columns {
		g.Columns = append(g.Columns, f.Title)
	}
	for _, m := range rows {
		row := make([]any, len(columns))
		for i, f := range columns {
			switch v := m[f.Title].(type) {
			case []any:
				b, err := json.Marshal(v)
				if err != nil {
					return nil, fmt.Errorf("writing a group: %w", err)
				}
				row[i] = strings.ReplaceAll(show(b, "", ""), "\n", "; ")
			default:
				row[i] = v
			}
		}
		g.Rows = append(g.Rows, row)
	}
	res, err := tables("r", g)
	if err != nil {
		return nil, err
	}
	res["d"] = d
	return res, nil
}
