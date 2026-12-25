package report

import (
	"cmp"
	"math"
	"slices"
	"strings"
	"unicode"

	"localai/internal/lang"
)

// The forms beside plain charts: two panels, a waterfall, classes and small lines in a table, and what changed most.

const (
	mostInRing = 5
	mostDays   = 42 // six weeks
	mostTiles  = 15
	mostShared = 6
	maxSteps   = 10
	rowMonths  = 6
	history    = 12 // weeks or months
)

// Small is small for the texts around a report.
func Small(name string) string { return small(name) }

// small writes a name inside a sentence: "Doanh thu" reads "doanh thu", and "NV" stays. In English "Sales Rep" stays too.
func small(name string) string {
	r := []rune(name)
	if lang.IsEnglish() && len(r) > 1 && slices.ContainsFunc(r[1:], unicode.IsUpper) {
		return name
	}
	if len(r) > 1 && unicode.IsLower(r[1]) {
		r[0] = unicode.ToLower(r[0])
	}
	return string(r)
}

// whole says whether groups are the parts of a whole that a strip can show: few, none below zero, and adding up.
func (s *sheet) whole(groups []group, f formula) bool {
	if len(groups) < 2 || len(groups) > mostShared || !f.adds() || f.Unit == "%" {
		return false
	}
	return !slices.ContainsFunc(groups, func(g group) bool { v, _ := s.value(g.rows, f); return v < 0 })
}

// history returns the sheet with the rows of the last weeks or months up to the end of the period.
func (s *sheet) history(role, unit string) *sheet {
	first, last, ok := spanOf(s, s.all, role)
	if !ok {
		return s
	}
	if s.within != (span{}) && s.within.to.Before(last) {
		last = s.within.to
	}
	if _, known := grainOf[unit]; !known {
		unit = "month"
	}
	g := grainOf[unit]
	from := g.start(last)
	for range history - 1 {
		from = g.start(from.AddDate(0, 0, -1))
	}
	if start := g.start(first); start.After(from) {
		from = start
	}
	out := *s
	out.memory, out.within, out.rows = newMemory(nil), span{from, last}, nil
	for _, r := range s.all {
		if d, ok := s.day(r, role); ok && out.within.holds(d) {
			out.rows = append(out.rows, r)
		}
	}
	out.days = days(from, last)
	return &out
}

// lastUntil says that the last week or month of a chart is not over.
func (s *sheet) lastUntil(unit string) string {
	g, ok := grainOf[unit]
	if !ok || s.within == (span{}) || !g.next(s.within.to).After(s.within.to) {
		return ""
	}
	if end := g.next(g.start(s.within.to)).AddDate(0, 0, -1); !s.within.to.Before(end) {
		return ""
	}
	day := lang.ShortDay(s.within.to)
	switch unit {
	case "week":
		return lang.T("Tuần cuối mới có dữ liệu đến ngày %s.", day)
	case "month":
		return lang.T("Tháng cuối mới có dữ liệu đến ngày %s.", day)
	}
	return lang.T(" cuối mới có dữ liệu đến ngày %s.", day)
}

// panels draws two measures of different units over the same time. With only one of them it is a chart.
func (b *builder) panels(s *sheet, step Step, by string, rows [][]any) (Block, bool) {
	var both []formula
	for _, m := range step.Series {
		if f := metrics().formula(m); s.ready(f) && !f.two() {
			both = append(both, f)
		}
	}
	if len(both) == 0 || s.kinds[by] != isDate {
		return Block{}, false
	}
	unit := cmp.Or(step.Grain, "month")
	groups := s.byTime(rows, by, unit)
	for _, finer := range []string{"quarter", "month", "week", "day"} { // one point is no course
		if len(groups) < 2 {
			unit, groups = finer, s.byTime(rows, by, finer)
		}
	}
	if len(groups) < 2 {
		return Block{}, false
	}
	b.shown = append(b.shown, both...)
	note := s.lastUntil(unit)
	out := Block{Note: note, Open: note != ""}
	for _, g := range groups {
		out.Labels = append(out.Labels, g.label)
	}
	for i, f := range both {
		form := "column"
		if i > 0 || f.Unit == "%" {
			form = "line"
		}
		out.Series = append(out.Series, Series{Name: f.Label, Values: s.points(groups, f, false, true), Unit: s.unit(f.Unit), Form: form})
	}
	if len(both) == 1 {
		out.Kind, out.Form, out.Unit = KindChart, out.Series[0].Form, out.Series[0].Unit
		out.Title = both[0].Label
	}
	return out, true
}

