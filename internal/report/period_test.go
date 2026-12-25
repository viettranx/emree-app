package report

import (
	"strings"
	"testing"
	"time"
)

func on(t *testing.T, s string) time.Time {
	t.Helper()
	if s == "" {
		return time.Time{}
	}
	d, ok := dayOf(s)
	if !ok {
		t.Fatal(s)
	}
	return d
}

func TestPeriods(t *testing.T) {
	for _, c := range []struct{ preset, compare, today, latest, want, then string }{
		{"latest_month", "before", "2026-12-24", "2026-12-24", "01–24/12/2026", "01–24/11/2026"},
		{"latest_month", "year", "2026-12-24", "2026-12-24", "01–24/12/2026", "01–24/12/2025"},
		{"latest_month", "", "2026-12-24", "2026-11-30", "01–30/11/2026", "01–31/10/2026"},
		{"latest_month", "", "", "2026-03-30", "01–30/03/2026", "01–28/02/2026"}, // the month before is shorter
		{"latest_month", "year", "", "2025-02-28", "01–28/02/2025", "01–29/02/2024"},
		{"latest_month", "year", "", "2024-02-29", "01–29/02/2024", "01–28/02/2023"},
		{"latest_month", "none", "", "2026-01-31", "01–31/01/2026", ""},
		{"this_month", "", "2026-12-24", "2026-12-22", "01–22/12/2026", "01–22/11/2026"},
		{"last_month", "", "2026-12-24", "2026-12-22", "01–30/11/2026", "01–31/10/2026"},
		{"today", "", "2026-12-24", "2026-12-24", "24/12/2026", "23/12/2026"},
		{"yesterday", "", "2026-12-24", "2026-12-24", "23/12/2026", "22/12/2026"},
		{"last_7", "", "2026-12-24", "2026-12-24", "18–24/12/2026", "11–17/12/2026"},
		{"this_week", "", "2026-12-24", "2026-12-24", "21–24/12/2026", "14–17/12/2026"},
		{"last_week", "", "2026-12-24", "2026-12-24", "14–20/12/2026", "07–13/12/2026"},
		{"this_quarter", "", "2026-12-24", "2026-12-31", "01/10/2026 – 31/12/2026", "01/07/2026 – 30/09/2026"},
		{"last_quarter", "", "2026-02-24", "2026-02-24", "01/10/2025 – 31/12/2025", "01/07/2025 – 30/09/2025"},
		{"this_year", "", "2026-12-24", "2026-12-24", "01/01/2026 – 24/12/2026", "01/01/2025 – 24/12/2025"},
		{"last_year", "", "2026-12-24", "2026-12-24", "01/01/2025 – 31/12/2025", "01/01/2024 – 31/12/2024"},
		{"custom", "", "", "2026-12-24", "05–14/12/2026", "25/11/2026 – 04/12/2026"},
	} {
		p := Period{Preset: c.preset, Compare: c.compare, From: "2026-12-05", To: "2026-12-14"}
		latest := on(t, c.latest)
		now, ok := p.window(on(t, c.today), latest)
		until := now.to
		if latest.Before(until) {
			until = latest
		}
		then, compared := p.earlier(now, until)
		if got := (span{now.from, until}).String(); !ok || got != c.want {
			t.Errorf("%s: %s, want %s", c.preset, got, c.want)
		}
		if compared != (c.then != "") || compared && then.String() != c.then {
			t.Errorf("%s against %s: %s, want %s", c.preset, c.compare, then, c.then)
		}
	}
	for _, p := range []Period{{Preset: "all"}, {Preset: "custom", From: "soon"}, {Preset: "custom", From: "2026-12-05", To: "2026-12-01"}, {Preset: "this_month"}} {
		if _, ok := p.window(time.Time{}, on(t, "2026-12-24")); ok {
			t.Errorf("%+v has days", p)
		}
	}
}

