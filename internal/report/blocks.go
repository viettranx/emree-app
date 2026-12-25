package report

import (
	"cmp"
	"math"
	"slices"
	"strings"
	"time"

	"localai/internal/flow"
	"localai/internal/lang"
)

// block makes one block. The conditions of the step choose its rows; those of a metric belong to the metric.
func (b *builder) block(step Step) (Block, bool) {
	if step.ByModel() || step.Kind == KindSignatures {
		return b.written(step)
	}
	if step.Kind == KindFigures {
		return b.figures(step), true
	}
	s := b.sheet(step.Table)
	if s == nil || !s.can(step.Where) || slices.ContainsFunc(step.Filter, func(c flow.Condition) bool { return !s.has(c.Field) }) {
		return Block{}, false
	}
	by, grouped := s.first(step.By)
	if len(step.By) > 0 && !grouped {
		return Block{}, false
	}
	s = s.by(by)
	split, _ := s.first(step.Split)
	if split != "" {
		s = s.by(split)
	}
	if step.History && s.kinds[by] == isDate {
		s = s.history(by, step.Grain)
	}
	rows := s.meeting(s.filter(s.rows, step.Where), step.Filter)
	m := step.Measure
	m.Where, m.Filter = "", nil // the rows are chosen already
	switch step.Kind {
	case KindChart:
		return b.chart(s, step, by, split, rows, m)
	case KindPanels:
		return b.panels(s, step, by, rows)
	case KindWaterfall:
		return b.waterfall(s, step, by, rows, m)
	case KindWatch:
		return b.watch(s, step, rows, m)
	case KindShare:
		return b.share(s, step, by, rows, m)
	case KindAgeing:
		return b.ageing(s, step, rows, m)
	case KindProgress:
		return b.progress(s, step, by, rows, m)
	case KindTable:
		if grouped {
			return b.groupTable(s, step, by, rows)
		}
		return b.rowTable(s, step, rows)
	case KindTasks, KindTimeline:
		return b.items(s, step, by, rows)
	}
	return Block{}, false
}

func (b *builder) figures(step Step) Block {
	out := Block{Compare: b.compare}
	for _, m := range step.Figures {
		id := cmp.Or(m.Table, step.Table)
		if id == "" && len(b.t.Tables) > 0 {
			id = b.t.Tables[0].ID
		}
		f, s := metrics().formula(m), b.sheets[id]
		if s == nil || !s.ready(f) {
			continue
		}
		v, ok := s.value(s.rows, f)
		if !ok {
			continue
		}
		b.shown = append(b.shown, f)
		whole := func(v float64) float64 { return v }
		if f.Days { // the average of a day makes a part of a day that nobody can use
			whole = math.Round
		}
		// Nobody said whether more of a column of the person's own is good news.
		unknown := f.id == "" && !f.UpIsBad
		figure := Figure{Label: f.Label, Value: N(whole(v)), Unit: s.unit(f.Unit), UpIsBad: f.UpIsBad, Neutral: f.good == "none" || unknown}
		if before := b.earlier[id]; f.Compare == "before" && before != nil && before.ready(f) {
			if p, ok := before.value(before.rows, f); ok {
				figure.Previous = N(whole(p))
				b.report.Head.Compare = cmp.Or(b.compare, lang.T("kỳ trước"))
			}
		}
		if plan := metrics().formula(Measure{Metric: planOf[f.id]}); b.in.Period.Compare == ComparePlan && s.ready(plan) {
			if p, ok := s.value(s.rows, plan); ok && p > 0 {
				figure.Previous, figure.Neutral = N(p), figure.Neutral || f.id == "bud.actual"
				b.report.Head.Compare, out.Compare = planWord(), planWord()
			}
		}
		if f.Trend {
			figure.Trend, figure.Hint = s.trend(f)
		}
		out.Figures = append(out.Figures, figure)
	}
	return out
}

// planWord stands where the name of the earlier period stands otherwise.
func planWord() string { return lang.T("kế hoạch") }

// planOf is the metric that holds the plan of another one.
var planOf = map[string]string{"sales.revenue": "sales.target", "bud.actual": "bud.plan"}

const trendMonths = 12