// waterfall goes from one amount to another. What the steps leave unexplained is a step of its own, so that the picture always adds up.
func (b *builder) waterfall(s *sheet, step Step, by string, rows [][]any, m Measure) (Block, bool) {
	if len(step.Steps) == 0 {
		return b.changes(s, step, by, rows, m)
	}
	var out Block
	at, open := 0.0, false
	for _, x := range step.Steps {
		f := metrics().formula(x.Measure)
		if !s.ready(f) || x.Taken && !s.skip["discount"] {
			continue
		}
		b.shown = append(b.shown, f)
		if out.Unit == "" {
			out.Unit = s.unit(f.Unit)
		}
		v, _ := s.value(rows, f)
		if x.Total {
			if len(out.Parts) > 0 && open && !near(at, v) {
				out.Parts = append(out.Parts, change(lang.T("Khác"), v-at, f.good == "none"))
			}
			out.Parts, at, open = append(out.Parts, Part{Label: f.Label, Value: N(v), Total: true}), v, true
			continue
		}
		parts := []group{{f.Label, rows}}
		if role, ok := s.first(x.By); ok {
			parts = s.ranked(s.byText(s.chosen(rows, f), role), f, cmp.Or(step.Top, 5))
		}
		for _, g := range parts {
			v, _ := s.value(g.rows, f)
			if x.Down {
				v = -v
			}
			if v != 0 {
				out.Parts, at = append(out.Parts, change(g.label, v, false)), at+v
			}
		}
	}
	return out, len(out.Parts) > 2
}

func change(label string, v float64, neutral bool) Part {
	p := Part{Label: label, Value: N(v), Tone: Good}
	if v < 0 {
		p.Tone = Bad
	}
	if neutral {
		p.Tone = Neutral
	}
	return p
}

// changes goes from the period before to this one, group by group.
func (b *builder) changes(s *sheet, step Step, by string, rows [][]any, m Measure) (Block, bool) {
	f, before := metrics().formula(m), b.earlier[s.id]
	if by == "" || before == nil || !s.ready(f) || !before.ready(f) || !f.adds() {
		return Block{}, false
	}
	b.shown = append(b.shown, f)
	old := before.meeting(before.filter(before.rows, step.Where), step.Filter)
	diff, names := map[string]float64{}, map[string]string{}
	var order []string
	for i, groups := range [][]group{before.byText(old, by), s.byText(rows, by)} {
		for _, g := range groups {
			key := strings.ToLower(g.label)
			if names[key] == "" {
				names[key], order = g.label, append(order, key)
			}
			v, _ := []*sheet{before, s}[i].value(g.rows, f)
			diff[key] += v * float64(2*i-1)
		}
	}
	slices.SortStableFunc(order, func(x, y string) int { return cmp.Compare(math.Abs(diff[y]), math.Abs(diff[x])) })
	from, _ := before.value(old, f)
	to, _ := s.value(rows, f)
	out := Block{Unit: s.unit(f.Unit), Parts: []Part{{Label: cmp.Or(b.compare, lang.T("Kỳ trước")), Value: N(from), Total: true}}}
	top, rest := cmp.Or(step.Top, 6), 0.0
	for i, key := range order {
		if i >= min(top, maxSteps-3) && len(order) > top+1 {
			rest += diff[key]
			continue
		}
		if diff[key] != 0 {
			p := change(names[key], diff[key], f.good == "none")
			if f.UpIsBad && p.Tone != Neutral {
				p.Tone = map[string]string{Good: Bad, Bad: Good}[p.Tone]
			}
			out.Parts = append(out.Parts, p)
		}
	}
	if !near(rest, 0) {
		out.Parts = append(out.Parts, change(lang.T("Các mục khác"), rest, true))
	}
	out.Parts = append(out.Parts, Part{Label: cmp.Or(b.period, lang.T("Kỳ này")), Value: N(to), Total: true})
	return out, len(out.Parts) > 2
}

type class struct {
	name  string
	sofar float64
}

// classes sorts groups into A, which makes the first 80 percent, B with the next 15, and C.
func (s *sheet) classes(groups []group, f formula) map[string]class {
	groups = s.ranked(slices.Clone(groups), f, 0)
	whole := 0.0
	for _, g := range groups {
		v, _ := s.value(g.rows, f)
		if v < 0 {
			return nil
		}
		whole += v
	}
	if whole <= 0 {
		return nil
	}
	out, sofar := map[string]class{}, 0.0
	for _, g := range groups {
		c := class{name: "C"}
		if sofar < 80 {
			c.name = "A"
		} else if sofar < 95 {
			c.name = "B"
		}
		v, _ := s.value(g.rows, f)
		sofar += v / whole * 100
		c.sofar = min(sofar, 100)
		out[g.label] = c
	}
	return out
}

