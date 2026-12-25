package nodes

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"

	"localai/internal/flow"
	"localai/internal/lang"
)

// tidy takes away what binary numbers add behind the comma, as in 0.1 + 0.2.
func tidy(v float64) float64 {
	if r := math.Round(v*1e6) / 1e6; !math.IsInf(r, 0) {
		return r
	}
	return v
}

// notNumbers is the failure for a column with texts where numbers are needed.
func notNumbers(column string, count int) error {
	return flow.Fail("column_numbers", "column", column, "count", strconv.Itoa(count))
}

func tableCompute() flow.Definition {
	return shape(flow.Manifest{Type: "table.compute", Icon: "calculator", Title: "Thêm cột tính", About: "Cộng, trừ, nhân, chia",
		Settings: append([]flow.Setting{
			{ID: "name", Title: "Tên cột mới", Control: flow.CtlText, Required: true, Max: num(200)},
			{ID: "calc", Title: "Phép tính", Control: flow.CtlCalc, Required: true},
		}, advanced(flow.Setting{ID: "round", Title: "Làm tròn", Control: flow.CtlSelect, Default: "0", Options: options("0", "Đến đồng", "3", "Nghìn đồng", "-2", "2 số lẻ", "none", "Không làm tròn")})...)},
		func(_ context.Context, c *flow.Call, g flow.Grid) (flow.Grid, error) {
			name, calc := oneLine(c.Settings.Text("name")), c.Settings.Calc("calc")
			if slices.Contains(g.Columns, name) {
				return g, flow.Fail("column_twice", "column", name)
			}
			var terms [2]func(r []any) any
			columns := g.Columns
			texts := make([]int, len(columns))
			for i, t := range []flow.Term{calc.Left, calc.Right} {
				if t.Number != nil {
					terms[i] = func([]any) any { return *t.Number }
					continue
				}
				at, err := places(g, t.Column)
				if err != nil {
					return g, err
				}
				terms[i] = func(r []any) any {
					if _, ok := r[at[0]].(float64); !ok && !blank(r[at[0]]) {
						texts[at[0]]++
					}
					return r[at[0]]
				}
			}
			g.Columns = append(slices.Clone(columns), name)
			for i, r := range g.Rows {
				a, b := terms[0](r), terms[1](r)
				var v any
				if calc.Op == "join" {
					if s := oneLine(cellShown(a, false) + " " + cellShown(b, false)); s != "" {
						v = s
					}
				} else if n, ok := calculate(calc.Op, a, b); ok {
					v = round(n, c.Settings.Text("round"))
				}
				g.Rows[i] = append(r, v)
			}
			if i := slices.IndexFunc(texts, func(n int) bool { return n > 0 }); i >= 0 && calc.Op != "join" {
				return g, notNumbers(columns[i], texts[i])
			}
			return g, nil
		})
}

// calculate gives nothing when a number is missing, and for a division by zero.
func calculate(op string, a, b any) (float64, bool) {
	x, ok1 := a.(float64)
	y, ok2 := b.(float64)
	if !ok1 || !ok2 || (op == "div" || op == "percent") && y == 0 {
		return 0, false
	}
	n := map[string]float64{"add": x + y, "sub": x - y, "mul": x * y, "div": x / y, "percent": x / y * 100}[op]
	return n, !math.IsInf(n, 0) && !math.IsNaN(n)
}

func round(n float64, to string) float64 {
	places, err := strconv.Atoi(to)
	if err != nil {
		return tidy(n)
	}
	unit := math.Pow(10, math.Abs(float64(places)))
	if places < 0 {
		return tidy(math.Round(tidy(n*unit)) / unit)
	}
	return math.Round(tidy(n)/unit) * unit
}

// total adds up what one group has in one column.
type total struct {
	filled, numbers int
	sum, max, min   float64
}

func (t *total) add(v any) (ok bool) {
	if blank(v) {
		return true
	}
	t.filled++
	n, ok := v.(float64)
	if !ok {
		return false
	}
	if t.numbers == 0 {
		t.max, t.min = n, n
	}
	t.numbers++
	t.sum, t.max, t.min = t.sum+n, max(t.max, n), min(t.min, n)
	return true
}

func (t *total) give(op string) any {
	switch {
	case op == "count":
		return float64(t.filled)
	case op == "sum":
		return finite(t.sum)
	case t.numbers == 0:
		return nil
	case op == "avg":
		return finite(t.sum / float64(t.numbers))
	case op == "max":
		return t.max
	}
	return t.min
}

func finite(v float64) any {
	if math.IsInf(v, 0) || math.IsNaN(v) {
		return nil
	}
	return tidy(v)
}

