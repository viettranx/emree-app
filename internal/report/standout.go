package report

import (
	"strings"

	"localai/internal/lang"
)

// fewStand is how many rows everybody sees at a glance.
const fewStand = 3

// standouts names the rows of a list of debts or late tasks that matter most: the largest, the one that waits longest, and who holds most of them.
// They are chosen from all rows, because a page and a model get only the first ones.
func (s *sheet) standouts(where string, rows [][]any) []Item {
	if len(rows) <= fewStand {
		return nil
	}
	switch where {
	case "overdue", "due_soon", "owed":
		return s.largestDebts(rows)
	case "late":
		return s.latestTasks(rows)
	}
	return nil
}

func (s *sheet) largestDebts(rows [][]any) []Item {
	largest, most := -1, 0.0
	for i, r := range rows {
		if v, ok := s.measure(r, []string{"remaining"}, nil); ok && v > most {
			largest, most = i, v
		}
	}
	oldest, days := s.longest(rows)
	say := func(label string, i int) Item {
		parts := []string{s.text(rows[i], "partner"), s.text(rows[i], "doc")}
		if v, ok := s.measure(rows[i], []string{"remaining"}, nil); ok {
			parts = append(parts, Full(v, s.unit("đ")))
		}
		if s.can("overdue") {
			parts = append(parts, small(s.dueState(rows[i])))
		}
		return Item{Text: label + ": " + listed(parts), Tone: Warn}
	}
	switch {
	case largest < 0:
		return nil
	case days <= 0:
		return []Item{say(lang.T("Khoản lớn nhất"), largest)}
	case oldest == largest:
		return []Item{say(lang.T("Khoản lớn nhất, cũng quá hạn lâu nhất"), largest)}
	}
	return []Item{say(lang.T("Khoản lớn nhất"), largest), say(lang.T("Quá hạn lâu nhất"), oldest)}
}

func (s *sheet) latestTasks(rows [][]any) []Item {
	i, days := s.longest(rows)
	if days <= 0 {
		return nil
	}
	out := []Item{{Text: lang.T("Trễ lâu nhất: %s", listed([]string{s.text(rows[i], "task"), s.text(rows[i], "staff"), lang.T("trễ %d %s", days, lang.Count(days, "ngày"))})), Tone: Bad}}
	if !s.has("staff") {
		return out
	}
	who, most, next := "", 0, 0
	for _, g := range s.byText(rows, "staff") {
		switch n := len(g.rows); {
		case g.label == nameless():
		case n > most:
			who, most, next = g.label, n, most
		case n > next:
			next = n
		}
	}
	if most > next && most > 1 { // with several people in front nobody stands out
		out = append(out, Item{Text: lang.T("Giữ nhiều việc trễ nhất: %s, %d/%d việc trễ", who, most, len(rows)), Tone: Bad})
	}
	return out
}

// longest finds the row that was due first.
func (s *sheet) longest(rows [][]any) (at, days int) {
	for i, r := range rows {
		if d, ok := s.overdue(r); ok && d > days {
			at, days = i, d
		}
	}
	return at, days
}

func listed(parts []string) string {
	var out []string
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return strings.Join(out, ", ")
}