// trend computes a formula for each of the last months of the whole table, up to the end of the period. It needs three months to be a line.
func (s *sheet) trend(f formula) ([]Num, string) {
	if !s.has("day") || f.two() || f.Op == "distinct_new" {
		return nil, ""
	}
	first, last, ok := spanOf(s, s.all, "day")
	if !ok {
		return nil, ""
	}
	if s.within != (span{}) && s.within.to.Before(last) {
		last = s.within.to
	}
	months := map[time.Time][][]any{}
	for _, r := range s.all {
		if d, ok := s.day(r, "day"); ok && !d.After(last) {
			start := date(d.Year(), d.Month(), 1)
			months[start] = append(months[start], r)
		}
	}
	quiet := *s // the notes are about the period, and these rows are mostly outside of it
	quiet.memory = newMemory(nil)
	from := date(last.Year(), last.Month(), 1).AddDate(0, 1-trendMonths, 0)
	if start := date(first.Year(), first.Month(), 1); start.After(from) {
		from = start
	}
	var out []Num
	filled := 0
	for t := from; !t.After(last); t = t.AddDate(0, 1, 0) {
		n := Num{}
		if rows := months[t]; len(rows) > 0 {
			if n.V, n.OK = quiet.value(rows, f); n.OK {
				filled++
			}
		}
		out = append(out, n)
	}
	if filled < 3 {
		return nil, ""
	}
	if s.lastUntil("month") != "" && filled > 3 { // a month that is not over would look like a fall
		return out[:len(out)-1], lang.T("%d tháng trước", len(out)-1)
	}
	return out, lang.T("%d tháng qua", len(out))
}

const splitInto = maxSeries - 1

const mostStacked = 24 // columns of a stack

func (b *builder) chart(s *sheet, step Step, by, split string, rows [][]any, m Measure) (Block, bool) {
	var series []formula
	measures := step.Series
	if len(measures) == 0 {
		measures = []Measure{m}
	}
	for _, m := range measures {
		if f := metrics().formula(m); s.ready(f) && !f.two() {
			series = append(series, f)
		}
	}
	if len(series) == 0 || by == "" {
		return Block{}, false
	}
	dated := false
	var groups []group
	unit := step.Grain
	if by == "weekday" || by == "hour" {
		unit = by
	}
	if step.Form == "calendar" {
		unit = "day"
	}
	switch {
	case unit == "hour" && s.has("hour"):
		groups = s.byHour(rows)
	case unit == "weekday" && s.has("day"):
		groups = s.byWeekday(rows, "day")
	case s.kinds[by] == isDate:
		dated, groups = true, s.byTime(rows, by, unit)
		if step.Form == "calendar" && len(groups) > mostDays { // more than a month and its edges
			step.Form, groups = "column", s.byTime(rows, by, step.Grain)
		}
		for _, coarser := range []string{"week", "month", "quarter"} { // a stack needs room for its columns
			if step.Form == "stack" && len(groups) > mostStacked {
				groups = s.byTime(rows, by, coarser)
			}
		}
	default:
		groups = s.byText(rows, by)
		if step.Form == "" && split == "" && len(series) == 1 && s.whole(groups, series[0]) {
			step.Form = "donut"
			return b.share(s, step, by, rows, m)
		}
		groups = s.ranked(groups, series[0], step.Top)
	}
	b.shown = append(b.shown, series...)
	out := Block{Form: step.Form, Unit: s.unit(cmp.Or(step.Unit, series[0].Unit))}
	if !dated && unit != "hour" && unit != "weekday" {
		if out.Role = by; out.Form == "" {
			out.Form = "bar"
		}
	}
	for _, g := range groups {
		out.Labels = append(out.Labels, g.label)
	}
	if step.Form == "calendar" {
		first, _, _ := spanOf(s, rows, by)
		if by == "day" && s.within != (span{}) {
			first = s.within.from
		}
		out.First = iso(first)
	}
	if split != "" {
		out.Series, out.Split = s.split(rows, groups, series[0], split), split
	} else {
		for _, f := range series {
			if len(series) == 1 && !dated { // the title of ranked bars says it already
				f.Label = ""
			}
			out.Series = append(out.Series, Series{Name: f.Label, Values: s.points(groups, f, step.Running, dated)})
		}
	}
	if out.Form == "" {
		if out.Form = "column"; len(groups) > mostStacked || out.Unit == "%" || len(out.Series) > 3 {
			out.Form = "line"
		}
		if split != "" && series[0].adds() && len(groups) <= mostStacked {
			out.Form = "stack"
		}
	}
	return out, len(groups) > 0
}

// points computes a formula for each group. A time without rows has no value: that nothing was written down does not mean that nothing was sold.
func (s *sheet) points(groups []group, f formula, running, dated bool) (out []Num) {
	total, latest := 0.0, s.latest
	for _, g := range groups {
		if len(g.rows) == 0 && !running {
			out = append(out, Num{})
			continue
		}
		if dated && f.Latest { // each month ends with the stock of its own last day
			_, s.latest, _ = spanOf(s, g.rows, "day")
		}
		v, ok := s.value(g.rows, f)
		if total += v; running {
			v, ok = total, true
		}
		out = append(out, Num{V: v, OK: ok})
	}
	s.latest = latest
	return out
}

