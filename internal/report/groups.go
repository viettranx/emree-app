package report

import (
	"cmp"
	"slices"
	"strconv"
	"strings"
	"time"

	"localai/internal/lang"
)

// group is rows that belong together under one label.
type group struct {
	label string
	rows  [][]any
}

// nameless is the label of rows without a text.
func nameless() string { return lang.T("(Không ghi)") }

// byText groups rows by the text of a role, in the order the texts first appear.
func (s *sheet) byText(rows [][]any, role string) []group {
	s.use(role)
	var out []group
	at := map[string]int{}
	for _, r := range rows {
		label := s.text(r, role)
		if label == "" {
			label = nameless()
		}
		key := strings.ToLower(label)
		i, ok := at[key]
		if !ok {
			i, at[key] = len(out), len(out)
			out = append(out, group{label: label})
		}
		out[i].rows = append(out[i].rows, r)
	}
	return out
}

// ranked puts the groups with the largest value first and folds those after the top into one, so that nothing leaves the total.
func (s *sheet) ranked(groups []group, f formula, top int) []group {
	value := map[string]float64{}
	for _, g := range groups {
		value[g.label], _ = s.value(g.rows, f)
	}
	slices.SortStableFunc(groups, func(a, b group) int { return cmp.Compare(value[b.label], value[a.label]) })
	if top <= 0 || len(groups) <= top+1 {
		return groups
	}
	rest := group{label: restLabel(len(groups) - top)}
	for _, g := range groups[top:] {
		rest.rows = append(rest.rows, g.rows...)
	}
	return append(groups[:top:top], rest)
}

// restFormat names the groups after the top.
const restFormat = "Khác (%d mục)"

func restPrefix() string {
	before, _, _ := strings.Cut(lang.T(restFormat), "%d")
	return before
}

func restLabel(n int) string {
	if n == 1 && lang.IsEnglish() {
		return restPrefix() + "1 item)"
	}
	return lang.T(restFormat, n)
}

func isRest(label string) bool { return strings.HasPrefix(label, restPrefix()) }

// restNote says how much the groups after the top are together: "12 mục khác: 3,4 triệu."
func restNote(label string, v float64, unit string) string {
	return lang.T("%s khác: %s.", strings.TrimSuffix(strings.TrimPrefix(label, restPrefix()), ")"), Short(v, unit))
}

// weekdays are looked up where they are written.
var weekdays = []string{"T2", "T3", "T4", "T5", "T6", "T7", "CN"}

// byWeekday always has the seven days, Monday first.
func (s *sheet) byWeekday(rows [][]any, role string) []group {
	s.use(role)
	out := make([]group, len(weekdays))
	for i, w := range weekdays {
		out[i].label = lang.T(w)
	}
	some := false
	for _, r := range rows {
		if d, ok := s.day(r, role); ok {
			i := (int(d.Weekday()) + 6) % 7
			out[i].rows, some = append(out[i].rows, r), true
		}
	}
	if !some {
		return nil
	}
	return out
}

// byHour has every hour between the first and the last with rows.
func (s *sheet) byHour(rows [][]any) []group {
	s.use("hour")
	hours := make([]group, 24)
	first, last := 24, -1
	for _, r := range rows {
		if h, ok := s.cell(r, "hour").(float64); ok && h >= 0 && h < 24 {
			i := int(h)
			hours[i].rows = append(hours[i].rows, r)
			first, last = min(first, i), max(last, i)
		}
	}
	for i := range hours {
		hours[i].label = strconv.Itoa(i) + lang.As("hour", "h")
	}
	if last < 0 {
		return nil
	}
	return hours[first : last+1]
}

// grain is a length of time that rows are grouped by.
type grain struct {
	start func(time.Time) time.Time
	next  func(time.Time) time.Time
	label func(t time.Time, year string) string
	name  func(time.Time) string // in a sentence
}

func date(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 0, 0, 0, 0, time.UTC) }

func monday(t time.Time) time.Time { return t.AddDate(0, 0, -(int(t.Weekday())+6)%7) }

func quarterOf(t time.Time) int { return int(t.Month()-1)/3 + 1 }

