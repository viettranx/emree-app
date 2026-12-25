package nodes

import (
	"context"
	"math"
	"slices"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"

	"localai/internal/flow"
)

const mostCompared = 20_000_000 // pairs of rows

func tableJoin() flow.Definition {
	return flow.Definition{
		Manifest: tableNode(flow.Manifest{Type: "table.join", Icon: "merge", Title: "Ghép hai bảng", About: "Đối chiếu theo cột chung", Words: []string{"đối chiếu", "sao kê", "vlookup"},
			Inputs:  []flow.Port{{ID: "a", Title: "Bảng A", Kinds: []flow.Kind{flow.Table}}, {ID: "b", Title: "Bảng B", Kinds: []flow.Kind{flow.Table}}},
			Outputs: []flow.Output{{ID: "o", Title: "Dòng khớp", Kind: flow.Table}, {ID: "x", Title: "Chỉ có ở A", Kind: flow.Table}, {ID: "y", Title: "Chỉ có ở B", Kind: flow.Table}},
			Settings: append([]flow.Setting{
				{ID: "on", Title: "Khớp khi", Control: flow.CtlPairs, Required: true, Portable: true, Max: num(10)},
				{ID: "keep", Title: "Giữ lại", Control: flow.CtlSelect, Default: "both", Options: options("both", "Chỉ dòng khớp", "a", "Tất cả bảng A", "all", "Tất cả hai bảng")},
			}, advanced(
				flow.Setting{ID: "once", Title: "Mỗi dòng ở bảng B chỉ khớp một lần", Hint: "Tắt khi bảng B là danh mục, ví dụ mã hàng hoặc khách hàng", Control: flow.CtlToggle, Default: true},
				toggle("alike", "Tên gần giống cũng tính là khớp", false),
				flow.Setting{ID: "money_off", Title: "Số tiền lệch tối đa", Hint: "Tính cho mọi cột số trong phần “Khớp khi”", Control: flow.CtlNumber, Default: 0, Min: num(0), Unit: "đồng"},
				flow.Setting{ID: "days_off", Title: "Số ngày lệch tối đa", Control: flow.CtlNumber, Default: 2, Min: num(0), Max: num(366), Whole: true, Unit: "ngày"},
			)...)}),
		Run: func(ctx context.Context, c *flow.Call) (map[string]flow.Value, error) {
			a, err := table(c, "a")
			if err != nil {
				return nil, err
			}
			b, err := table(c, "b")
			if err != nil {
				return nil, err
			}
			var on [][2]int
			for _, p := range c.Settings.Pairs("on") {
				i, err := places(a, p.From)
				if err != nil {
					return nil, err
				}
				j, err := places(b, p.To)
				if err != nil {
					return nil, err
				}
				on = append(on, [2]int{i[0], j[0]})
			}
			m := matcher{on, c.Settings.On("alike"), c.Settings.On("once"), c.Settings.Number("money_off"), c.Settings.Number("days_off")}
			partner, used, err := m.match(ctx, a.Rows, b.Rows)
			if err != nil {
				return nil, err
			}
			return joined(a, b, on, partner, used, c.Settings.Text("keep"))
		},
	}
}

type matcher struct {
	on          [][2]int
	alike, once bool
	money, days float64
}

// match finds the closest row of b for every row of a, or -1.
func (m matcher) match(ctx context.Context, a, b [][]any) (partner []int, used []bool, err error) {
	// Rows are only compared with those that agree in every cell that allows no difference.
	bucket := map[string][]int{}
	for i, r := range b {
		k := m.sure(r, 1)
		bucket[k] = append(bucket[k], i)
	}
	used, partner = make([]bool, len(b)), make([]int, len(a))
	for i := range partner {
		partner[i] = -1
	}
	left := mostCompared
	// Rows that are the same come first. Otherwise one that is only close could take away the row that belongs to another.
	for _, same := range []bool{true, false} {
		for i, r := range a {
			if ctx.Err() != nil {
				return nil, nil, ctx.Err()
			}
			if partner[i] >= 0 {
				continue
			}
			best := math.Inf(1)
			for _, j := range bucket[m.sure(r, 0)] {
				if m.once && used[j] {
					continue
				}
				if left--; left < 0 {
					return nil, nil, flow.Fail("join_big")
				}
				if d, ok := m.distance(r, b[j]); ok && d < best && (d == 0 || !same) {
					if partner[i], best = j, d; d == 0 {
						break
					}
				}
			}
			if partner[i] >= 0 {
				used[partner[i]] = true
			}
		}
	}
	return partner, used, nil
}