// label is a cell that names a group: how it is shown, and what it is put in order by.
type label struct{ shown, order any }

// labels returns how the cells of a column name groups. A column of dates is gathered by day, week, month or quarter.
func labels(g flow.Grid, column int, period string) []label {
	days, other := 0, 0
	for _, r := range g.Rows {
		if _, ok := dayOf(r[column]); ok {
			days++
		} else if !blank(r[column]) {
			other++
		}
	}
	out := make([]label, len(g.Rows))
	for i, r := range g.Rows {
		v := r[column]
		if s, ok := v.(string); ok {
			v = oneLine(s)
		}
		if blank(v) {
			v = lang.T("(trống)")
		}
		out[i] = label{v, v}
		day, ok := dayOf(r[column])
		if !ok || other > days {
			continue
		}
		switch period {
		case "week":
			year, week := day.ISOWeek()
			out[i] = label{lang.T("Tuần %d/%d", week, year), fmt.Sprintf("%d-%02d", year, week)}
		case "month":
			out[i] = label{lang.Month(day), day.Format("2006-01")}
		case "quarter":
			quarter := (int(day.Month()) + 2) / 3
			out[i] = label{lang.T("Quý %d/%d", quarter, day.Year()), fmt.Sprintf("%d-%d", day.Year(), quarter)}
		}
	}
	return out
}

type group struct {
	names  []label
	totals []total
}

// gather sorts the rows into groups, and adds up the columns of the sums for each. all is one group with every row.
func gather(g flow.Grid, by []int, period string, sums []flow.Sum) (list []*group, all *group, err error) {
	columns := make([]int, len(sums))
	for i, s := range sums {
		at, err := places(g, s.Column)
		if err != nil {
			return nil, nil, err
		}
		columns[i] = at[0]
	}
	names := make([][]label, len(by))
	for i, b := range by {
		names[i] = labels(g, b, period)
	}
	texts := make([]int, len(sums))
	all = &group{totals: make([]total, len(sums))}
	known := map[string]*group{}
	for n, r := range g.Rows {
		own := make([]label, len(by))
		cells, at := make([]any, len(by)), make([]int, len(by))
		for i := range by {
			own[i] = names[i][n]
			cells[i], at[i] = own[i].order, i
		}
		x := known[key(cells, at)]
		if x == nil {
			x = &group{own, make([]total, len(sums))}
			known[key(cells, at)] = x
			list = append(list, x)
		}
		for i, c := range columns {
			x.totals[i].add(r[c])
			if !all.totals[i].add(r[c]) && sums[i].Op != "count" {
				texts[i]++
			}
		}
	}
	for i, n := range texts {
		if n > 0 {
			return nil, nil, notNumbers(g.Columns[columns[i]], n)
		}
	}
	order := vietnameseOrder()
	slices.SortStableFunc(list, func(a, b *group) int {
		for i := range a.names {
			if n := compare(order, a.names[i].order, b.names[i].order, false); n != 0 {
				return n
			}
		}
		return 0
	})
	return list, all, nil
}

var (
	sumNames = map[string]string{"sum": "Tổng %s", "count": "Đếm %s", "avg": "Trung bình %s", "max": "Lớn nhất %s", "min": "Nhỏ nhất %s"}
	// madeNames are the texts that the names of new columns are made with.
	madeNames = append(slices.Collect(maps.Values(sumNames)), "Cột %d")
)

func periods() flow.Setting {
	return flow.Setting{ID: "period", Title: "Cột ngày gom theo", Control: flow.CtlSegmented, Default: "month", Options: options("day", "Ngày", "week", "Tuần", "month", "Tháng", "quarter", "Quý")}
}

