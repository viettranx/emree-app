package nodes

import (
	"bytes"
	"context"
	"encoding/json"
	"maps"
	"slices"
	"strconv"
	"strings"

	"localai/internal/flow"
	"localai/internal/lang"
)

func tableRows() flow.Definition {
	return flow.Definition{
		Manifest: tableNode(flow.Manifest{Type: "table.rows", Icon: "list-ordered", Title: "Xử lý từng dòng", About: "Làm ô sau cho mỗi dòng",
			Inputs:  one("b", "Bảng", flow.Table),
			Outputs: []flow.Output{{ID: "r", Title: "Từng dòng", Kind: flow.JSON, List: true}},
			Settings: []flow.Setting{
				{ID: "which", Title: "Duyệt qua", Control: flow.CtlSegmented, Default: "all", Options: options("all", "Mọi dòng", "first", "Vài dòng đầu")},
				{ID: "n", Title: "Làm thử trước", Control: flow.CtlNumber, Default: 5, Min: num(1), Whole: true, Unit: "dòng", ShowIf: map[string]string{"which": "first"}},
			}}),
		Run: func(_ context.Context, c *flow.Call) (map[string]flow.Value, error) {
			g, err := table(c, "b")
			if err != nil {
				return nil, err
			}
			if c.Settings.Text("which") == "first" {
				g.Rows = g.Rows[:int(min(float64(len(g.Rows)), c.Settings.Number("n")))]
			}
			if len(g.Rows) > flow.MaxItems {
				return nil, flow.Fail("list_too_long", "max", strconv.Itoa(flow.MaxItems))
			}
			list := flow.ListValue()
			list.Items = []flow.Value{}
			for _, r := range g.Rows {
				v, err := record(g, r)
				if err != nil {
					return nil, err
				}
				list.Items = append(list.Items, v)
			}
			return out("r", list), nil
		},
	}
}

func tableFromList() flow.Definition {
	return flow.Definition{
		Manifest: tableNode(flow.Manifest{Type: "table.fromlist", Icon: "table", Title: "Gom thành bảng", About: "Nhiều kết quả thành một bảng",
			Inputs: []flow.Port{{ID: "r", Title: "Các mục", Kinds: []flow.Kind{flow.JSON}, List: true, Gaps: true, Some: true},
				{ID: "f", Title: "Tệp gốc", Kinds: []flow.Kind{flow.File}, List: true, Gaps: true, Optional: true},
				{ID: "b", Title: "Ghi cạnh bảng", Kinds: []flow.Kind{flow.Table}, Optional: true}},
			Outputs: []flow.Output{{ID: "b", Title: "Bảng", Kind: flow.Table}},
			Settings: append([]flow.Setting{{ID: "columns", Title: "Các cột", Hint: "Để trống thì lấy hết", Control: flow.CtlColumns}},
				advanced(flow.Setting{ID: "file_column", Title: "Tên cột ghi tệp gốc", Hint: "Chỉ dùng khi có nối “Tệp gốc”", Control: flow.CtlText, Default: "Tệp", Max: num(200)})...)}),
		Run: func(_ context.Context, c *flow.Call) (map[string]flow.Value, error) {
			from, named := c.In["f"]
			if named && len(from.Items) != len(c.In["r"].Items) {
				return nil, flow.Fail("list_length")
			}
			var records []map[string]any
			var origin []any // the file of each record
			var place []int  // the thing it came from
			all := map[string]bool{}
			for i, v := range c.In["r"].Items {
				var file any
				if named {
					if f := from.Items[i].Files(); len(f) == 1 {
						file = f[0].Name
					}
				}
				for _, m := range recordsIn(v) {
					records, origin, place = append(records, m), append(origin, file), append(place, i)
					for k := range m {
						all[k] = true
					}
				}
			}
			g := flow.Grid{Columns: c.Settings.Rows("columns")}
			if len(g.Columns) == 0 {
				g.Columns = slices.Sorted(maps.Keys(all))
			}
			if len(g.Columns) == 0 {
				return nil, flow.Fail("table_empty")
			}
			for i, x := range g.Columns {
				if slices.Contains(g.Columns[:i], x) {
					return nil, flow.Fail("column_twice", "column", x)
				}
			}
			for _, m := range records {
				row := make([]any, len(g.Columns), len(g.Columns)+1)
				for i, k := range g.Columns {
					row[i] = cellOf(m[k])
				}
				g.Rows = append(g.Rows, row)
			}
			if named {
				name := oneLine(c.Settings.Text("file_column"))
				if name == "" {
					name = lang.T("Tệp")
				}
				g.Columns = append([]string{fresh(name, g.Columns)}, g.Columns...)
				for i, r := range g.Rows {
					g.Rows[i] = slices.Insert(r, 0, origin[i])
				}
			}
			if _, ok := c.In["b"]; ok {
				beside, err := table(c, "b")
				if err != nil {
					return nil, err
				}
				if g, err = rightOf(beside, g, place, len(c.In["r"].Items)); err != nil {
					return nil, err
				}
			}
			return tables("b", g)
		},
	}
}

