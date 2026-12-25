package nodes

import (
	"context"
	"encoding/json"
	"strconv"
	"time"

	"localai/internal/flow"
	"localai/internal/lang"
)

func control(m flow.Manifest) flow.Manifest {
	m.Version, m.Group = 1, "flow"
	return m
}

var anything = []flow.Kind{flow.Any}

func flowIf() flow.Definition {
	return flow.Definition{
		Manifest: control(flow.Manifest{Type: "flow.if", Icon: "split", Title: "Nếu… thì", About: "Chia hai nhánh theo điều kiện", Words: []string{"điều kiện"},
			Inputs:  []flow.Port{{ID: "v", Title: "Vào", Kinds: anything}},
			Outputs: []flow.Output{{ID: "y", Title: "Đúng", SameAs: "v"}, {ID: "n", Title: "Sai", SameAs: "v"}},
			Settings: []flow.Setting{
				{ID: "when", Title: "Đi nhánh “Đúng” khi", Control: flow.CtlConditions, Required: true},
				{ID: "missing", Title: "Khi thiếu dữ liệu", Advanced: true, Control: flow.CtlSelect, Default: "no", Options: []flow.Option{{ID: "no", Title: "Đi nhánh “Sai”"}, {ID: "error", Title: "Báo lỗi"}}},
			}}),
		Run: func(_ context.Context, c *flow.Call) (map[string]flow.Value, error) {
			yes, missing := flow.Holds(c.Settings.Conditions("when"), c.In["v"])
			if missing != nil && c.Settings.Text("missing") == "error" {
				return nil, missing
			}
			if yes {
				return out("y", c.In["v"]), nil
			}
			return out("n", c.In["v"]), nil
		},
	}
}

func flowCheck() flow.Definition {
	return flow.Definition{
		Manifest: control(flow.Manifest{Type: "flow.check", Icon: "hand", Title: "Chờ tôi xem", About: "Dừng lại để bạn duyệt hoặc điền thêm",
			Inputs:  []flow.Port{{ID: "v", Title: "Vào", Kinds: anything, Whole: true}}, // one question for a whole list
			Outputs: []flow.Output{{ID: "o", Title: "Đã duyệt", SameAs: "v"}, {ID: "a", Title: "Phần điền thêm", Kind: flow.JSON}},
			Settings: []flow.Setting{
				{ID: "question", Title: "Hỏi tôi", Control: flow.CtlText, Default: "Bạn xem giúp phần này đúng chưa?", Required: true, Max: num(500)},
				{ID: "editable", Title: "Cho sửa trực tiếp", Control: flow.CtlToggle, Default: true},
				{ID: "fields", Title: "Điền thêm", Control: flow.CtlFields, Max: num(50)},
				{ID: "checklist", Title: "Danh sách soát", Control: flow.CtlRows, Max: num(50)},
				{ID: "only_if", Title: "Chỉ dừng khi", Advanced: true, Control: flow.CtlConditions},
				{ID: "late", Title: "Khi chờ quá lâu", Advanced: true, Control: flow.CtlSelect, Default: flow.LateWait, Options: []flow.Option{{ID: flow.LateWait, Title: "Chờ tiếp"}, {ID: flow.LateUse, Title: "Dùng kết quả hiện có"}, {ID: flow.LateStop, Title: "Dừng quy trình"}}},
				{ID: "hours", Title: "Thời gian chờ tối đa", Advanced: true, Control: flow.CtlNumber, Default: 24, Min: num(0.1), Max: num(24 * 30), Unit: "giờ"},
			},
			Can: flow.Can{Asks: true}}),
		Run: func(_ context.Context, c *flow.Call) (map[string]flow.Value, error) {
			v, s := c.In["v"], c.Settings
			if s.Has("only_if") && c.Answer == nil {
				// When it cannot be told, asking is the safe way.
				if ask, missing := flow.Holds(s.Conditions("only_if"), v); !ask && missing == nil {
					return checked(v, nil), nil
				}
			}
			switch r := c.Answer; {
			case r == nil:
				return nil, &flow.Ask{Question: s.Text("question"), Value: v, Editable: s.On("editable"), Fields: s.Fields("fields"), Check: s.Rows("checklist"),
					Late: s.Text("late"), Wait: time.Duration(s.Number("hours") * float64(time.Hour))}
			case !r.OK:
				f := flow.Fail("rejected")
				if r.Late {
					f = flow.Fail("late")
				}
				f.Halt = true
				return nil, f
			case len(r.Keep) > 0:
				some := flow.ListValue()
				for _, i := range r.Keep { // the answer was checked against the question
					some.Items = append(some.Items, v.Items[i])
				}
				return checked(some, r.Fields), nil
			case r.Value != nil:
				return checked(*r.Value, r.Fields), nil
			default:
				return checked(v, r.Fields), nil
			}
		},
	}
}