// split computes one series for each of the largest values of a second role, and one for the others together.
func (s *sheet) split(rows [][]any, groups []group, f formula, role string) (out []Series) {
	parts := s.ranked(s.byText(rows, role), f, splitInto)
	part := map[string]int{}
	for i, p := range parts {
		for _, r := range p.rows {
			part[strings.ToLower(s.text(r, role))] = i
		}
		out = append(out, Series{Name: p.label})
	}
	for _, g := range groups {
		of := make([][][]any, len(parts))
		for _, r := range g.rows {
			i := part[strings.ToLower(s.text(r, role))]
			of[i] = append(of[i], r)
		}
		for i := range parts {
			n := Num{}
			if len(g.rows) > 0 {
				n.V, n.OK = s.value(of[i], f)
			}
			out[i].Values = append(out[i].Values, n)
		}
	}
	return out
}

func (b *builder) share(s *sheet, step Step, by string, rows [][]any, m Measure) (Block, bool) {
	f := b.formula(m)
	if by == "" || !s.ready(f) || !f.adds() {
		return Block{}, false
	}
	out := Block{Kind: KindShare, Unit: s.unit(f.Unit), Role: by}
	if step.Form == "donut" { // more parts than five cannot be told apart in a ring
		out.Form, step.Top = "donut", mostInRing-1
	}
	colour := ""
	if step.Form == "tree" {
		out.Form = "tree"
		step.Top = cmp.Or(step.Top, mostTiles)
		colour, _ = s.first(step.Split)
	}
	for _, g := range s.ranked(s.byText(rows, by), f, step.Top) {
		v, _ := s.value(g.rows, f)
		p := Part{Label: g.label, Value: N(v), Count: len(g.rows)}
		if colour != "" && len(g.rows) > 0 { // a part that lies in several groups has the colour of none
			first := s.text(g.rows[0], colour)
			if !slices.ContainsFunc(g.rows, func(r []any) bool { return s.text(r, colour) != first }) {
				p.Group = first
			}
		}
		out.Parts = append(out.Parts, p)
	}
	return out, true
}

var usualEdges = []int{30, 60, 90}

func (b *builder) ageing(s *sheet, step Step, rows [][]any, m Measure) (Block, bool) {
	f := b.formula(m)
	if !s.ready(f) || !s.has("due") || s.today.IsZero() {
		return Block{}, false
	}
	edges := step.Edges
	if len(edges) == 0 {
		edges = usualEdges
	}
	parts := []Part{{Label: lang.T("Chưa đến hạn"), Tone: Neutral}}
	from := 1
	for _, e := range edges {
		parts = append(parts, Part{Label: lang.T("Quá hạn %d–%d ngày", from, e)})
		from = e + 1
	}
	parts = append(parts, Part{Label: lang.T("Quá hạn trên %d ngày", from-1)}, Part{Label: lang.T("Không rõ hạn"), Tone: Warn})
	undated := 0
	for _, r := range rows {
		v, ok := s.measure(r, f.Of, nil)
		if !ok || v <= 0 {
			continue
		}
		i := len(parts) - 1
		if days, dated := s.overdue(r); dated {
			i = 1 + len(edges)
			for k, e := range edges {
				if days <= e {
					i = k + 1
					break
				}
			}
			if days <= 0 {
				i = 0
			}
		} else {
			undated++
		}
		parts[i].Value, parts[i].Count = N(parts[i].Value.V+v), parts[i].Count+1
	}
	f.Where = ""
	s.value(rows, f) // counts the rows whose amount could not be read
	out := Block{Unit: s.unit(f.Unit), Parts: parts}
	if undated > 0 {
		out.Note = lang.T("%d %s không đọc được hạn thanh toán, được xếp vào nhóm “Không rõ hạn”.", undated, lang.Count(undated, "khoản"))
	}
	return out, true
}

func (b *builder) progress(s *sheet, step Step, by string, rows [][]any, m Measure) (Block, bool) {
	if step.Target == nil {
		return Block{}, false
	}
	f, plan := metrics().formula(m), metrics().formula(*step.Target)
	if !s.ready(f) || !s.ready(plan) || f.two() || plan.two() {
		return Block{}, false
	}
	b.shown = append(b.shown, f, plan)
	groups := []group{{label: f.Label, rows: rows}}
	if by != "" {
		groups = s.ranked(s.byText(rows, by), plan, step.Top)
	}
	out := Block{Unit: s.unit(f.Unit), Role: by}
	for _, g := range groups {
		v, _ := s.value(g.rows, f)
		p := Part{Label: g.label, Value: N(v)}
		if t, _ := s.value(g.rows, plan); t > 0 {
			if p.Target = N(t); v > t && f.good != "up" {
				p.Tone = Bad // more spent than planned
			}
		}
		out.Parts = append(out.Parts, p)
	}
	return out, true
}
