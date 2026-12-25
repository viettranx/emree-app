package report

import (
	"slices"
	"strings"
	"time"
)

// ready says whether a formula has the columns it needs, and no check speaks against it.
func (s *sheet) ready(f formula) bool {
	if !s.can(f.Where) || slices.ContainsFunc(f.also, func(w string) bool { return !s.can(w) }) || !s.has(f.needs...) {
		return false
	}
	for _, list := range append(f.and, f.Filter) {
		for _, c := range list {
			if !s.has(c.Field) {
				return false
			}
		}
	}
	for _, t := range f.Of {
		if role, _, _ := term(t); s.kinds[role] == isPercent && f.Op != "row" { // a rate is never added up
			return false
		}
	}
	usable := false
	switch f.Op {
	case "count":
		usable = true
	case "latest_day":
		usable = s.has("day")
	case "distinct":
		role, _, optional := term(f.Role)
		usable = optional || s.has(role)
	case "distinct_new":
		usable = s.has(f.Role, "day")
	case "distinct_repeat":
		usable = s.has(f.Role, "order")
	case "last":
		usable = s.usable(f.Of) && s.has("day")
	case "div", "sub":
		other := s.second(f)
		usable = f.a != nil && other != nil && s.ready(*f.a) && other.ready(*f.b) && (other == s || len(f.and) == 0 && len(f.Filter) == 0)
	case "", "sum", "avg", "min", "max", "median", "row":
		usable = s.usable(f.Of)
	}
	return usable && !s.hidden(f.checks)
}

// second is the sheet B is computed from.
func (s *sheet) second(f formula) *sheet {
	if f.BTable == "" {
		return s
	}
	return s.peers[f.BTable]
}

// chosen returns the rows a formula is about.
func (s *sheet) chosen(rows [][]any, f formula) [][]any {
	rows = s.filter(rows, f.Where)
	for _, w := range f.also {
		rows = s.filter(rows, w)
	}
	rows = s.meeting(rows, f.Filter)
	for _, list := range f.and {
		rows = s.meeting(rows, list)
	}
	if f.Latest && s.has("day") {
		rows = s.ofLatest(rows)
	}
	return rows
}

// value computes a formula over rows. It returns false when there is nothing to say: no rows to average, nothing to divide by.
func (s *sheet) value(rows [][]any, f formula) (float64, bool) {
	s.check(f.checks)
	rows = s.chosen(rows, f)
	switch f.Op {
	case "div", "sub":
		return s.combined(rows, f)
	case "count":
		return float64(len(rows)), true
	case "latest_day": // a day is no number: tables of groups ask latestDay
		return 0, false
	case "distinct", "distinct_new", "distinct_repeat":
		return s.distinct(rows, f), true
	case "last":
		rows = s.last(rows, f.Of)
	case "row":
		if len(rows) != 1 { // the values of several rows cannot be added up
			return 0, false
		}
	}
	for _, t := range f.Of {
		role, _, _ := term(t)
		s.use(role)
	}
	miss := map[string]int{}
	total, read := 0.0, 0
	var all []float64
	for _, r := range rows {
		v, ok := s.measure(r, f.Of, miss)
		if !ok {
			continue
		}
		total, read = total+v, read+1
		if f.Op == "min" || f.Op == "max" || f.Op == "median" {
			all = append(all, v)
		}
	}
	for name, n := range miss {
		s.missed(gap{name, needNumber}, n)
	}
	if f.Op == "" || f.Op == "sum" {
		return total, true
	}
	if read == 0 {
		return 0, false
	}
	slices.Sort(all)
	switch f.Op {
	case "avg":
		return total / float64(read), true
	case "min":
		return all[0], true
	case "max":
		return all[len(all)-1], true
	case "median":
		return (all[(len(all)-1)/2] + all[len(all)/2]) / 2, true
	}
	return total, true
}

