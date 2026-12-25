package nodes

import (
	"context"
	"encoding/json"
	"slices"

	"localai/internal/flow"
)

const defaultLetters = 5000

func named(def string, more ...flow.Setting) []flow.Setting {
	return append([]flow.Setting{
		{ID: "name", Title: "Tên hiện khi chạy", Control: flow.CtlText, Default: def, Max: num(200)},
		{ID: "required", Title: "Bắt buộc phải có", Control: flow.CtlToggle, Default: true},
		{ID: "hint", Title: "Gợi ý cho người dùng", Control: flow.CtlText, Max: num(500)},
	}, more...)
}

func input(m flow.Manifest) flow.Manifest {
	m.Version, m.Group, m.Can = 1, "io", flow.Can{Form: true}
	return m
}

// given returns what was filled in, or else the default. Nothing at all is a mistake when the node is required.
func given(c *flow.Call, k flow.Kind) (flow.Value, bool, error) {
	raw := c.Form
	if none(raw) {
		raw = c.Settings["default"]
	}
	if none(raw) {
		if c.Settings.On("required") {
			return flow.Value{}, false, flow.Fail("form_missing", "port", c.Settings.Text("name"))
		}
		return flow.Value{}, false, nil
	}
	v, ok := flow.NewValue(k, raw)
	if !ok {
		return v, false, wrong(c)
	}
	return v, true, nil
}

func none(raw json.RawMessage) bool {
	return len(raw) == 0 || string(raw) == "null" || string(raw) == `""`
}

func wrong(c *flow.Call) error { return flow.Fail("form_invalid", "port", c.Settings.Text("name")) }

func inText() flow.Definition {
	return flow.Definition{
		Manifest: input(flow.Manifest{Type: "in.text", Icon: "text-cursor-input", Title: "Ô chữ", About: "Chữ gõ vào khi chạy",
			Outputs: []flow.Output{{ID: "t", Title: "Chữ", Kind: flow.Text}},
			Settings: named("Nội dung",
				flow.Setting{ID: "default", Title: "Giá trị mặc định", Control: flow.CtlTextarea},
				flow.Setting{ID: "lines", Title: "Cho gõ nhiều dòng", Advanced: true, Control: flow.CtlToggle, Default: true},
				flow.Setting{ID: "max", Title: "Dài nhất", Advanced: true, Control: flow.CtlNumber, Default: defaultLetters, Min: num(1), Max: num(1_000_000), Whole: true, Unit: "chữ"}),
		}),
		Run: func(_ context.Context, c *flow.Call) (map[string]flow.Value, error) {
			v, ok, err := given(c, flow.Text)
			if err != nil {
				return nil, err
			}
			if !ok {
				return out("t", flow.TextValue("")), nil
			}
			if len([]rune(v.Text())) > int(c.Settings.Number("max")) {
				return nil, wrong(c)
			}
			return out("t", v), nil
		},
	}
}

func inNumber() flow.Definition {
	return flow.Definition{
		Manifest: input(flow.Manifest{Type: "in.number", Icon: "hash", Title: "Ô số", About: "Một con số",
			Outputs: []flow.Output{{ID: "n", Title: "Số", Kind: flow.Number}},
			Settings: named("Số lượng",
				flow.Setting{ID: "default", Title: "Giá trị mặc định", Control: flow.CtlNumber},
				flow.Setting{ID: "min", Title: "Nhỏ nhất", Advanced: true, Control: flow.CtlNumber},
				flow.Setting{ID: "max", Title: "Lớn nhất", Advanced: true, Control: flow.CtlNumber},
				flow.Setting{ID: "unit", Title: "Đơn vị", Advanced: true, Control: flow.CtlText, Max: num(50)}),
		}),
		Run: func(_ context.Context, c *flow.Call) (map[string]flow.Value, error) {
			v, ok, err := given(c, flow.Number)
			if err != nil || !ok {
				return nil, err
			}
			var n float64
			if v.Into(&n) != nil || !within(c.Settings, n) {
				return nil, wrong(c)
			}
			return out("n", v), nil
		},
		Verify: func(s flow.Settings, _ func(string) bool) []*flow.Failure {
			if s.Has("min") && s.Has("max") && s.Number("min") > s.Number("max") {
				return []*flow.Failure{bad("max")}
			}
			if s.Has("default") && !within(s, s.Number("default")) {
				return []*flow.Failure{bad("default")}
			}
			return nil
		},
	}
}

