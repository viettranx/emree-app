package report

import (
	"fmt"
	"slices"
	"strconv"
	"time"

	"localai/internal/lang"
)

// Period says which part of the tables a report is about, and what it is compared with.
type Period struct {
	Role    string `json:"role,omitempty"`   // the day rows are cut by; "day" when empty
	Preset  string `json:"preset,omitempty"` // one of Presets
	From    string `json:"from,omitempty"`   // custom: 2026-12-01
	To      string `json:"to,omitempty"`
	Compare string `json:"compare,omitempty"` // before, year or none
}

// Preset is a period a person can choose.
type Preset struct{ ID, Name string }

const latestMonth = "latest_month"

// ComparePlan sets figures against the plan in the table instead of an earlier period.
const ComparePlan = "plan"

// Presets are the periods, in the order they are offered, with their Vietnamese names: whoever shows one looks it up. The first is the usual one: a file made weeks ago must not open as an empty month.
func Presets() []Preset {
	return []Preset{{latestMonth, "Tháng gần nhất có dữ liệu"}, {"today", "Hôm nay"}, {"yesterday", "Hôm qua"}, {"last_7", "7 ngày qua"}, {"last_30", "30 ngày qua"},
		{"this_week", "Tuần này"}, {"last_week", "Tuần trước"}, {"this_month", "Tháng này"}, {"last_month", "Tháng trước"}, {"this_quarter", "Quý này"}, {"last_quarter", "Quý trước"},
		{"this_year", "Năm nay"}, {"last_year", "Năm trước"}, {"custom", "Từ ngày đến ngày"}, {"all", "Toàn bộ"}}
}

func (p Period) valid() error {
	known := p.Preset == "" || slices.ContainsFunc(Presets(), func(x Preset) bool { return x.ID == p.Preset })
	if !known || !slices.Contains([]string{"", "before", "year", ComparePlan, "none"}, p.Compare) {
		return fmt.Errorf("unknown period %q or comparison %q", p.Preset, p.Compare)
	}
	if p.Role != "" && kindOf(p.Role) != isDate {
		return fmt.Errorf("the period is cut by %q, which is no day", p.Role)
	}
	return nil
}

// Valid says whether a period and a comparison are known.
func (p Period) Valid() error { return p.valid() }

// or fills what is empty from another period.
func (p Period) or(q Period) Period {
	if p.Role == "" {
		p.Role = q.Role
	}
	if p.Preset == "" {
		p.Preset, p.From, p.To = q.Preset, q.From, q.To
	}
	if p.Compare == "" {
		p.Compare = q.Compare
	}
	return p
}

// span is the days from one to another, both among them.
type span struct{ from, to time.Time }

func (p span) holds(d time.Time) bool { return !d.Before(p.from) && !d.After(p.to) }

// String writes 01–24/12/2026 or 1–24 Dec 2026, or both days in full when they are in different months.
func (p span) String() string {
	switch {
	case p.from.Equal(p.to):
		return lang.Day(p.from)
	case p.from.Year() == p.to.Year() && p.from.Month() == p.to.Month():
		first := "02"
		if lang.IsEnglish() {
			first = "2"
		}
		return p.from.Format(first) + "–" + lang.Day(p.to)
	}
	return lang.Day(p.from) + " – " + lang.Day(p.to)
}

// calendar returns the week, month, quarter or year around a day.
func calendar(unit string, d time.Time) span {
	g := grainOf[unit]
	from := g.start(d)
	return span{from, g.next(from).AddDate(0, 0, -1)}
}

// unitOf is the calendar unit of a preset. The others are a number of days.
func unitOf(preset string) string {
	switch preset {
	case "this_week", "last_week":
		return "week"
	case latestMonth, "this_month", "last_month":
		return "month"
	case "this_quarter", "last_quarter":
		return "quarter"
	case "this_year", "last_year":
		return "year"
	}
	return ""
}