// sure names the cells that must agree. The kind of a cell decides, so it is part of the name.
func (m matcher) sure(r []any, side int) string {
	cells, at := make([]any, len(m.on)), make([]int, len(m.on))
	for i, p := range m.on {
		at[i] = i
		v := r[p[side]]
		_, isNumber := v.(float64)
		_, isDay := dayOf(v)
		switch {
		case blank(v):
			cells[i] = ""
		case isNumber && m.money > 0:
			cells[i] = "(số)"
		case isDay && m.days > 0:
			cells[i] = "(ngày)"
		case !isNumber && !isDay && m.alike:
			cells[i] = "(chữ)"
		default:
			cells[i] = v
		}
	}
	return key(cells, at)
}

// distance is 0 for rows that are the same in all columns to match. Two empty cells do not match: nothing says that they belong together.
func (m matcher) distance(a, b []any) (d float64, ok bool) {
	some := false
	for _, p := range m.on {
		x, y := a[p[0]], b[p[1]]
		if blank(x) || blank(y) {
			if blank(x) != blank(y) {
				return 0, false
			}
			continue
		}
		some = true
		n, ok1 := x.(float64)
		o, ok2 := y.(float64)
		s, ok3 := dayOf(x)
		t, ok4 := dayOf(y)
		switch {
		case ok1 && ok2:
			off := math.Abs(tidy(n - o))
			if off > m.money {
				return 0, false
			}
			if off > 0 {
				d += 1 + off/m.money
			}
		case ok3 && ok4:
			off := math.Abs(s.Sub(t).Hours() / 24)
			if off > m.days {
				return 0, false
			}
			d += off / max(m.days, 1)
		case folded(x) == folded(y):
		case m.alike:
			off := unlike(cellText(x), cellText(y))
			if off > 0.2 {
				return 0, false
			}
			d += off
		default:
			return 0, false
		}
	}
	return d, some
}

// letters leaves out accents, signs and capitals, which people type in different ways.
func letters(s string) []rune {
	var out []rune
	for _, r := range norm.NFD.String(strings.ToLower(s)) {
		if r == 'đ' {
			r = 'd'
		}
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			out = append(out, r)
		}
	}
	return out[:min(len(out), 100)]
}

// unlike is the share of letters that have to change to make one name from the other. Digits must be the same: "Kho 1" is not "Kho 2".
func unlike(a, b string) float64 {
	x, y := letters(a), letters(b)
	digits := func(l []rune) string {
		return string(slices.DeleteFunc(slices.Clone(l), func(r rune) bool { return !unicode.IsDigit(r) }))
	}
	if len(x) == 0 || len(y) == 0 || digits(x) != digits(y) {
		return 1
	}
	row := make([]int, len(y)+1)
	for j := range row {
		row[j] = j
	}
	for i, r := range x {
		before := row[0]
		row[0] = i + 1
		for j, s := range y {
			change := before
			if r != s {
				change++
			}
			before = row[j+1]
			row[j+1] = min(change, row[j]+1, row[j+1]+1)
		}
	}
	return float64(row[len(y)]) / float64(max(len(x), len(y)))
}

// joined builds the three tables. A column of b that was matched with one of the same name is not there twice.
func joined(a, b flow.Grid, on [][2]int, partner []int, used []bool, keep string) (map[string]flow.Value, error) {
	o := flow.Grid{Columns: slices.Clone(a.Columns)}
	place := make([]int, len(b.Columns))
	for j, name := range b.Columns {
		place[j] = -1
		if !slices.ContainsFunc(on, func(p [2]int) bool { return p[1] == j && a.Columns[p[0]] == name }) {
			if place[j] = len(o.Columns); slices.Contains(o.Columns, name) {
				name = fresh(name+" (B)", o.Columns)
			}
			o.Columns = append(o.Columns, name)
		}
	}
	add := func(x, y []any) {
		row := make([]any, len(o.Columns))
		copy(row, x)
		for j, v := range y {
			if place[j] >= 0 {
				row[place[j]] = v
			}
		}
		if x == nil {
			for _, p := range on {
				row[p[0]] = y[p[1]]
			}
		}
		o.Rows = append(o.Rows, row)
	}
	onlyA, onlyB := flow.Grid{Columns: a.Columns}, flow.Grid{Columns: b.Columns}
	for i, r := range a.Rows {
		if partner[i] >= 0 {
			add(r, b.Rows[partner[i]])
			continue
		}
		onlyA.Rows = append(onlyA.Rows, r)
		if keep != "both" {
			add(r, nil)
		}
	}
	for j, r := range b.Rows {
		if used[j] {
			continue
		}
		onlyB.Rows = append(onlyB.Rows, r)
		if keep == "all" {
			add(nil, r)
		}
	}
	return tables("o", o, "x", onlyA, "y", onlyB)
}