func within(s flow.Settings, n float64) bool {
	return (!s.Has("min") || n >= s.Number("min")) && (!s.Has("max") || n <= s.Number("max"))
}

func inBool() flow.Definition {
	return flow.Definition{
		Manifest: input(flow.Manifest{Type: "in.bool", Icon: "toggle-right", Title: "Bật tắt", About: "Một lựa chọn có hoặc không",
			Outputs: []flow.Output{{ID: "b", Title: "Bật tắt", Kind: flow.Bool}},
			Settings: []flow.Setting{
				{ID: "name", Title: "Tên hiện khi chạy", Control: flow.CtlText, Default: "Bật tắt", Max: num(200)},
				{ID: "default", Title: "Mặc định là bật", Control: flow.CtlToggle, Default: true},
			},
		}),
		Run: func(_ context.Context, c *flow.Call) (map[string]flow.Value, error) {
			v, ok, err := given(c, flow.Bool)
			if err == nil && !ok {
				v = flow.BoolValue(false)
			}
			return out("b", v), err
		},
	}
}

func inChoice() flow.Definition {
	return flow.Definition{
		Manifest: input(flow.Manifest{Type: "in.choice", Icon: "list", Title: "Chọn một", About: "Chọn trong danh sách có sẵn",
			Outputs: []flow.Output{{ID: "t", Title: "Chữ", Kind: flow.Text, ListIf: "multiple"}},
			Settings: []flow.Setting{
				{ID: "name", Title: "Tên hiện khi chạy", Control: flow.CtlText, Default: "Chọn một", Max: num(200)},
				{ID: "options", Title: "Các lựa chọn", Control: flow.CtlRows, Required: true},
				{ID: "multiple", Title: "Cho chọn nhiều", Advanced: true, Control: flow.CtlToggle, Default: false},
			},
		}),
		Run: func(_ context.Context, c *flow.Call) (map[string]flow.Value, error) {
			options := c.Settings.Rows("options")
			if c.Settings.On("multiple") {
				var picked []string
				if !none(c.Form) && json.Unmarshal(c.Form, &picked) != nil {
					return nil, wrong(c)
				}
				list := flow.ListValue()
				for _, o := range options { // in the order of the list, each one once
					if slices.Contains(picked, o) {
						list.Items = append(list.Items, flow.TextValue(o))
					}
				}
				if len(list.Items) != len(picked) {
					return nil, wrong(c)
				}
				return out("t", list), nil
			}
			if none(c.Form) { // the first one is chosen until the person takes another
				return out("t", flow.TextValue(options[0])), nil
			}
			v, ok := flow.NewValue(flow.Text, c.Form)
			if !ok || !slices.Contains(options, v.Text()) {
				return nil, wrong(c)
			}
			return out("t", v), nil
		},
		Verify: func(s flow.Settings, _ func(string) bool) []*flow.Failure {
			seen := map[string]bool{}
			for _, o := range s.Rows("options") {
				if o == "" || seen[o] {
					return []*flow.Failure{bad("options")}
				}
				seen[o] = true
			}
			return nil
		},
	}
}

func outShow() flow.Definition {
	return flow.Definition{
		Manifest: flow.Manifest{Type: "out.show", Version: 1, Group: "io", Icon: "monitor", Title: "Hiện kết quả", About: "Hiện trong app, không lưu tệp",
			Inputs: []flow.Port{{ID: "v", Title: "Kết quả", Kinds: []flow.Kind{flow.Any}, Whole: true}},
			Settings: []flow.Setting{
				{ID: "name", Title: "Tên hiện", Control: flow.CtlText, Default: "Kết quả", Max: num(200)},
				{ID: "answer", Title: "Là câu trả lời khi trợ lý gọi", Control: flow.CtlToggle, Default: true},
			},
			Can: flow.Can{Result: true}},
		Run: func(_ context.Context, c *flow.Call) (map[string]flow.Value, error) {
			return out(flow.ResultPort, c.In["v"]), nil
		},
	}
}
