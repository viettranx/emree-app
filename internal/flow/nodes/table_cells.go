package nodes

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"golang.org/x/text/unicode/norm"

	"localai/internal/flow"
	"localai/internal/lang"
	"localai/internal/parsers"
)

const mostRows = 100_000

const (
	guess      = parsers.GuessStyle
	commaIsDot = parsers.CommaIsDot
	dotIsDot   = parsers.DotIsDot
)

func number(s, style string) (float64, bool)        { return parsers.Number(s, style) }
func date(s string, monthFirst bool) (string, bool) { return parsers.Day(s, monthFirst) }

func dayOf(v any) (time.Time, bool) {
	s, ok := v.(string)
	if !ok {
		return time.Time{}, false
	}
	t, err := time.Parse(time.DateOnly, s)
	return t, err == nil
}

// kinds turns the texts of a column into numbers or dates when most of them are some.
func kinds(g flow.Grid, style string, monthFirst, datesOnly bool) {
	parsers.Kinds(g.Rows, len(g.Columns), style, monthFirst, datesOnly)
}

// grid makes a table from rows. The first one has the names of the columns; every column gets one of its own.
func grid(rows [][]any) (flow.Grid, error) {
	if len(rows) == 0 {
		return flow.Grid{}, flow.Fail("table_empty")
	}
	wide := 0
	for _, r := range rows {
		wide = max(wide, len(r))
	}
	if wide == 0 {
		return flow.Grid{}, flow.Fail("table_empty")
	}
	if wide > flow.MaxColumns {
		return flow.Grid{}, flow.Fail("table_wide", "max", strconv.Itoa(flow.MaxColumns))
	}
	if len(rows) > mostRows+1 {
		return flow.Grid{}, tooLong()
	}
	g := flow.Grid{Rows: make([][]any, 0, len(rows)-1)}
	for i := range wide {
		name := ""
		if i < len(rows[0]) {
			name = oneLine(cellText(rows[0][i]))
		}
		if name == "" {
			name = lang.T("Cột %d", i+1)
		}
		g.Columns = append(g.Columns, fresh(name, g.Columns))
	}
	for _, r := range rows[1:] {
		full := make([]any, wide)
		copy(full, r)
		g.Rows = append(g.Rows, full)
	}
	return g, nil
}

func tooLong() error { return flow.Fail("table_long", "max", strconv.Itoa(mostRows)) }

// fresh adds a number to a name that is taken.
func fresh(name string, taken []string) string {
	out := name
	for n := 2; slices.Contains(taken, out); n++ {
		out = fmt.Sprintf("%s (%d)", name, n)
	}
	return out
}

func blank(v any) bool {
	s, ok := v.(string)
	return v == nil || ok && strings.TrimSpace(s) == ""
}

// cellText is a cell as plain text, with a number as a computer writes it.
func cellText(v any) string {
	switch v := v.(type) {
	case string:
		return v
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	case bool:
		return yesNo(v)
	}
	return ""
}

// cellShown is a cell for people.
func cellShown(v any, money bool) string {
	if n, ok := v.(float64); ok && money {
		return lang.Number(n)
	}
	if t, ok := dayOf(v); ok {
		return lang.Day(t)
	}
	return cellText(v)
}

func folded(v any) string { return strings.ToLower(norm.NFC.String(oneLine(cellText(v)))) }

// table is what the input of a node holds.
func table(c *flow.Call, port string) (flow.Grid, error) {
	g, ok := c.In[port].Grid()
	if !ok {
		return g, flow.Fail("unexpected")
	}
	return g, nil
}

func tables(list ...any) (map[string]flow.Value, error) {
	res := map[string]flow.Value{}
	for i := 0; i+1 < len(list); i += 2 {
		g := list[i+1].(flow.Grid)
		if len(g.Rows) > mostRows {
			return nil, tooLong()
		}
		v, ok := flow.TableValue(g)
		if !ok {
			return nil, flow.Fail("table_wide", "max", strconv.Itoa(flow.MaxColumns))
		}
		res[list[i].(string)] = v
	}
	return res, nil
}

// places finds columns by their names, in the way people write them. A name that the app itself made is found in either language: a workflow keeps the one it was built with.
func places(g flow.Grid, names ...string) ([]int, error) {
	out := make([]int, 0, len(names))
	for _, n := range names {
		at := slices.Index(g.Columns, n)
		if at < 0 {
			at = slices.IndexFunc(g.Columns, func(c string) bool { return folded(c) == folded(n) })
		}
		if at < 0 {
			at = slices.IndexFunc(g.Columns, func(c string) bool { return lang.Same(c, n, madeNames...) })
		}
		if at < 0 {
			return nil, flow.Fail("column_gone", "column", n)
		}
		out = append(out, at)
	}
	return out, nil
}

// markdown writes a table for a document or a model.
func markdown(g flow.Grid, bar string) (head string, rows []string) {
	money := make([]bool, len(g.Columns))
	for i := range money {
		money[i] = parsers.IsMoney(g.Rows, i)
	}
	line := func(cell func(i int) string) string {
		var b strings.Builder
		b.WriteString("|")
		for i := range g.Columns {
			b.WriteString(" " + strings.ReplaceAll(oneLine(cell(i)), "|", bar) + " |")
		}
		return b.String()
	}
	head = line(func(i int) string { return g.Columns[i] }) + "\n" + line(func(int) string { return "---" })
	for _, r := range g.Rows {
		rows = append(rows, line(func(i int) string { return cellShown(r[i], money[i]) }))
	}
	return head, rows
}
