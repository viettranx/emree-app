package report

import (
	"encoding/json"
	"math"
	"strings"
	"testing"

	"localai/internal/flow"
)

// sheetOf prepares a table whose columns are named like the roles.
func sheetOf(t *testing.T, names string, rows ...[]any) *sheet {
	t.Helper()
	table := columns(names, rows...)
	given := map[string]string{}
	for _, c := range table.Columns {
		if _, ok := RoleOf(c); ok {
			given[c] = c
		}
	}
	today, _ := dayOf("2026-12-24")
	s := prepare(TableSpec{ID: "t", Main: []string{"amount"}}, Source{Table: table, Roles: given}, today, []string{"@Phí khác"})
	s.peers = map[string]*sheet{"t": s, "sales": s}
	return s
}

func metric(t *testing.T, s *sheet, id string) (float64, bool) {
	t.Helper()
	f := metrics().formula(Measure{Metric: id})
	if !s.ready(f) {
		return 0, false
	}
	return s.value(s.rows, f)
}

func TestMetrics(t *testing.T) {
	sales := sheetOf(t, "order,day,customer,product,quantity,amount,cost,target,status",
		[]any{"A1", "2026-12-01", "Lan", "ghế", 2.0, 200.0, 120.0, 100.0, "Hoàn thành"},
		[]any{"A1", "2026-12-01", "Lan", "bàn", 1.0, 300.0, 200.0, 250.0, "Hoàn thành"},
		[]any{"A2", "2026-12-02", "Lan", "ghế", 1.0, 100.0, 60.0, 150.0, "Hoàn thành"},
		[]any{"A3", "2026-12-03", "Minh", "ghế", 4.0, 400.0, 200.0, 300.0, "Đã giao"},
		[]any{"A4", "2026-12-04", "Hà", "ghế", 9.0, 900.0, 500.0, 200.0, "Đã huỷ"},
		[]any{"A5", "2026-12-04", "Hà", "bàn", 1.0, 100.0, 50.0, 1000.0, "Trả hàng"})
	stock := sheetOf(t, "day,product,on_hand,unit_cost,min_stock",
		[]any{"2026-12-01", "ghế", 10.0, 5.0, 3.0}, []any{"2026-12-24", "ghế", 2.0, 5.0, 3.0}, []any{"2026-12-24", "bàn", 0.0, 9.0, 1.0}, []any{"2026-12-24", "tủ", 8.0, 10.0, 1.0})
	stock.peers = map[string]*sheet{"sales": sales}
	stores := sheetOf(t, "sku,branch,on_hand,min_stock", []any{"A", "Kho 1", 1.0, 3.0}, []any{"A", "Kho 2", 2.0, 3.0}, []any{"B", "Kho 1", 0.0, 3.0}, []any{"B", "Kho 2", 9.0, 3.0})
	debts := sheetOf(t, "partner,amount,paid,due", []any{"Lan", 100.0, 40.0, "2026-12-01"}, []any{"Lan", 100.0, nil, "2026-12-30"}, []any{"Minh", 50.0, 50.0, "2026-01-01"})
	debts.peers = map[string]*sheet{"sales": sales}
	cash := sheetOf(t, "day,income,expense,balance", []any{"2026-12-03", nil, 30.0, 170.0}, []any{"2026-12-02", 100.0, nil, 200.0}, []any{"2026-12-01", 100.0, nil, 100.0})
	budget := sheetOf(t, "category,budget,actual", []any{"a", 100.0, 150.0}, []any{"b", 300.0, 50.0})
	ads := sheetOf(t, "campaign,spend,impressions,clicks,results,ad_revenue,reach", []any{"a", 100.0, 1000.0, 10.0, 1.0, 500.0, 7.0}, []any{"b", 300.0, 1000.0, 30.0, 4.0, 300.0, 9.0})
	people := sheetOf(t, "staff,day,days_worked,standard_days,late,gross,net_pay,absent", []any{"Lan", "2026-12-01", 1.0, 1.0, 5.0, 10.0, 9.0, 0.0}, []any{"Minh", "2026-12-01", 0.5, 1.0, 0.0, 20.0, 18.0, 0.5})
	people.peers = map[string]*sheet{"sales": sales}
	work := sheetOf(t, "task,due,status", []any{"a", "2026-12-01", "Đang làm"}, []any{"b", "2026-12-28", "Đang làm"}, []any{"c", nil, "Xong"}, []any{"d", "2026-12-01", "Xong"})
	none := math.NaN()
	tested := map[string]bool{}
	for _, c := range []struct {
		s    *sheet
		want map[string]float64
	}{
		{sales, map[string]float64{"sales.revenue": 1000, "sales.net": 1000, "sales.orders": 3, "sales.aov": 1000.0 / 3, "sales.units": 8, "sales.cost": 580, "sales.profit": 420, "sales.margin": 42, "sales.placed": 5, "sales.cancelled": 1,
			"sales.returned": 1, "sales.cancel_rate": 20, "sales.return_rate": 20, "sales.target": 2000, "sales.plan_rate": 50, "cust.buyers": 2, "cust.repeat": 1, "cust.repeat_rate": 50, "cust.new": none}},
		{stores, map[string]float64{"stock.items": 2, "stock.low": 1, "stock.out": 1}},
		{stock, map[string]float64{"stock.items": 3, "stock.on_hand": 10, "stock.value": 90, "stock.low": 1, "stock.out": 1, "stock.days": 5}},
		{debts, map[string]float64{"debt.owed": 160, "debt.overdue": 60, "debt.overdue_rate": 37.5, "debt.due_soon": 100, "debt.debtors": 1, "debt.dso": 0.64}},
		{cash, map[string]float64{"cash.in": 200, "cash.out": 30, "cash.net": 170, "cash.closing": 170, "cash.cost_ratio": 15}},
		{budget, map[string]float64{"bud.plan": 400, "bud.actual": 200, "bud.used": 50, "bud.left": 200}},
		{ads, map[string]float64{"ads.spend": 400, "ads.impr": 2000, "ads.clicks": 40, "ads.results": 5, "ads.revenue": 800, "ads.ctr": 2, "ads.cpc": 10, "ads.cpm": 200, "ads.cpr": 80, "ads.roas": 2, "ads.reach": none}},
		{people, map[string]float64{"hr.headcount": 2, "hr.days": 1.5, "hr.standard": 2, "hr.absent": 0.5, "hr.late": 1, "hr.attendance": 75, "pay.total": 30, "pay.net": 27, "pay.avg": 15, "pay.on_revenue": 3}},
		{work, map[string]float64{"task.total": 4, "task.done": 2, "task.open": 2, "task.doing": 1, "task.late": 1, "task.soon": 1, "task.done_rate": 50}},
	} {
		for id, want := range c.want {
			tested[id] = true
			got, ok := metric(t, c.s, id)
			if ok == math.IsNaN(want) || ok && math.Abs(got-want) > 1e-9 {
				t.Errorf("%s: %v %v, want %v", id, got, ok, want)
			}
		}
	}
	for _, m := range Metrics() {
		if !tested[m.ID] {
			t.Errorf("%s has no example", m.ID)
		}
		if _, ok := metric(t, sheetOf(t, "note", []any{"x"}), m.ID); ok && len(m.Needs) > 0 {
			t.Errorf("%s was computed without its columns", m.ID)
		}
	}
}

