package nodes

import (
	"cmp"
	"context"
	"encoding/json"
	"slices"
	"strings"
	"unicode"

	"golang.org/x/text/collate"
	"golang.org/x/text/language"

	"localai/internal/flow"
	"localai/internal/lang"
)

// shape is a node with one table in and one out.
func shape(m flow.Manifest, run func(ctx context.Context, c *flow.Call, g flow.Grid) (flow.Grid, error)) flow.Definition {
	m.Inputs, m.Outputs = one("b", "Bảng", flow.Table), []flow.Output{{ID: "o", Title: "Bảng", Kind: flow.Table}}
	return flow.Definition{Manifest: tableNode(m), Run: func(ctx context.Context, c *flow.Call) (map[string]flow.Value, error) {
		g, err := table(c, "b")
		if err != nil {
			return nil, err
		}
		if g, err = run(ctx, c, g); err != nil {
			return nil, err
		}
		return tables("o", g)
	}}
}

func tableClean() flow.Definition {
	d := shape(flow.Manifest{Type: "table.clean", Icon: "eraser", Title: "Làm sạch", About: "Bỏ dòng trống, trùng, sửa ngày và số",
		Settings: append([]flow.Setting{
			toggle("blank", "Bỏ dòng trống", true),
			toggle("trim", "Bỏ khoảng trắng thừa", true),
			{ID: "unique", Title: "Bỏ dòng trùng theo cột", Control: flow.CtlColumns},
		}, advanced(
			flow.Setting{ID: "case", Title: "Viết hoa tên", Control: flow.CtlSegmented, Default: "keep", Options: options("keep", "Giữ nguyên", "title", "Hoa Đầu Từ", "upper", "HOA HẾT")},
			flow.Setting{ID: "case_columns", Title: "Viết hoa ở các cột", Control: flow.CtlColumns},
			toggle("dates", "Sửa ngày về một kiểu", true),
		)...)}, func(_ context.Context, c *flow.Call, g flow.Grid) (flow.Grid, error) {
		unique, err := places(g, c.Settings.Rows("unique")...)
		if err != nil {
			return g, err
		}
		capitals, err := places(g, c.Settings.Rows("case_columns")...)
		if err != nil {
			return g, err
		}
		for _, r := range g.Rows {
			for i, v := range r {
				s, ok := v.(string)
				if !ok {
					continue
				}
				if c.Settings.On("trim") {
					s = oneLine(s)
				}
				if slices.Contains(capitals, i) {
					switch c.Settings.Text("case") {
					case "title":
						s = titleCase(s)
					case "upper":
						s = strings.ToUpper(s)
					}
				}
				if r[i] = s; s == "" {
					r[i] = nil
				}
			}
		}
		if c.Settings.On("dates") {
			kinds(g, guess, false, true)
		}
		seen := map[string]bool{}
		g.Rows = slices.DeleteFunc(g.Rows, func(r []any) bool {
			if c.Settings.On("blank") && !slices.ContainsFunc(r, func(v any) bool { return !blank(v) }) {
				return true
			}
			if len(unique) == 0 {
				return false
			}
			k := key(r, unique)
			again := seen[k]
			seen[k] = true
			return again
		})
		return g, nil
	})
	d.Verify = func(s flow.Settings, _ func(string) bool) []*flow.Failure {
		if s.Text("case") != "keep" && !s.Has("case_columns") {
			return []*flow.Failure{flow.Fail("setting_missing", "setting", "case_columns")}
		}
		return nil
	}
	return d
}

func titleCase(s string) string {
	words := strings.Split(strings.ToLower(s), " ")
	for i, w := range words {
		if r := []rune(w); len(r) > 0 {
			words[i] = string(unicode.ToUpper(r[0])) + string(r[1:])
		}
	}
	return strings.Join(words, " ")
}

// key names the values of some cells, without regard to how they are written.
func key(r []any, columns []int) string {
	var parts []string
	for _, i := range columns {
		parts = append(parts, folded(r[i]))
	}
	b, _ := json.Marshal(parts) // strings
	return string(b)
}

// record is a row as data for conditions, templates and prompts.
func record(g flow.Grid, r []any) (flow.Value, error) {
	m := make(map[string]any, len(r))
	for i, c := range g.Columns {
		m[c] = r[i]
	}
	raw, err := json.Marshal(m)
	if err != nil {
		return flow.Value{}, err
	}
	v, _ := flow.NewValue(flow.JSON, raw)
	return v, nil
}

