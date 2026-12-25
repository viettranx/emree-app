package report

import (
	"cmp"
	"slices"
	"strings"
	"time"

	"localai/internal/lang"
)

// SwitchPeriod makes a saved page switch between periods instead of the values of a role.
const SwitchPeriod = "period"

// Range is a choice of days with its name. None says that the tables have no rows for it.
type Range struct {
	ID, Name, Days string
	From, To       string // 2026-12-01; empty when the choice has no days of its own
	None           bool
	Unit           string `json:"-"` // month, quarter or year when it is a whole one of the periods before
}

// MonthOf names the month of a day: "Tháng 12/2026".
func MonthOf(day string) string {
	t, ok := dayOf(day)
	if !ok {
		return ""
	}
	return spanName("month", span{from: t})
}

// Dimension is a column with few different values, which the report can be filtered by.
type Dimension struct {
	Role, Name string
	Values     []string // the most frequent first
}

// Look is what a screen offers around a report.
type Look struct {
	First, Last       string // the days the table reaches from and to
	Periods, Compares []Range
	Period, Compare   string
	From, To          string
	Dimensions        []Dimension
	Empty             bool    // no row is left in the period and under the filters
	Nearest           []Range // the months closest to the period that have rows
}

const (
	mostValues  = 200
	mostNearest = 3
)

// Look finds out which periods, comparisons and filters there are, and whether anything is left.
func (k *Book) Look(t Template, in Input) Look {
	b := k.builder(t, in)
	out := Look{Dimensions: k.dimensions(t)}
	p := in.Period
	if t.Period != nil {
		p = p.or(*t.Period)
	}
	p.Role = cmp.Or(p.Role, "day")
	second := b.sheets[Earlier]
	if second != nil && in.Period.Preset == "" { // each of the two tables is one period
		p.Preset = "all"
	}
	lead := k.sheets[b.lead]
	if lead == nil || t.Period == nil && in.Period.Preset == "" {
		for _, x := range t.Tables {
			if s := b.sheets[x.ID]; s != nil {
				out.Empty = len(s.rows) == 0
				break
			}
		}
		return out
	}
	first, last, _ := spanOf(lead, lead.rows, p.Role)
	out.First, out.Last = iso(first), iso(last)
	out.Period, out.Compare = cmp.Or(p.Preset, latestMonth), cmp.Or(p.Compare, "before")
	some := func(x span) bool {
		in := func(s *sheet) bool {
			return slices.ContainsFunc(s.rows, func(r []any) bool { d, ok := s.day(r, p.Role); return ok && x.holds(d) })
		}
		return in(lead) || second != nil && second.has(p.Role) && in(second)
	}
	for _, x := range Presets() {
		q := Period{Preset: x.ID, From: p.From, To: p.To}
		r := Range{ID: x.ID, Name: lang.T(x.Name)}
		if w, ok := q.window(k.today, b.latest); ok {
			r.Days, r.From, r.To, r.None = w.String(), iso(w.from), iso(w.to), !some(w)
		} else if x.ID == "all" {
			all := span{first, last}
			r.Days, r.From, r.To = all.String(), out.First, out.Last
		}
		out.Periods = append(out.Periods, r)
	}
	now, cut := p.window(k.today, b.latest)
	if cut {
		out.From, out.To = iso(now.from), iso(now.to)
	} else {
		out.From, out.To = out.First, out.Last
	}
	until := now.to
	if last.Before(until) && !last.Before(now.from) {
		until = last
	}
	for _, c := range [][2]string{{"before", lang.T("Kỳ liền trước")}, {"year", lang.T("Cùng kỳ năm trước")}} {
		r := Range{ID: c[0], Name: c[1], None: true}
		if then, ok := (Period{Preset: p.Preset, Compare: c[0]}).earlier(now, until); ok && cut {
			r.Days, r.From, r.To, r.None = then.String(), iso(then.from), iso(then.to), !some(then)
		} else if second != nil && c[0] == "before" && !cut {
			r.Days, r.None = b.nameOf(second), false
		}
		out.Compares = append(out.Compares, r)
	}
	if lead.has("target") || lead.has("budget") {
		out.Compares = append(out.Compares, Range{ID: ComparePlan, Name: lang.T("Kế hoạch")})
	}
	out.Compares = append(out.Compares, Range{ID: "none", Name: lang.T("Không so")})
	if s := b.sheets[b.lead]; len(s.rows) == 0 {
		out.Empty, out.Nearest = true, s.nearest(p.Role, now)
	}
	return out
}