func TestOneTableIsComparedWithItself(t *testing.T) {
	table := columns("Ngày,Doanh thu", []any{"2025-12-10", 40.0}, []any{"2026-09-10", 1.0}, []any{"2026-10-10", 1.0}, []any{"2026-11-10", 50.0}, []any{"2026-11-28", 900.0}, []any{"2026-12-05", 60.0}, []any{"2026-12-24", 40.0}, []any{"không rõ ngày", 7.0})
	r, said := built(t, "kinh-doanh", table, Period{})
	f := figureOf(t, r, "Doanh thu")
	if f.Value.V != 100 || f.Previous.V != 50 || r.Head.Period != "01–24/12/2026" || r.Head.Compare != "01–24/11/2026" {
		t.Errorf("%+v, head %+v", f, r.Head)
	}
	if n := len(f.Trend); n != 11 || f.Trend[0].OK || f.Trend[10].V != 950 {
		t.Errorf("trend %v", f.Trend)
	}
	for _, s := range []string{"Tháng 12 mới có dữ liệu đến ngày 24, so với 1–24/11.", "1 dòng không đọc được ngày nên không được tính vào kỳ báo cáo."} {
		if !strings.Contains(said, s) {
			t.Errorf("not said: %s\n%s", s, said)
		}
	}
	chart := block(t, r, "Doanh thu theo thời gian")
	if len(chart.Labels) != 24 || chart.Labels[0] != "01/12" || chart.Series[0].Values[0].OK || chart.Series[0].Values[4].V != 60 {
		t.Errorf("days %v %v", chart.Labels, chart.Series)
	}
	if r, _ = built(t, "kinh-doanh", table, Period{Compare: "year"}); figureOf(t, r, "Doanh thu").Previous.V != 40 || r.Head.Compare != "01–24/12/2025" {
		t.Errorf("a year before: %+v", r.Head)
	}
	if r, _ = built(t, "kinh-doanh", table, Period{Compare: "none"}); figureOf(t, r, "Doanh thu").Previous.OK || r.Head.Compare != "" {
		t.Errorf("not compared: %+v", r.Head)
	}
	if r, said = built(t, "kinh-doanh", table, Period{Preset: "today", Compare: "none"}); figureOf(t, r, "Doanh thu").Value.V != 40 {
		t.Errorf("today %s", said)
	}
	if _, said = built(t, "kinh-doanh", columns("Ngày,Doanh thu", []any{"2026-10-10", 1.0}), Period{Preset: "this_month"}); !strings.Contains(said, "Không có dòng nào trong kỳ 01–31/12/2026. Ngày gần nhất có dữ liệu là 10/10/2026.") {
		t.Error(said)
	}
}

func TestASlipIntoTheFutureIsNotTheLatestMonth(t *testing.T) {
	r, said := built(t, "kinh-doanh", columns("Ngày,Doanh thu", []any{"2026-12-10", 5.0}, []any{"2062-12-10", 1.0}), Period{})
	if r.Head.Period != "01–31/12/2026" || !strings.Contains(said, "1 dòng có ngày ở tương lai, sau hôm nay (24/12/2026).") {
		t.Error(r.Head.Period, said)
	}
}

func TestSecondTableStaysTheEarlierPeriod(t *testing.T) {
	tpl, _ := Find("kinh-doanh")
	roles := map[string]string{"day": "Ngày", "amount": "Tiền"}
	in := Input{Today: "2026-12-24", Tables: map[string]Source{"sales": {Table: columns("Ngày,Tiền", []any{"2026-11-01", 5.0}, []any{"2026-12-01", 7.0}), Roles: roles}, "previous": {Table: columns("Ngày,Tiền", []any{"2026-06-01", 3.0})}}}
	r := Build(tpl, in)
	if f := figureOf(t, r, "Doanh thu"); f.Value.V != 12 || f.Previous.V != 3 || r.Head.Compare != "01/06/2026" {
		t.Errorf("%+v %+v", f, r.Head)
	}
	in.Period.Preset = "latest_month"
	in.Period.Compare = "before"
	if f := figureOf(t, Build(tpl, in), "Doanh thu"); f.Value.V != 7 || f.Previous.V != 5 {
		t.Errorf("a period that was asked for: %+v", f)
	}
}

func TestGroupsOfTime(t *testing.T) {
	s := sheetOf(t, "day,amount,channel", []any{"21/12/2026 09:15", 1.0, "Zalo"}, []any{"22/12/2026 09:40", 2.0, "Web"}, []any{"03/01/2027 11:05", 4.0, "Web"})
	labels := func(groups []group) (out []string) {
		for _, g := range groups {
			out = append(out, g.label)
		}
		return out
	}
	for grain, want := range map[string]string{"week": "21–27/12 28/12–03/01", "month": "T12/26 T1/27", "quarter": "Q4/26 Q1/27", "year": "2026 2027"} {
		if got := strings.Join(labels(s.byTime(s.rows, "day", grain)), " "); got != want {
			t.Errorf("%s: %s", grain, got)
		}
	}
	if got := strings.Join(labels(s.byHour(s.rows)), " "); got != "9h 10h 11h" {
		t.Error(got)
	}
	if g := s.byWeekday(s.rows, "day"); len(g) != 7 || len(g[0].rows) != 1 || len(g[6].rows) != 1 {
		t.Error("weekdays", g)
	}
	if pick("day", on(t, "2026-01-01"), on(t, "2026-12-31")) != "week" {
		t.Error("a year of days does not fit into a chart")
	}
	b := &builder{}
	chart, ok := b.chart(s, Step{Measure: Measure{Metric: "sales.revenue"}, Split: List{"channel"}, Grain: "month"}, "day", "channel", s.rows, Measure{Metric: "sales.revenue"})
	if !ok || len(chart.Series) != 2 || chart.Series[0].Name != "Web" || chart.Series[0].Values[1].V != 4 || chart.Series[1].Values[0].V != 1 {
		t.Errorf("split %+v", chart.Series)
	}
}