var grainOf = map[string]grain{
	"day": {func(t time.Time) time.Time { return t }, func(t time.Time) time.Time { return t.AddDate(0, 0, 1) },
		func(t time.Time, _ string) string { return lang.ShortDay(t) }, nil},
	"week": {monday, func(t time.Time) time.Time { return t.AddDate(0, 0, 7) },
		func(t time.Time, _ string) string {
			end := t.AddDate(0, 0, 6)
			switch {
			case end.Month() != t.Month():
				return lang.ShortDay(t) + "–" + lang.ShortDay(end)
			case lang.IsEnglish():
				return t.Format("2") + "–" + lang.ShortDay(end)
			}
			return t.Format("02") + "–" + lang.ShortDay(end)
		}, func(t time.Time) string { return lang.T("tuần từ %s", lang.Day(t)) }},
	"month": {func(t time.Time) time.Time { return date(t.Year(), t.Month(), 1) }, func(t time.Time) time.Time { return t.AddDate(0, 1, 0) },
		func(t time.Time, year string) string {
			if lang.IsEnglish() {
				return t.Format("Jan") + year
			}
			return "T" + strconv.Itoa(int(t.Month())) + year
		}, monthName},
	"quarter": {func(t time.Time) time.Time { return date(t.Year(), (t.Month()-1)/3*3+1, 1) }, func(t time.Time) time.Time { return t.AddDate(0, 3, 0) },
		func(t time.Time, year string) string { return "Q" + strconv.Itoa(quarterOf(t)) + year },
		func(t time.Time) string { return lang.T("quý %d/%d", quarterOf(t), t.Year()) }},
	"year": {func(t time.Time) time.Time { return date(t.Year(), 1, 1) }, func(t time.Time) time.Time { return t.AddDate(1, 0, 0) },
		func(t time.Time, _ string) string { return strconv.Itoa(t.Year()) }, func(t time.Time) string { return lang.T("năm %d", t.Year()) }},
}

// pick chooses the grain that gives a readable number of points: the one that is asked for, or a coarser one when that would be too many.
func pick(asked string, first, last time.Time) string {
	span, months := days(first, last), (last.Year()-first.Year())*12+int(last.Month()-first.Month())+1
	points := map[string]float64{"day": span, "week": span/7 + 1, "month": float64(months), "quarter": float64(months)/3 + 1}
	order := []string{"day", "week", "month", "quarter", "year"}
	if at := slices.Index(order, asked); at >= 0 {
		for ; at < len(order)-1 && points[order[at]] > maxPoints; at++ {
		}
		return order[at]
	}
	switch {
	case last.Sub(first) <= 31*24*time.Hour:
		return "day"
	case months <= 24:
		return "month"
	case months <= 72:
		return "quarter"
	}
	return "year"
}

// byTime groups rows by day, week, month, quarter or year and leaves no gap between the first and the last: a time without rows is a group without rows.
func (s *sheet) byTime(rows [][]any, role, asked string) []group {
	s.use(role)
	lost := 0
	for _, r := range rows {
		if _, ok := s.day(r, role); !ok && s.cell(r, role) != nil {
			lost++
		}
	}
	s.missed(gap{s.names[role], needTime}, lost)
	first, last, ok := spanOf(s, rows, role)
	if !ok {
		return nil
	}
	if role == "day" && s.within != (span{}) {
		first, last = s.within.from, s.within.to
	}
	unit := pick(asked, first, last)
	g := grainOf[unit]
	year := func(t time.Time) string {
		switch {
		case first.Year() == last.Year():
			return ""
		case lang.IsEnglish():
			return " " + t.Format("2006")
		}
		return "/" + t.Format("06")
	}
	var out []group
	var starts []time.Time
	at := map[time.Time]int{}
	for t := g.start(first); !t.After(g.start(last)) && len(out) < 400; t = g.next(t) {
		at[t] = len(out)
		out, starts = append(out, group{label: g.label(t, year(t))}), append(starts, t)
	}
	for _, r := range rows {
		if d, ok := s.day(r, role); ok {
			if i, ok := at[g.start(d)]; ok {
				out[i].rows = append(out[i].rows, r)
			}
		}
	}
	if g.name != nil {
		var missing []string
		for i, x := range out {
			if len(x.rows) == 0 {
				missing = append(missing, g.name(starts[i]))
			}
		}
		s.missingPeriods(missing)
	}
	return out
}
