package report

import (
	"cmp"
	"slices"
	"time"

	"localai/internal/lang"
)

// What a screen shows of a table before a report is made of it.

// PlainName is a name in small letters without accents and signs, for comparing.
func PlainName(s string) string { return plainName(s) }

// Samples returns the first different values of a column, as a person reads them.
func Samples(t Table, column, most int) (out []string) {
	for _, r := range t.Rows[:min(len(t.Rows), judged)] {
		if len(out) == most {
			break
		}
		if column < len(r) && !vacant(r[column]) {
			if s := sampleText(r[column]); !slices.Contains(out, s) {
				out = append(out, s)
			}
		}
	}
	return out
}

// CanBe says whether what stands in a column can be what a role says, whatever the column is called.
func CanBe(t Table, column, role string) bool {
	i := slices.Index(t.Columns, column)
	r, ok := RoleOf(role)
	return ok && i >= 0 && look(t, i).filled > 0 && look(t, i).fits(r.Kind)
}

// Days returns the first and the last day of a column. Both are empty when it has none.
func Days(t Table, column string) (string, string) {
	at := slices.Index(t.Columns, column)
	var first, last time.Time
	for _, r := range t.Rows {
		if at < 0 || at >= len(r) {
			continue
		}
		if d, ok := dayOf(r[at]); ok {
			if first.IsZero() || d.Before(first) {
				first = d
			}
			if d.After(last) {
				last = d
			}
		}
	}
	return iso(first), iso(last)
}

// TellingRow is a row in which the columns of a question can be compared. There is one value for each choice.
type TellingRow struct {
	Label  string
	Values []string
}

// TellingRows picks rows in which the columns differ, and the first rows when there are not enough of them.
func TellingRows(t Table, of []Choice, most int) (out []TellingRow) {
	var at []int
	for _, c := range of {
		at = append(at, slices.Index(t.Columns, c.Column))
	}
	name := -1 // the column that names a row: the first one with words or codes that is not asked about
	for i := range t.Columns {
		if l := look(t, i); !slices.Contains(at, i) && l.filled > 0 && l.numbers+l.days < l.filled {
			name = i
			break
		}
	}
	cell := func(r []any, i int) string {
		if i < 0 || i >= len(r) || vacant(r[i]) {
			return ""
		}
		return sampleText(r[i])
	}
	for _, differ := range []bool{true, false} {
		for n, r := range t.Rows[:min(len(t.Rows), judged)] {
			if len(out) == most {
				return out
			}
			row := TellingRow{Label: cmp.Or(cell(r, name), lang.T("Dòng %s", count(n+1)))}
			same, some := true, false
			for _, i := range at {
				v := cell(r, i)
				same, some = same && (len(row.Values) == 0 || v == row.Values[0]), some || v != ""
				row.Values = append(row.Values, cmp.Or(v, "–"))
			}
			if some && same != differ && !slices.ContainsFunc(out, func(x TellingRow) bool { return x.Label == row.Label }) {
				out = append(out, row)
			}
		}
	}
	return out
}