func tableGroup() flow.Definition {
	return shape(flow.Manifest{Type: "table.group", Icon: "sigma", Title: "Cộng, gom nhóm", About: "Tổng, đếm, trung bình theo nhóm", Words: []string{"tổng", "sum"},
		Settings: append([]flow.Setting{
			{ID: "by", Title: "Gom theo", Control: flow.CtlColumns, Required: true, Portable: true},
			{ID: "sums", Title: "Tính gì", Control: flow.CtlSums, Required: true, Portable: true},
		}, advanced(periods(), toggle("total", "Thêm dòng tổng cộng", false),
			flow.Setting{ID: "order", Title: "Xếp theo", Control: flow.CtlSelect, Default: "largest", Options: options("largest", "Tổng, cao xuống thấp", "name", "Tên nhóm")})...)},
		func(_ context.Context, c *flow.Call, g flow.Grid) (flow.Grid, error) {
			by, err := places(g, c.Settings.Rows("by")...)
			if err != nil {
				return g, err
			}
			sums := c.Settings.Sums("sums")
			list, all, err := gather(g, by, c.Settings.Text("period"), sums)
			if err != nil {
				return g, err
			}
			if c.Settings.Text("order") == "largest" {
				slices.SortStableFunc(list, func(a, b *group) int {
					return compare(nil, a.totals[0].give(sums[0].Op), b.totals[0].give(sums[0].Op), true)
				})
			}
			var o flow.Grid
			for _, i := range by {
				o.Columns = append(o.Columns, fresh(g.Columns[i], o.Columns))
			}
			for _, s := range sums {
				o.Columns = append(o.Columns, fresh(cmp.Or(oneLine(s.Name), lang.T(sumNames[s.Op], s.Column)), o.Columns))
			}
			row := func(x *group, name func(i int) any) {
				r := make([]any, 0, len(o.Columns))
				for i := range by {
					r = append(r, name(i))
				}
				for i, s := range sums {
					r = append(r, x.totals[i].give(s.Op))
				}
				o.Rows = append(o.Rows, r)
			}
			for _, x := range list {
				row(x, func(i int) any { return x.names[i].shown })
			}
			if c.Settings.On("total") && len(list) > 0 {
				row(all, totalName)
			}
			return o, nil
		})
}

func totalName(i int) any {
	if i == 0 {
		return lang.T("Tổng cộng")
	}
	return nil
}

const mostPivot = 100 // columns made from values

func tablePivot() flow.Definition {
	return shape(flow.Manifest{Type: "table.pivot", Icon: "grid-3x3", Title: "Bảng chéo", About: "Hàng và cột đều là nhóm",
		Settings: append([]flow.Setting{
			{ID: "rows", Title: "Hàng", Control: flow.CtlColumns, Required: true},
			{ID: "columns", Title: "Cột", Control: flow.CtlColumns, Required: true, Max: num(1)},
			{ID: "sums", Title: "Ô bên trong", Control: flow.CtlSums, Required: true, Max: num(1)},
		}, advanced(periods(), toggle("total", "Thêm tổng cộng", true))...)},
		func(_ context.Context, c *flow.Call, g flow.Grid) (flow.Grid, error) {
			rows, err := places(g, c.Settings.Rows("rows")...)
			if err != nil {
				return g, err
			}
			across, err := places(g, c.Settings.Rows("columns")...)
			if err != nil {
				return g, err
			}
			sums, period := c.Settings.Sums("sums"), c.Settings.Text("period")
			// The same rows are gathered in four ways, so that averages and counts are right in every total too.
			cells, _, err := gather(g, append(slices.Clone(rows), across[0]), period, sums)
			if err != nil {
				return g, err
			}
			lines, all, err := gather(g, rows, period, sums)
			if err != nil {
				return g, err
			}
			heads, _, err := gather(g, across, period, sums)
			if err != nil {
				return g, err
			}
			if len(heads) > mostPivot {
				return g, flow.Fail("pivot_wide", "column", g.Columns[across[0]])
			}
			total := c.Settings.On("total")
			id := func(l ...label) string {
				r, at := make([]any, len(l)), make([]int, len(l))
				for i := range l {
					r[i], at[i] = l[i].order, i
				}
				return key(r, at)
			}
			var o flow.Grid
			for _, i := range rows {
				o.Columns = append(o.Columns, fresh(g.Columns[i], o.Columns))
			}
			column, line := map[string]int{}, map[string]int{}
			for _, h := range heads {
				column[id(h.names...)] = len(o.Columns)
				o.Columns = append(o.Columns, fresh(cellShown(h.names[0].shown, false), o.Columns))
			}
			if total {
				o.Columns = append(o.Columns, fresh(lang.T("Tổng cộng"), o.Columns))
			}
			for _, x := range lines {
				line[id(x.names...)] = len(o.Rows)
				r := make([]any, len(o.Columns))
				for i, n := range x.names {
					r[i] = n.shown
				}
				if total {
					r[len(r)-1] = x.totals[0].give(sums[0].Op)
				}
				o.Rows = append(o.Rows, r)
			}
			for _, x := range cells {
				last := len(x.names) - 1
				o.Rows[line[id(x.names[:last]...)]][column[id(x.names[last])]] = x.totals[0].give(sums[0].Op)
			}
			if total && len(lines) > 0 {
				r := make([]any, len(o.Columns))
				r[0] = totalName(0)
				for _, h := range heads {
					r[column[id(h.names...)]] = h.totals[0].give(sums[0].Op)
				}
				r[len(r)-1] = all.totals[0].give(sums[0].Op)
				o.Rows = append(o.Rows, r)
			}
			return o, nil
		})
}