// window returns the days of a preset. Today is given by the caller, latest is the last day with rows.
func (p Period) window(today, latest time.Time) (span, bool) {
	switch p.Preset {
	case latestMonth, "":
		return calendar("month", latest), true
	case "custom":
		from, okFrom := dayOf(p.From)
		to, okTo := dayOf(p.To)
		if !okTo {
			to = latest
		}
		return span{from, to}, okFrom && !to.Before(from)
	case "all":
		return span{}, false
	}
	if today.IsZero() {
		return span{}, false
	}
	back := func(n int) time.Time { return today.AddDate(0, 0, -n) }
	switch p.Preset {
	case "today":
		return span{today, today}, true
	case "yesterday":
		return span{back(1), back(1)}, true
	case "last_7":
		return span{back(6), today}, true
	case "last_30":
		return span{back(29), today}, true
	case "this_week", "this_month", "this_quarter", "this_year":
		return calendar(unitOf(p.Preset), today), true
	case "last_week", "last_month", "last_quarter", "last_year":
		unit := unitOf(p.Preset)
		return calendar(unit, calendar(unit, today).from.AddDate(0, 0, -1)), true
	}
	return span{}, false
}

// earlier returns what a period is compared with. Until is the last day with rows: a period that is not over is compared with the same days of the other one.
func (p Period) earlier(now span, until time.Time) (span, bool) {
	if p.Compare == "none" || p.Compare == ComparePlan {
		return span{}, false
	}
	partial := until.Before(now.to)
	if p.Compare == "year" {
		to := now.to
		if partial {
			to = until
		}
		out := span{yearBack(now.from), yearBack(to)}
		if end := calendar("month", to).to; to.Equal(end) { // the end of February
			out.to = calendar("month", out.to).to
		}
		return out, true
	}
	unit := unitOf(p.Preset)
	if p.Preset == "" {
		unit = "month"
	}
	last := now.from.AddDate(0, 0, -1)
	out := span{last.AddDate(0, 0, 1-int(days(now.from, now.to))), last}
	if unit != "" {
		out = calendar(unit, last)
	}
	if partial {
		to := out.from.AddDate(0, 0, int(days(now.from, until))-1)
		if unit == "year" {
			to = yearBack(until)
		}
		if to.Before(out.to) {
			out.to = to
		}
	}
	return out, true
}

func yearBack(t time.Time) time.Time {
	if t.Month() == time.February && t.Day() == 29 {
		t = t.AddDate(0, 0, -1)
	}
	return t.AddDate(-1, 0, 0)
}

// cut returns the sheet with the rows of a period alone. What is remembered begins anew.
func (s *sheet) cut(role string, p span) *sheet {
	out := *s
	out.memory, out.rows, out.within = newMemory(nil), nil, p
	for _, r := range s.rows {
		if d, ok := s.day(r, role); ok && p.holds(d) {
			out.rows = append(out.rows, r)
		}
	}
	out.settle()
	return &out
}