func iso(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.Format(time.DateOnly)
}

// nearest lists the months closest to a period that have rows.
func (s *sheet) nearest(role string, to span) (out []Range) {
	months := map[time.Time]bool{}
	for _, r := range s.all {
		if d, ok := s.day(r, role); ok {
			months[date(d.Year(), d.Month(), 1)] = true
		}
	}
	var list []time.Time
	for m := range months {
		list = append(list, m)
	}
	away := func(m time.Time) float64 {
		if m.Before(to.from) {
			return to.from.Sub(m).Hours()
		}
		return m.Sub(to.from).Hours()
	}
	slices.SortFunc(list, func(a, b time.Time) int { return cmp.Or(cmp.Compare(away(a), away(b)), a.Compare(b)) })
	for _, m := range list[:min(len(list), mostNearest)] {
		w := calendar("month", m)
		out = append(out, Range{Name: spanName("month", w), Days: w.String(), From: iso(w.from), To: iso(w.to)})
	}
	return out
}

// notToFilter are roles whose values name one row each, or say nothing about a group.
var notToFilter = []string{"order", "doc", "note", "task", "currency", "weekday"}

func (k *Book) dimensions(t Template) (out []Dimension) {
	if len(t.Tables) == 0 || k.sheets[t.Tables[0].ID] == nil {
		return nil
	}
	s := k.sheets[t.Tables[0].ID]
	offered := t.Filters
	if len(offered) == 0 {
		for _, r := range roles().Roles {
			offered = append(offered, r.ID)
		}
		offered = append(offered, k.own...)
	}
	for _, role := range offered {
		if _, derived := s.from[role]; !s.has(role) || derived || slices.Contains(notToFilter, role) || !words(s.kinds[role]) {
			continue
		}
		if values := s.values(role); len(values) >= 2 && len(values) <= mostValues && len(values)*5 <= len(s.rows)*4 {
			out = append(out, Dimension{role, s.names[role], values})
		}
	}
	return out
}

func words(kind string) bool { return kind == isText || kind == isCode || kind == isStatus }

// values lists the different texts of a column, the most frequent first. It gives up when there are too many.
func (s *sheet) values(role string) []string {
	at, seen := s.cols[role], map[string]int{}
	name := map[string]string{}
	for _, r := range s.rows {
		label := textOf(r[at])
		if label == "" {
			continue
		}
		key := strings.ToLower(label)
		if seen[key]++; name[key] == "" {
			name[key] = label
		}
		if len(seen) > mostValues {
			return nil
		}
	}
	out := byCount(seen)
	for i, key := range out {
		out[i] = name[key]
	}
	return out
}

// Missing names the columns a block would need and the tables do not have. It is empty when the block can be made.
func (k *Book) Missing(t Template, step Step) string {
	if step.ByModel() || step.Kind == KindSignatures || len(t.Tables) == 0 {
		return ""
	}
	id := cmp.Or(step.Table, t.Tables[0].ID)
	s := k.sheets[id]
	if s == nil {
		for _, x := range t.Tables {
			if x.ID == id {
				return x.Name
			}
		}
	}
	if _, ok := s.first(step.By); !ok && len(step.By) > 0 {
		return step.By.Names()
	}
	if _, ok := s.first(step.Watch); !ok && len(step.Watch) > 0 {
		return List(step.Watch).Names()
	}
	if lacks := s.lacksFor(step.Where); lacks != "" {
		return lacks
	}
	first := ""
	for _, m := range step.measures() {
		if m.Metric == "" && len(m.Of) == 0 && m.Role == "" && m.Op == "" {
			continue
		}
		f := metrics().formula(m)
		lacks := ""
		if m.Metric == "" && m.Role != "" && len(m.Of) == 0 && !s.has(strings.TrimSuffix(m.Role, "?")) && !strings.HasSuffix(m.Role, "?") {
			lacks = NameOf(m.Role)
		}
		for _, r := range f.needs {
			if !s.has(r) && lacks == "" {
				lacks = NameOf(r)
			}
		}
		for _, x := range f.Of {
			if r, _, optional := term(x); !optional && !s.has(r) && lacks == "" {
				lacks = NameOf(r)
			}
		}
		if lacks == "" {
			lacks = s.lacksFor(f.Where)
		}
		if lacks == "" {
			return ""
		}
		first = cmp.Or(first, lacks)
	}
	return first
}