func checked(v flow.Value, fields map[string]json.RawMessage) map[string]flow.Value {
	if fields == nil {
		fields = map[string]json.RawMessage{}
	}
	raw, _ := json.Marshal(fields) // parts of an answer that was decoded before
	a, _ := flow.NewValue(flow.JSON, raw)
	return map[string]flow.Value{"o": v, "a": a}
}

func flowList() flow.Definition {
	return flow.Definition{
		Manifest: control(flow.Manifest{Type: "flow.list", Icon: "list-plus", Title: "Gom danh sách", About: "Nhiều mục thành một danh sách",
			Inputs:   []flow.Port{{ID: "a", Title: "Mục", Kinds: anything, Repeat: 2}},
			Outputs:  []flow.Output{{ID: "o", Title: "Danh sách", SameAs: "a", List: true}},
			Settings: []flow.Setting{{ID: "skip_empty", Title: "Bỏ mục trống", Control: flow.CtlToggle, Default: true}}}),
		Run: func(_ context.Context, c *flow.Call) (map[string]flow.Value, error) {
			list := flow.ListValue()
			list.Items = []flow.Value{}
			for _, v := range c.In["a"].Items {
				if nothing, _ := flow.Holds([]flow.Condition{{Op: "empty"}}, v); !nothing || !c.Settings.On("skip_empty") {
					list.Items = append(list.Items, v)
				}
			}
			return out("o", list), nil
		},
	}
}

func flowItem() flow.Definition {
	return flow.Definition{
		Manifest: control(flow.Manifest{Type: "flow.item", Icon: "mouse-pointer-click", Title: "Lấy một mục", About: "Mục đầu, mục cuối, mục thứ mấy",
			Inputs:  []flow.Port{{ID: "a", Title: "Danh sách", Kinds: anything, List: true}},
			Outputs: []flow.Output{{ID: "o", Title: "Mục", SameAs: "a"}},
			Settings: []flow.Setting{
				{ID: "which", Title: "Lấy mục", Control: flow.CtlSegmented, Default: "first", Options: []flow.Option{{ID: "first", Title: "Đầu"}, {ID: "last", Title: "Cuối"}, {ID: "nth", Title: "Thứ"}}},
				{ID: "n", Title: "Thứ mấy", Control: flow.CtlNumber, Default: 1, Min: num(1), Whole: true, Portable: true, ShowIf: map[string]string{"which": "nth"}},
			}}),
		Run: func(_ context.Context, c *flow.Call) (map[string]flow.Value, error) {
			list := c.In["a"].Items
			n := 1
			switch c.Settings.Text("which") {
			case "last":
				n = max(1, len(list))
			case "nth":
				n = int(min(c.Settings.Number("n"), 1e9))
			}
			if n > len(list) {
				return nil, flow.Fail("item_missing", "count", strconv.Itoa(len(list)), "n", strconv.Itoa(n))
			}
			return out("o", list[n-1]), nil
		},
	}
}

func flowValue() flow.Definition {
	value := func(s flow.Settings) (flow.Value, bool) {
		return flow.NewValue(flow.Kind(s.Text("kind")), s["value"])
	}
	return flow.Definition{
		Manifest: control(flow.Manifest{Type: "flow.value", Icon: "pin", Title: "Giá trị cố định", About: "Dùng lại ở nhiều ô",
			Outputs: []flow.Output{{ID: "o", Title: "Giá trị", KindFrom: "kind"}},
			Settings: []flow.Setting{
				{ID: "kind", Title: "Loại", Control: flow.CtlSegmented, Default: string(flow.Text), Options: []flow.Option{{ID: string(flow.Text), Title: "Chữ"}, {ID: string(flow.Number), Title: "Số"}, {ID: string(flow.Bool), Title: "Bật tắt"}}},
				{ID: "value", Title: "Giá trị", Control: flow.CtlScalar, Required: true},
				{ID: "in_form", Title: "Hiện trong trang “Dùng”", Advanced: true, Control: flow.CtlToggle, Default: false},
			},
			Can: flow.Can{Form: true}}),
		Run: func(_ context.Context, c *flow.Call) (map[string]flow.Value, error) {
			v, _ := value(c.Settings) // Verify has seen it
			if c.Settings.On("in_form") && !none(c.Form) {
				var ok bool
				if v, ok = flow.NewValue(flow.Kind(c.Settings.Text("kind")), c.Form); !ok {
					return nil, flow.Fail("form_invalid", "port", lang.T("Giá trị cố định"))
				}
			}
			return out("o", v), nil
		},
		Verify: func(s flow.Settings, _ func(string) bool) []*flow.Failure {
			if _, ok := value(s); s.Has("value") && !ok {
				return []*flow.Failure{bad("value")}
			}
			return nil
		},
	}
}