// rowTrends gives each row a small line of the last months. A sum is shown per day, so that a month that is not over does not look like a fall.
func (s *sheet) rowTrends(out *Block, by string, f formula) {
	first, last, ok := spanOf(s, s.all, "day")
	if !ok || !s.has("day") || f.two() || f.Op == "distinct_new" {
		return
	}
	if s.within != (span{}) && s.within.to.Before(last) {
		last = s.within.to
	}
	from := date(last.Year(), last.Month(), 1).AddDate(0, 1-rowMonths, 0)
	if start := date(first.Year(), first.Month(), 1); start.After(from) {
		from = start
	}
	months := (last.Year()-from.Year())*12 + int(last.Month()-from.Month()) + 1
	if months < 3 {
		return
	}
	quiet := *s
	quiet.memory = newMemory(nil)
	rows := map[string][][][]any{}
	for _, r := range s.all {
		d, ok := s.day(r, "day")
		if !ok || d.Before(from) || d.After(last) {
			continue
		}
		key := strings.ToLower(cmp.Or(s.text(r, by), nameless()))
		if rows[key] == nil {
			rows[key] = make([][][]any, months)
		}
		i := (d.Year()-from.Year())*12 + int(d.Month()-from.Month())
		rows[key][i] = append(rows[key][i], r)
	}
	out.TrendOf = lang.T("%d tháng qua", months)
	for _, r := range out.Rows {
		label, _ := r[0].(string)
		var line []Num
		for i, list := range rows[strings.ToLower(label)] {
			v, ok := quiet.value(list, f)
			if f.adds() {
				month := span{from.AddDate(0, i, 0), from.AddDate(0, i+1, -1)}
				if month.to.After(last) {
					month.to = last
				}
				if first.After(month.from) {
					month.from = first
				}
				v, ok = v/days(month.from, month.to), true
			}
			line = append(line, Num{V: v, OK: ok})
		}
		out.Trends = append(out.Trends, line)
	}
}

// watch names what rose and fell most against the period before, for each of a few roles.
func (b *builder) watch(s *sheet, step Step, rows [][]any, m Measure) (Block, bool) {
	f, before := metrics().formula(m), b.earlier[s.id]
	if before == nil || !s.ready(f) || !before.ready(f) || !f.adds() {
		return Block{}, false
	}
	b.shown = append(b.shown, f)
	out := Block{Kind: KindPoints}
	for _, role := range step.Watch {
		if !s.has(role) || !before.has(role) {
			continue
		}
		old := map[string]float64{}
		for _, g := range before.byText(before.filter(before.rows, step.Where), role) {
			old[strings.ToLower(g.label)], _ = before.value(g.rows, f)
		}
		type moved struct {
			name string
			by   float64 // percent
			from float64
			to   float64
		}
		var list []moved
		for _, g := range s.byText(rows, role) {
			if v, _ := s.value(g.rows, f); old[strings.ToLower(g.label)] > 0 && g.label != nameless() {
				was := old[strings.ToLower(g.label)]
				list = append(list, moved{g.label, (v/was - 1) * 100, was, v})
			}
		}
		if len(list) < 2 {
			continue
		}
		slices.SortStableFunc(list, func(x, y moved) int { return cmp.Compare(x.by, y.by) })
		fall, rise := Warn, Good
		if f.UpIsBad {
			fall, rise = Good, Warn
		} else if f.good == "none" {
			fall, rise = Neutral, Neutral
		}
		if x := list[0]; x.by < -2 {
			out.Items = append(out.Items, Item{Text: changed(x.name+": "+small(f.Label), x.by, x.from, x.to, s.unit(f.Unit)), Tone: fall})
		}
		if x := list[len(list)-1]; x.by > 2 {
			out.Items = append(out.Items, Item{Text: changed(x.name+": "+small(f.Label), x.by, x.from, x.to, s.unit(f.Unit)), Tone: rise})
		}
	}
	return out, len(out.Items) > 0
}

// changed says how a number moved, in words that stay clear for very large changes and for what falls below zero.
func changed(what string, by, from, to float64, unit string) string {
	switch {
	case by <= -100:
		return lang.T("%s giảm từ %s xuống %s", what, Short(from, unit), Short(to, unit))
	case by < 0:
		return lang.T("%s thấp hơn kỳ trước %s%%", what, Plain(-by, 1))
	case by >= 100:
		return lang.T("%s tăng từ %s lên %s", what, Short(from, unit), Short(to, unit))
	}
	return lang.T("%s cao hơn kỳ trước %s%%", what, Plain(by, 1))
}