// combined divides one metric by another or takes it away. Both are computed over the same rows, unless the second has a table of its own.
func (s *sheet) combined(rows [][]any, f formula) (float64, bool) {
	other, otherRows := s, rows
	if f.BTable != "" {
		if other = s.second(f); other == nil {
			return 0, false
		}
		otherRows = other.rows
	}
	a, okA := s.value(rows, *f.a)
	b, okB := other.value(otherRows, *f.b)
	if !okA || !okB {
		return 0, false
	}
	k := f.Scale
	if k == 0 {
		k = 1
	}
	if f.Op == "sub" {
		return (a - b) * k, true
	}
	if b <= 0 {
		return 0, false
	}
	if f.Days {
		k *= other.days
	}
	return a / b * k, k > 0
}

// distinct counts the different texts of a role. A row without an order number, in a table that has them or not, is an order of its own.
func (s *sheet) distinct(rows [][]any, f formula) float64 {
	role, _, optional := term(f.Role)
	if optional && !s.has(role) {
		return float64(len(rows))
	}
	s.use(role)
	alone := 0
	seen := map[string]map[string]bool{} // to the orders, where they are needed
	var first map[string]time.Time
	if f.Op == "distinct_new" {
		first = s.firstSeen(role)
	}
	for _, r := range rows {
		key := strings.ToLower(s.text(r, role))
		if key == "" {
			alone++
			continue
		}
		if first != nil {
			if d, ok := s.day(r, "day"); !ok || !d.Equal(first[key]) {
				continue
			}
		}
		if seen[key] == nil {
			seen[key] = map[string]bool{}
		}
		if f.Op == "distinct_repeat" {
			if o := s.text(r, "order"); o != "" {
				seen[key][o] = true
			}
		}
	}
	n := 0
	for _, orders := range seen {
		if f.Op != "distinct_repeat" || len(orders) > 1 {
			n++
		}
	}
	if optional {
		n += alone
	}
	return float64(n)
}

// firstSeen returns the first day of every text of a role in the whole table, also outside the period.
func (s *sheet) firstSeen(role string) map[string]time.Time {
	out := map[string]time.Time{}
	for _, r := range s.filter(s.all, "sold") {
		if d, ok := s.day(r, "day"); ok {
			key := strings.ToLower(s.text(r, role))
			if before, seen := out[key]; !seen || d.Before(before) {
				out[key] = d
			}
		}
	}
	return out
}

// last returns the row that was written last on the last day. A file may begin with the newest row.
func (s *sheet) last(rows [][]any, terms []string) [][]any {
	var with [][]any
	for _, r := range rows {
		if _, ok := s.day(r, "day"); ok {
			if _, ok := s.measure(r, terms, nil); ok {
				with = append(with, r)
			}
		}
	}
	if len(with) == 0 {
		return nil
	}
	begin, _ := s.day(with[0], "day")
	end, _ := s.day(with[len(with)-1], "day")
	newestFirst := begin.After(end)
	best := 0
	for i, r := range with {
		d, _ := s.day(r, "day")
		if top, _ := s.day(with[best], "day"); d.After(top) || d.Equal(top) && !newestFirst {
			best = i
		}
	}
	return with[best : best+1]
}

func (s *sheet) latestDay(rows [][]any, f formula) any {
	s.use("day")
	var top time.Time
	for _, r := range s.chosen(rows, f) {
		if d, ok := s.day(r, "day"); ok && d.After(top) {
			top = d
		}
	}
	if top.IsZero() {
		return nil
	}
	return top.Format(time.DateOnly)
}

// unit is the unit of a value of this sheet: a table in dollars is not shown in đồng.
func (s *sheet) unit(unit string) string {
	if s.money != "" && IsMoney(unit) {
		return s.money
	}
	return unit
}

// column makes the head of a column of a table.
func (s *sheet) column(title, kind string) Column {
	if s.money != "" && kind == ColMoney {
		return Column{Title: strings.TrimSpace(title + " (" + s.money + ")"), Kind: ColNumber}
	}
	return Column{Title: title, Kind: kind}
}