// rightOf writes rows beside the rows of a table that they were made from. A row that gave nothing stays, with empty cells behind it, and so do the rows that were not tried.
func rightOf(a, g flow.Grid, place []int, tried int) (flow.Grid, error) {
	if tried > len(a.Rows) {
		return a, flow.Fail("cells_many", "count", strconv.Itoa(tried), "rows", strconv.Itoa(len(a.Rows)))
	}
	o := flow.Grid{Columns: slices.Clone(a.Columns)}
	for _, c := range g.Columns {
		o.Columns = append(o.Columns, fresh(c, o.Columns))
	}
	next := 0
	for i, r := range a.Rows {
		for first := true; first || next < len(place) && place[next] == i; first = false {
			row := make([]any, len(o.Columns))
			copy(row, r)
			if next < len(place) && place[next] == i {
				copy(row[len(a.Columns):], g.Rows[next])
				next++
			}
			o.Rows = append(o.Rows, row)
		}
	}
	return o, nil
}

// recordsIn returns the record of a value, or the records of a list in it. Anything else has none.
func recordsIn(v flow.Value) []map[string]any {
	d := json.NewDecoder(bytes.NewReader(v.Data))
	d.UseNumber()
	var x any
	if d.Decode(&x) != nil {
		return nil
	}
	list, ok := x.([]any)
	if !ok {
		list = []any{x}
	}
	var out []map[string]any
	for _, i := range list {
		if m, ok := i.(map[string]any); ok {
			out = append(out, m)
		}
	}
	return out
}

// cellOf makes a cell from data. A list or a record becomes a text.
func cellOf(v any) any {
	switch v := v.(type) {
	case nil, bool, string:
		return v
	case json.Number:
		if n, err := v.Float64(); err == nil {
			return n
		}
		return v.String()
	}
	return strings.ReplaceAll(write(v, "", ""), "\n", "; ")
}

func tableSetColumn() flow.Definition {
	return flow.Definition{
		Manifest: tableNode(flow.Manifest{Type: "table.setcol", Icon: "between-vertical-start", Title: "Ghi vào cột", About: "Đưa kết quả về lại bảng",
			Inputs: []flow.Port{{ID: "b", Title: "Bảng", Kinds: []flow.Kind{flow.Table}},
				{ID: "v", Title: "Các giá trị", Kinds: []flow.Kind{flow.Text, flow.Number, flow.Bool}, List: true, Gaps: true}},
			Outputs: []flow.Output{{ID: "o", Title: "Bảng", Kind: flow.Table}},
			Settings: append([]flow.Setting{{ID: "column", Title: "Ghi vào cột", Control: flow.CtlText, Required: true, Max: num(200)}},
				advanced(flow.Setting{ID: "filled", Title: "Ô đã có chữ", Control: flow.CtlSelect, Default: "keep", Options: options("keep", "Giữ nguyên", "replace", "Ghi đè")})...)}),
		Run: func(_ context.Context, c *flow.Call) (map[string]flow.Value, error) {
			g, err := table(c, "b")
			if err != nil {
				return nil, err
			}
			values := c.In["v"].Items
			if len(values) > len(g.Rows) { // fewer are right when only the first rows were tried
				return nil, flow.Fail("cells_many", "count", strconv.Itoa(len(values)), "rows", strconv.Itoa(len(g.Rows)))
			}
			name := oneLine(c.Settings.Text("column"))
			if at, err := places(g, name); err == nil {
				name = g.Columns[at[0]]
			} else {
				g.Columns = append(g.Columns, name)
				for i := range g.Rows {
					g.Rows[i] = append(g.Rows[i], nil)
				}
			}
			at := slices.Index(g.Columns, name)
			for i, v := range values {
				if v.Gap != "" || !blank(g.Rows[i][at]) && c.Settings.Text("filled") == "keep" {
					continue // what failed leaves its cell as it was
				}
				var x any
				if err := v.Into(&x); err != nil {
					return nil, err
				}
				g.Rows[i][at] = x
			}
			return tables("o", g)
		},
	}
}