// periods cuts the tables to the period of the report. A second table for the earlier period keeps the first one whole, unless a period was asked for.
func (b *builder) periods() {
	main := ""
	if len(b.t.Tables) > 0 {
		main = b.t.Tables[0].ID
	}
	second := b.sheets[Earlier]
	p := b.in.Period
	if b.t.Period != nil {
		p = p.or(*b.t.Period)
	}
	if p.Role == "" {
		p.Role = "day"
	}
	whole := b.t.Period == nil && b.in.Period.Preset == "" || second != nil && b.in.Period.Preset == ""
	var lead *sheet // the first table with days that is not a picture of one moment sets the period
	for _, t := range b.t.Tables {
		if s := b.sheets[t.ID]; lead == nil && s != nil && t.ID != Earlier && !t.Snapshot && s.has(p.Role) {
			lead = s
		}
	}
	latest, known := time.Time{}, false
	if lead != nil {
		latest, known = b.latestDay(lead, p)
		b.lead, b.latest = lead.id, latest
	}
	now, ok := span{}, false
	if known && !whole {
		now, ok = p.window(b.today, latest)
	}
	if !ok {
		if second != nil && p.Compare != "none" {
			b.earlier[main], b.compare = second, b.nameOf(second)
		}
		if s := b.sheets[main]; b.period == "" && s != nil {
			if first, last, ok := spanOf(s, s.rows, "day"); ok && !first.Equal(last) {
				b.period = lang.Day(first) + " – " + lang.Day(last)
			}
		}
		return
	}
	_, end, _ := spanOf(lead, lead.rows, p.Role)
	until := now.to
	if end.Before(now.to) && !end.Before(now.from) {
		until = end
	}
	then, compared := p.earlier(now, until)
	shown := span{now.from, until}
	b.now = shown
	for _, t := range b.t.Tables {
		s := b.sheets[t.ID]
		if s == nil || t.ID == Earlier || t.Snapshot {
			continue
		}
		if !s.has(p.Role) {
			if s.id != lead.id {
				s.tell(Notice{Check: "no_days", Outcome: Say, Text: lang.T("«%s» không có cột ngày nên lấy số liệu tại thời điểm xuất tệp.", t.Name)})
			}
			continue
		}
		waiting := s.notices
		cut := s.cut(p.Role, shown)
		cut.notices = append(waiting, cut.notices...)
		undated := 0
		for _, r := range s.rows {
			if _, ok := s.day(r, p.Role); !ok {
				undated++
			}
		}
		if undated > 0 {
			cut.tell(Notice{Check: "rows_without_day", Outcome: Say, Text: lang.T("%s không đọc được ngày nên không được tính vào kỳ báo cáo.", countOf(undated, "dòng"))})
		}
		b.sheets[t.ID] = cut
		if before := s.cut(p.Role, then); compared && len(before.rows) > 0 {
			b.earlier[t.ID] = before
		}
	}
	cut := b.sheets[lead.id]
	b.period = shown.String()
	if b.earlier[lead.id] != nil {
		b.compare, b.then = then.String(), then
	} else if second != nil && p.Compare != "none" {
		if before := second.cut(p.Role, then); compared && second.has(p.Role) && len(before.rows) > 0 {
			b.earlier[main], b.compare, b.then = before, then.String(), then
		} else if b.in.Period.Compare == "" || !second.has(p.Role) { // a comparison the person chose is not made with other days
			b.earlier[main], b.compare = second, b.nameOf(second)
		}
	}
	if len(cut.rows) == 0 {
		cut.tell(Notice{Check: "empty_period", Outcome: Say, Text: lang.T("Không có dòng nào trong kỳ %s. Ngày gần nhất có dữ liệu là %s.", shown, lang.Day(latest))})
	} else if until.Before(now.to) && b.earlier[lead.id] != nil {
		cut.tell(Notice{Check: "unfinished_period", Outcome: Say, Text: unfinished(shown, then) + "."})
	}
}

// nameOf says which days the table for the period before is about, unless the person said it.
func (b *builder) nameOf(second *sheet) string {
	if first, last, ok := spanOf(second, second.rows, "day"); ok && b.in.Compare == "" {
		return span{first, last}.String()
	}
	return b.in.Compare
}

// unfinished says why the period before is not compared in full: "Tháng 12 mới có dữ liệu đến ngày 24, so với 1–24/11".
func unfinished(now, then span) string {
	if m := calendar("month", now.from); now.to.After(m.to) || !m.from.Equal(now.from) || then.from.Month() != then.to.Month() {
		return lang.T("Kỳ này mới có dữ liệu đến ngày %s, so với %s", lang.Day(now.to), then)
	}
	month, day, short, long := "1", "2", "2/1", "2/1/2006"
	if lang.IsEnglish() {
		month, day, short, long = "January", "2 Jan", "2 Jan", "2 Jan 2006"
	}
	other := then.to.Format(short)
	if then.to.Year() != now.to.Year() {
		other = then.to.Format(long)
	}
	if !then.from.Equal(then.to) {
		other = strconv.Itoa(then.from.Day()) + "–" + other
	}
	return lang.T("Tháng %s mới có dữ liệu đến ngày %s, so với %s", now.to.Format(month), now.to.Format(day), other)
}

// latestDay is the last day with rows. A day after today is a slip of the pen or a plan, and must not make the report one about the future.
func (b *builder) latestDay(s *sheet, p Period) (time.Time, bool) {
	var latest, past time.Time
	ahead := 0
	for _, r := range s.rows {
		d, ok := s.day(r, p.Role)
		if !ok {
			continue
		}
		if d.After(latest) {
			latest = d
		}
		if !b.today.IsZero() && d.After(b.today) {
			ahead++
		} else if d.After(past) {
			past = d
		}
	}
	if past.IsZero() || ahead == 0 {
		return latest, !latest.IsZero()
	}
	if calendar("month", past).to.Before(latest) {
		s.tell(Notice{Check: "days_ahead", Outcome: Say, Text: lang.T("%s có ngày ở tương lai, sau hôm nay (%s).", countOf(ahead, "dòng"), lang.Day(b.today))})
	}
	return past, true
}