func TestOperationsAndConditions(t *testing.T) {
	s := sheetOf(t, "day,branch,amount,progress,Phí khác", []any{"2026-12-01", "Quận 1", 10.0, 50.0, 1.0}, []any{"2026-12-02", "Quận 3", 30.0, 60.0, 2.0}, []any{"2026-12-03", "", 20.0, 70.0, 3.0}, []any{"2026-12-05", "Quận 1", 100.0, 80.0, nil})
	where := func(raw string) (out []flow.Condition) {
		if err := json.Unmarshal([]byte(raw), &out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	amount := []string{"amount"}
	for name, c := range map[string]struct {
		m    Measure
		want float64
	}{
		"min":           {Measure{Op: "min", Of: amount}, 10},
		"max":           {Measure{Op: "max", Of: amount}, 100},
		"median":        {Measure{Op: "median", Of: amount}, 25},
		"avg":           {Measure{Op: "avg", Of: amount}, 40},
		"last":          {Measure{Op: "last", Of: amount}, 100},
		"own column":    {Measure{Of: []string{"amount", "-@Phí khác"}}, 154},
		"one branch":    {Measure{Of: amount, Filter: where(`[{"field":"branch","op":"eq","value":"Quận 1"}]`)}, 110},
		"not empty":     {Measure{Op: "count", Filter: where(`[{"field":"branch","op":"ne","value":"Quận 1"}]`)}, 1}, // a cell with nothing in it meets no comparison
		"or":            {Measure{Op: "count", Filter: where(`[{"field":"branch","op":"empty"},{"field":"amount","op":"gt","value":50,"or":true}]`)}, 2},
		"a day":         {Measure{Op: "count", Filter: where(`[{"field":"day","op":"gt","value":"2026-12-02"}]`)}, 2},
		"on top":        {Measure{Metric: "sales.revenue", Filter: where(`[{"field":"branch","op":"eq","value":"Quận 3"}]`)}, 30},
		"difference":    {Measure{Op: "sub", A: "sales.revenue", B: "sales.orders"}, 156},
		"scale":         {Measure{Op: "div", A: "sales.revenue", B: "sales.orders", Scale: 10}, 400},
		"weekday Tu/We": {Measure{Op: "count", Filter: where(`[{"field":"weekday","op":"contains","value":"T3"}]`)}, 1},
	} {
		f := metrics().formula(c.m)
		if got, ok := s.value(s.rows, f); !s.ready(f) || !ok || got != c.want {
			t.Errorf("%s: %v %v", name, got, ok)
		}
	}
	if s.ready(metrics().formula(Measure{Of: []string{"progress"}})) {
		t.Error("a rate was added up")
	}
}

func TestWhatALibraryRefuses(t *testing.T) {
	m := func(id, rest string) string {
		return `{"id":"` + id + `","name":"n","about":"a","good":"up",` + rest + `}`
	}
	base := m("a", `"op":"count"`)
	for name, raw := range map[string]string{
		"needs itself":        m("x", `"op":"div","a":"x","b":"a"`),
		"in a circle":         m("x", `"op":"div","a":"y","b":"a"`) + "," + m("y", `"op":"div","a":"x","b":"a"`),
		"three on each other": m("x", `"op":"div","a":"a","b":"a"`) + "," + m("y", `"op":"sub","a":"x","b":"a"`) + "," + m("z", `"op":"div","a":"y","b":"a"`),
		"unknown metric":      m("x", `"op":"div","a":"q","b":"a"`),
		"one side":            m("x", `"op":"div","a":"a"`),
		"unknown op":          m("x", `"op":"eval"`),
		"unknown role":        m("x", `"of":["salary"]`),
		"unknown state":       m("x", `"op":"count","where":"gone"`),
		"unknown check":       m("x", `"op":"count","checks":["magic"]`),
		"a rate added up":     m("x", `"op":"avg","of":["progress"]`),
		"unknown key":         m("x", `"op":"count","formula":"1+1"`),
		"twice":               base,
	} {
		if _, err := newLibrary([]byte("[" + base + "," + raw + "]")); err == nil {
			t.Errorf("%s was taken", name)
		}
	}
	if _, err := newLibrary([]byte("[" + base + "," + m("x", `"op":"div","a":"a","b":"a"`) + "," + m("y", `"op":"sub","a":"x","b":"a"`) + "]")); err != nil {
		t.Error("two on each other are allowed:", err)
	}
}

func TestWhatATemplateRefuses(t *testing.T) {
	good := `{"format":1,"id":"x","name":"X","title":"X","tables":[{"id":"t","name":"T","roles":["amount"]}],"blocks":[{"kind":"chart","metric":"sales.revenue","by":"day"}]}`
	if _, err := decodeTemplate([]byte(good)); err != nil {
		t.Fatal(err)
	}
	for _, change := range [][2]string{{`"format":1`, `"format":2`}, {`"amount"`, `"money"`}, {"sales.revenue", "sales.none"}, {`"chart"`, `"pie"`}, {`"by":"day"`, `"by":["day","who"]`}, {`"by":"day"`, `"by":"day","grain":"minute"`},
		{`"chart","metric":"sales.revenue"`, `"share","metric":"sales.margin"`}, {`"by":"day"`, `"script":"x"`}, {`"by":"day"`, `"table":"u"`}, {`"tables"`, `"period":{"preset":"soon"},"tables"`}} {
		if _, err := decodeTemplate([]byte(strings.Replace(good, change[0], change[1], 1))); err == nil {
			t.Errorf("%s was taken", change[1])
		}
	}
}