func (s *sheet) lacksFor(where string) string {
	for _, group := range reads(where) {
		if !slices.ContainsFunc(group, func(r string) bool { return s.has(r) }) {
			return List(group).Names()
		}
	}
	return ""
}

// Name is what the column of a role is called in the first table.
func (k *Book) Name(t Template, role string) string {
	if s := k.sheetOf(t, ""); s != nil && s.has(role) {
		return s.names[role]
	}
	return NameOf(role)
}

// Has says whether the first table has a column for a role.
func (k *Book) Has(t Template, role string) bool {
	return len(t.Tables) > 0 && k.sheets[t.Tables[0].ID] != nil && k.sheets[t.Tables[0].ID].has(role)
}

// Can says whether a measure can be computed from the first table.
func (k *Book) Can(t Template, m Measure) bool {
	if len(t.Tables) == 0 || k.sheets[t.Tables[0].ID] == nil {
		return false
	}
	return k.sheets[t.Tables[0].ID].fresh().ready(metrics().formula(m))
}

// Largest lists the largest values of a role in the period and under the filters, by the first figure that adds up, or by the number of rows.
func (k *Book) Largest(t Template, in Input, role string) []string {
	b := k.builder(t, in)
	s := b.sheet("")
	if s == nil || !s.has(role) {
		return nil
	}
	f := metrics().formula(Measure{Op: "count"})
	for _, step := range t.Blocks {
		if step.Kind == KindFigures && step.Table == "" && len(step.Figures) > 0 {
			if x := metrics().formula(step.Figures[0]); x.adds() && s.ready(x) {
				f = x
			}
			break
		}
	}
	var out []string
	for _, g := range s.ranked(s.byText(s.rows, role), f, 0) {
		if g.label != nameless() {
			out = append(out, g.label)
		}
	}
	return out
}

// Before lists periods as long as the one of a report that lie in front of it and have rows, the latest first.
func (k *Book) Before(t Template, in Input, most int) (out []Range) {
	b := k.builder(t, in)
	lead := k.sheets[b.lead]
	p := in.Period
	if t.Period != nil {
		p = p.or(*t.Period)
	}
	role, unit := cmp.Or(p.Role, "day"), unitOf(cmp.Or(p.Preset, latestMonth))
	now, cut := p.window(k.today, b.latest)
	if lead == nil || unit == "" || !cut {
		return nil
	}
	first, _, _ := spanOf(lead, lead.rows, role)
	for at := calendar(unit, now.from.AddDate(0, 0, -1)); len(out) < most && !at.to.Before(first); at = calendar(unit, at.from.AddDate(0, 0, -1)) {
		if slices.ContainsFunc(lead.rows, func(r []any) bool { d, ok := lead.day(r, role); return ok && at.holds(d) }) {
			out = append(out, Range{Unit: unit, Name: spanName(unit, at), Days: at.String(), From: iso(at.from), To: iso(at.to)})
		}
	}
	return out
}

// spanName is a short name for a calendar period: "Tháng 11/2026", "Nov 2026".
func spanName(unit string, s span) string {
	switch unit {
	case "month":
		if lang.IsEnglish() {
			return lang.Month(s.from)
		}
		return "Tháng " + strings.TrimPrefix(monthName(s.from), "tháng ")
	case "quarter":
		return lang.T("Quý %d/%d", quarterOf(s.from), s.from.Year())
	case "year":
		return lang.T("Năm %d", s.from.Year())
	}
	return s.String()
}