func tableFilter() flow.Definition {
	return flow.Definition{
		Manifest: tableNode(flow.Manifest{Type: "table.filter", Icon: "filter", Title: "Lọc dòng", About: "Giữ dòng đúng điều kiện",
			Inputs:   one("b", "Bảng", flow.Table),
			Outputs:  []flow.Output{{ID: "o", Title: "Dòng giữ lại", Kind: flow.Table}, {ID: "r", Title: "Dòng còn lại", Kind: flow.Table}},
			Settings: []flow.Setting{{ID: "when", Title: "Giữ dòng khi", Control: flow.CtlConditions, Required: true}}}),
		Run: func(ctx context.Context, c *flow.Call) (map[string]flow.Value, error) {
			g, err := table(c, "b")
			if err != nil {
				return nil, err
			}
			when := c.Settings.Conditions("when")
			for i := range when {
				at, err := places(g, when[i].Field)
				if err != nil {
					return nil, err
				}
				when[i].Field = g.Columns[at[0]]
			}
			kept, rest := flow.Grid{Columns: g.Columns}, flow.Grid{Columns: g.Columns}
			for _, r := range g.Rows {
				if ctx.Err() != nil {
					return nil, ctx.Err()
				}
				v, err := record(g, r)
				if err != nil {
					return nil, err
				}
				if yes, _ := flow.Holds(when, v); yes { // a cell with nothing to compare does not meet the condition
					kept.Rows = append(kept.Rows, r)
				} else {
					rest.Rows = append(rest.Rows, r)
				}
			}
			return tables("o", kept, "r", rest)
		},
		Verify: func(s flow.Settings, _ func(string) bool) []*flow.Failure {
			if slices.ContainsFunc(s.Conditions("when"), func(c flow.Condition) bool { return c.Field == "" }) {
				return []*flow.Failure{bad("when")}
			}
			return nil
		},
	}
}

// compare puts empty cells last, numbers before texts, and texts in Vietnamese order.
func compare(order *collate.Collator, a, b any, desc bool) int {
	if blank(a) || blank(b) {
		switch {
		case blank(a) && blank(b):
			return 0
		case blank(a):
			return 1
		}
		return -1
	}
	x, okX := a.(float64)
	y, okY := b.(float64)
	n := 0
	switch {
	case okX && okY:
		n = cmp.Compare(x, y)
	case okX:
		n = -1
	case okY:
		n = 1
	default:
		n = order.CompareString(cellText(a), cellText(b))
	}
	if desc {
		return -n
	}
	return n
}

func vietnameseOrder() *collate.Collator { return collate.New(language.Vietnamese, collate.Numeric) }

func tableSort() flow.Definition {
	return shape(flow.Manifest{Type: "table.sort", Icon: "arrow-down-wide-narrow", Title: "Sắp xếp", About: "Theo một hoặc nhiều cột",
		Settings: append([]flow.Setting{
			{ID: "by", Title: "Xếp theo", Control: flow.CtlSorts, Required: true},
		}, advanced(flow.Setting{ID: "top", Title: "Chỉ lấy", Hint: "Để trống thì lấy hết", Control: flow.CtlNumber, Min: num(1), Whole: true, Unit: "dòng đầu"})...)},
		func(_ context.Context, c *flow.Call, g flow.Grid) (flow.Grid, error) {
			by := c.Settings.Sorts("by")
			at := make([]int, len(by))
			for i, s := range by {
				p, err := places(g, s.Column)
				if err != nil {
					return g, err
				}
				at[i] = p[0]
			}
			order := vietnameseOrder()
			slices.SortStableFunc(g.Rows, func(a, b []any) int {
				for i, s := range by {
					if n := compare(order, a[at[i]], b[at[i]], s.Desc); n != 0 {
						return n
					}
				}
				return 0
			})
			if c.Settings.Has("top") {
				g.Rows = g.Rows[:int(min(float64(len(g.Rows)), c.Settings.Number("top")))]
			}
			return g, nil
		})
}

