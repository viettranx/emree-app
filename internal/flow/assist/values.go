package assist

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"localai/internal/flow"
	"localai/internal/lang"
)

func itoa(n int) string { return strconv.Itoa(n) }

// forms show how a value is written. A control that is not here is only for the person: it may choose a model, a file or a folder.
var forms = map[string]string{
	flow.CtlText:       "chữ",
	flow.CtlTextarea:   "chữ",
	flow.CtlPrompt:     "chữ, chỗ trống nhận dây viết {{v_ten}}",
	flow.CtlNumber:     "số",
	flow.CtlSlider:     "số",
	flow.CtlToggle:     "true hoặc false",
	flow.CtlSelect:     "một trong",
	flow.CtlSegmented:  "một trong",
	flow.CtlMulti:      "danh sách lấy từ",
	flow.CtlRows:       `danh sách chữ ["a","b"]`,
	flow.CtlColumns:    `danh sách tên cột ["a","b"]`,
	flow.CtlScalar:     "chữ, số hoặc true/false",
	flow.CtlFields:     `[{"title":"Ngày","kind":"date"}], kind: text, number, bool, date, choice (kèm options)`,
	flow.CtlShape:      `[{"title":"Số tiền","kind":"money"}], kind: text, number, money, bool, date, choice (kèm options), group (kèm fields)`,
	flow.CtlConditions: `[{"field":"Tên mục","op":"gt","value":100}], op: eq, ne, gt, lt, contains, empty`,
	flow.CtlPairs:      `[{"from":"a","to":"b"}]`,
	flow.CtlSorts:      `[{"column":"Tên cột","desc":true}]`,
	flow.CtlSums:       `[{"op":"sum","column":"Tên cột","name":"Tên mới"}], op: sum, count, avg, max, min`,
	flow.CtlCalc:       `{"left":{"column":"Tên cột"},"op":"mul","right":{"number":2}}, op: add, sub, mul, div, percent, join`,
}

// mayset says whether the assistant may write a setting.
func mayset(s *flow.Setting) bool { return forms[s.Control] != "" }

const onlyPerson = "Mục này chỉ người dùng tự chọn được trên màn hình. Đừng thử lại, cuối cùng hãy nhắc họ chọn."

// form is what the model is told about the values of a setting.
func form(s *flow.Setting) string {
	f := forms[s.Control]
	if f == "" {
		return lang.T("người dùng tự chọn")
	}
	f = lang.As("kind", f)
	var list []string
	for _, o := range s.Options {
		list = append(list, o.ID+" ("+o.Title+")")
	}
	if len(list) > 0 {
		f += " " + strings.Join(list, ", ")
	}
	if number := s.Control == flow.CtlNumber || s.Control == flow.CtlSlider; number && s.Min != nil && s.Max != nil {
		f += " " + lang.T("từ %v đến %v", *s.Min, *s.Max)
	} else if number && s.Min != nil {
		f += " " + lang.T("từ %v", *s.Min)
	}
	if s.Unit != "" {
		f += " " + s.Unit
	}
	return f
}

// read turns what the model wrote into a value of the setting. It takes what is clearly meant and refuses the rest.
func (d *draft) read(w *flow.Workflow, m *flow.Manifest, s *flow.Setting, v any, old json.RawMessage) (json.RawMessage, error) {
	if !mayset(s) {
		return nil, no("Mục %s: %s", s.ID, lang.T(onlyPerson))
	}
	if v == nil {
		return nil, nil
	}
	if strings.Contains(fmt.Sprint(v), cutMark) {
		return nil, no("Mục %s: giá trị cũ bạn thấy đã bị cắt bớt. Gọi find_nodes với id của ô để xem đủ, rồi viết lại trọn vẹn.", s.ID)
	}
	text, isText := v.(string)
	text = strings.TrimSpace(text)
	switch s.Control {
	case flow.CtlText, flow.CtlTextarea:
		switch v.(type) {
		case float64, bool:
			raw, _ := json.Marshal(v)
			v = string(raw)
		}
	case flow.CtlNumber, flow.CtlSlider:
		if isText {
			v = number(strings.TrimSuffix(text, s.Unit))
		}
	case flow.CtlToggle:
		v = yes(v)
	case flow.CtlSelect, flow.CtlSegmented:
		v = option(s, v)
	case flow.CtlMulti:
		list := listOf(v, true)
		for i := range list {
			list[i] = option(s, list[i])
		}
		v = list
	case flow.CtlColumns:
		v = listOf(v, true)
	case flow.CtlRows:
		if isText && strings.Contains(text, ",") && !strings.ContainsAny(text, "\n[") { // one sentence or several things: only the model knows
			v = nil
		} else {
			v = listOf(v, false)
		}
	case flow.CtlPrompt:
		if isText {
			list, err := d.segments(w, m, s.ID, v.(string), old)
			if err != nil {
				return nil, err
			}
			v = list
		} else {
			v = typed[[]flow.Segment](v)
		}
	case flow.CtlShape, flow.CtlFields:
		var before []flow.Field
		_ = json.Unmarshal(old, &before) // nothing stays nothing
		v = fields(v, before, s.Control == flow.CtlFields)
	case flow.CtlConditions:
		v = typed[[]flow.Condition](operators(v))
	case flow.CtlSums:
		v = typed[[]flow.Sum](operators(v))
	case flow.CtlCalc:
		v = calc(v)
	case flow.CtlPairs:
		v = pairs(v)
	case flow.CtlSorts:
		list := listOf(v, true)
		for i, x := range list {
			if name, ok := x.(string); ok {
				list[i] = map[string]any{"column": name}
			}
		}
		v = typed[[]flow.Sort](list)
	}
	raw, err := encoded(v)
	if err != nil || v == nil || string(raw) == "null" || !s.Suits(raw) {
		return nil, no("Giá trị của mục %s chưa đúng. Cần: %s.", s.ID, form(s))
	}
	return raw, nil
}

// encoded writes JSON without codes for "<" and "&", because the model reads it again.
func encoded(v any) (json.RawMessage, error) {
	var b bytes.Buffer
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	err := e.Encode(v)
	return bytes.TrimSpace(b.Bytes()), err
}

// typed reads a value into its shape, which also drops what does not belong there. It returns nil when it does not fit.
func typed[T any](v any) any {
	raw, err := json.Marshal(v)
	if err != nil {
		return nil
	}
	if text, ok := v.(string); ok { // JSON inside a text
		raw = []byte(text)
	}
	var t T
	if json.Unmarshal(raw, &t) != nil {
		return nil
	}
	return t
}

func number(s string) any {
	s = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(s), "%"))
	if strings.Count(s, ",") == 1 && !strings.Contains(s, ".") {
		s = strings.Replace(s, ",", ".", 1)
	}
	n, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return nil
	}
	return n
}

func yes(v any) any {
	switch plain(fmt.Sprint(v)) {
	case "true", "yes", "co", "bat", "1", "on", "dung":
		return true
	case "false", "no", "khong", "tat", "0", "off", "sai":
		return false
	}
	return nil
}

// option finds a choice by its id or its title.
func option(s *flow.Setting, v any) any {
	text := fmt.Sprint(v)
	for _, by := range []func(flow.Option) string{func(o flow.Option) string { return o.ID }, func(o flow.Option) string { return o.Title }} {
		for _, o := range s.Options {
			if by(o) == text || plain(by(o)) == plain(text) {
				return o.ID
			}
		}
	}
	return nil
}

// listOf reads a list, also one written as a text: on several lines or, when commas may divide it, on one.
func listOf(v any, commas bool) []any {
	text, ok := v.(string)
	if !ok {
		if list, ok := v.([]any); ok {
			return slices.Clone(list)
		}
		return []any{v}
	}
	var out []any
	if json.Unmarshal([]byte(text), &out) == nil {
		return out
	}
	sign := "\n"
	if commas && !strings.Contains(text, "\n") {
		sign = ","
	}
	for _, x := range strings.Split(text, sign) {
		if x = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(x), "- ")); x != "" {
			out = append(out, x)
		}
	}
	return out
}