func tableColumns() flow.Definition {
	return shape(flow.Manifest{Type: "table.columns", Icon: "columns-3", Title: "Chọn, đổi tên cột", About: "Giữ cột cần dùng",
		Settings: []flow.Setting{
			{ID: "keep", Title: "Cột giữ lại", Hint: "Để trống thì giữ hết", Control: flow.CtlColumns},
			{ID: "rename", Title: "Đổi tên", Control: flow.CtlPairs},
		}}, func(_ context.Context, c *flow.Call, g flow.Grid) (flow.Grid, error) {
		names := c.Settings.Rows("keep")
		if len(names) == 0 {
			names = g.Columns
		}
		at, err := places(g, names...)
		if err != nil {
			return g, err
		}
		new := map[int]string{}
		for _, p := range c.Settings.Pairs("rename") {
			i, err := places(g, p.From)
			if err != nil {
				return g, err
			}
			new[i[0]] = oneLine(p.To)
		}
		o := flow.Grid{}
		for _, i := range at {
			name := cmp.Or(new[i], g.Columns[i])
			if slices.Contains(o.Columns, name) {
				return g, flow.Fail("column_twice", "column", name)
			}
			o.Columns = append(o.Columns, name)
		}
		for _, r := range g.Rows {
			row := make([]any, len(at))
			for n, i := range at {
				row[n] = r[i]
			}
			o.Rows = append(o.Rows, row)
		}
		return o, nil
	})
}

// stack puts tables under each other. The names go into a column of their own unless there are none.
func stack(list []flow.Grid, names []string, byName bool) (flow.Grid, error) {
	var o flow.Grid
	for n, g := range list {
		at := make([]int, len(g.Columns))
		for i, c := range g.Columns {
			at[i] = i
			if byName {
				at[i] = slices.IndexFunc(o.Columns, func(x string) bool { return folded(x) == folded(c) })
				if slices.Contains(at[:i], at[i]) { // two columns that only differ in capitals
					at[i] = -1
				}
			}
			if at[i] < 0 || at[i] >= len(o.Columns) {
				o.Columns = append(o.Columns, fresh(c, o.Columns))
				at[i] = len(o.Columns) - 1
			}
		}
		if len(o.Rows)+len(g.Rows) > mostRows {
			return o, tooLong()
		}
		for _, r := range g.Rows {
			row := make([]any, len(o.Columns), len(o.Columns)+1)
			for i, v := range r {
				row[at[i]] = v
			}
			if names != nil {
				row = append(row, names[n]) // moved to its place below, where the number of columns is known
			}
			o.Rows = append(o.Rows, row)
		}
	}
	wide := len(o.Columns)
	if names != nil {
		o.Columns = append(o.Columns, fresh(lang.T("Bảng gốc"), o.Columns))
	}
	for i, r := range o.Rows {
		row := make([]any, len(o.Columns))
		if names != nil {
			row[wide], r = r[len(r)-1], r[:len(r)-1]
		}
		copy(row, r)
		o.Rows[i] = row
	}
	return o, nil
}

func tableAppend() flow.Definition {
	return flow.Definition{
		Manifest: tableNode(flow.Manifest{Type: "table.append", Icon: "rows-3", Title: "Nối bảng", About: "Bảng cùng cột thành một",
			Inputs:   []flow.Port{{ID: "b", Title: "Bảng", Kinds: []flow.Kind{flow.Table}, Repeat: 2, Named: true}},
			Outputs:  []flow.Output{{ID: "o", Title: "Bảng", Kind: flow.Table}},
			Settings: append([]flow.Setting{toggle("by_name", "Khớp cột theo tên", true)}, advanced(toggle("source", "Thêm cột ghi tên bảng gốc", false))...)}),
		Run: func(_ context.Context, c *flow.Call) (map[string]flow.Value, error) {
			var list []flow.Grid
			for _, v := range c.In["b"].Items {
				g, ok := v.Grid()
				if !ok {
					return nil, flow.Fail("unexpected")
				}
				list = append(list, g)
			}
			if len(list) == 0 {
				return nil, flow.Fail("table_empty")
			}
			var names []string
			if c.Settings.On("source") {
				names = c.From["b"]
			}
			g, err := stack(list, names, c.Settings.On("by_name"))
			if err != nil {
				return nil, err
			}
			return tables("o", g)
		},
	}
}
