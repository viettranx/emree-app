package report

import (
	"math"
	"strings"
	"testing"
)

// The same amount is shown as a figure, as the parts of a chart and as the last row of a table: all of them must say the same.
func TestFiguresAgreeWithTheRestOfThePage(t *testing.T) {
	compared := 0
	for _, x := range Templates() {
		in := exampleInput(t, x)
		one := func(s Step) Block {
			y := x
			y.Blocks = []Step{s}
			if r := Build(y, in); len(r.Blocks) == 1 {
				return r.Blocks[0]
			}
			return Block{}
		}
		same := func(where, what string, got, want float64) {
			compared++
			if math.Abs(got-want) > 0.005*max(1, math.Abs(want))/100 {
				t.Errorf("%s, %s: %s is %v, on the card %v", x.ID, where, what, got, want)
			}
		}
		cards := map[string]Figure{} // by table and metric
		names := map[string]Figure{}
		key := func(table, metric string) string {
			if table == "" && len(x.Tables) > 0 {
				table = x.Tables[0].ID
			}
			return table + "/" + metric
		}
		for _, s := range x.Blocks {
			if s.Kind != KindFigures {
				continue
			}
			for _, m := range s.Figures {
				if b := one(Step{Kind: KindFigures, Table: s.Table, Figures: []Measure{m}}); len(b.Figures) == 1 && b.Figures[0].Value.OK {
					names[strings.ToLower(b.Figures[0].Label)] = b.Figures[0]
					if m.Metric != "" {
						table := m.Table
						if table == "" {
							table = s.Table
						}
						cards[key(table, m.Metric)] = b.Figures[0]
					}
				}
			}
		}
		for _, s := range x.Blocks {
			if s.ByModel() || s.Kind == KindFigures || s.Kind == KindSignatures || s.History || s.Running {
				continue
			}
			b := one(s)
			if s.Kind == KindTable {
				for i, c := range s.Columns {
					card, ok := cards[key(s.Table, c.Metric)]
					if total := i + 1; ok && total < len(b.Totals) { // the name of the group stands first
						if v, is := b.Totals[total].(float64); is {
							same(b.Title, c.Metric, v, card.Value.V)
						}
					}
				}
				continue
			}
			for _, p := range b.Parts { // the same name is the same amount
				if card, ok := names[strings.ToLower(p.Label)]; ok && p.Value.OK {
					same(b.Title, p.Label, p.Value.V, card.Value.V)
				}
			}
			metric, known := metrics().at[s.Metric]
			if s.Kind == KindWaterfall || s.Kind == KindWatch || !known || metrics().list[metric].Op == "distinct" {
				continue // who buys in two shops is counted in both
			}
			card, ok := cards[key(s.Table, s.Metric)]
			if !ok {
				continue
			}
			sum := 0.0
			for _, p := range b.Parts {
				sum += p.Value.V
			}
			for _, line := range b.Series {
				for _, v := range line.Values {
					sum += v.V
				}
			}
			same(b.Title, s.Metric, sum, card.Value.V)
		}
	}
	if compared < 40 {
		t.Errorf("only %d amounts were compared", compared)
	}
}

func TestAChangeThatRoundsToNothing(t *testing.T) {
	for _, f := range []Figure{
		{Value: N(36.31), Previous: N(36.29), Unit: "%"},
		{Value: N(100_010), Previous: N(100_000), Unit: "đ"},
		{Value: N(19), Previous: N(19)},
	} {
		if d := figure(f, "").Delta; d == nil || d.Text != "Không đổi" || d.Dir != "flat" || d.Tone != Neutral {
			t.Errorf("%v after %v: %+v", f.Value.V, f.Previous.V, d)
		}
	}
	if d := figure(Figure{Value: N(36.4), Previous: N(36.3), Unit: "%"}, "").Delta; d.Text != "0,1 điểm" || d.Tone != Good {
		t.Errorf("a small change: %+v", d)
	}
}

func TestAmountsAreNeverHiddenOnANarrowPage(t *testing.T) {
	hidden := 0
	for _, x := range Templates() {
		for _, b := range Build(x, exampleInput(t, x)).Blocks {
			if b.Kind != KindTable {
				continue
			}
			v := table(b, len(b.Rows))
			v.fit(b)
			hidden += v.Less
			for i, h := range v.Heads {
				if h.Show != "" && (i == 0 || i < len(b.Columns) && b.Columns[i].Kind == ColMoney) {
					t.Errorf("%s, %s: %q can disappear", x.ID, b.Title, h.Text)
				}
				for _, r := range v.Rows {
					if r[i].Show != h.Show {
						t.Fatalf("%s, %s: a cell under %q is hidden at another width", x.ID, b.Title, h.Text)
					}
				}
			}
			if !b.Detail && v.Less > 0 {
				t.Errorf("%s, %s: a table of sums scrolls and leaves nothing out", x.ID, b.Title)
			}
		}
	}
	if hidden == 0 {
		t.Error("no table drops a column")
	}
}

func TestWideTablesCanBeReached(t *testing.T) {
	x, _ := Find("kinh-doanh")
	page := pageOfReport(t, Build(x, exampleInput(t, x)), Options{})
	if !strings.Contains(page, `class="tw" tabindex="0" role="region" aria-label="Sản phẩm bán chạy"`) {
		t.Error("a wide table cannot be scrolled with the keyboard")
	}
	if !strings.Contains(page, "500\u00a0g") {
		t.Error("a unit can stand on a line of its own")
	}
}

func TestZerosHaveNoLabelAndLabelsDoNotMeet(t *testing.T) {
	flat := func(float64) float64 { return 50 }
	show, left := room([]Num{N(0), N(1), N(0), N(2)}, []string{"0", "1", "0", "2"}, flat)
	if left || show[0] != "-" || show[2] != "-" || show[1] == "-" || show[3] == "-" {
		t.Errorf("zeros: %v %v", show, left)
	}
	many, texts := make([]Num, 31), make([]string, 31)
	for i := range many {
		many[i], texts[i] = N(5_000_000), "5.000.000"
	}
	if show, left = room(many, texts, flat); !left || show[30] == "-" || show[29] != "-" {
		t.Errorf("long labels side by side: %v %v", show, left)
	}
}

func TestTheRestIsNotTheLongestBar(t *testing.T) {
	b := Block{Kind: KindChart, Form: "bar", Unit: "đ", Labels: []string{"An", "Bình", "Khác (9 mục)"}, Series: []Series{{Values: []Num{N(5), N(4), N(30)}}}}
	page := pageOfReport(t, Report{Blocks: []Block{b}}, Options{})
	if !strings.Contains(page, "9 mục khác:") || strings.Contains(page, "Khác (9") {
		t.Error("the rest squeezes the real bars")
	}
}

func TestColumnsThatSayTheSameInEveryRow(t *testing.T) {
	b := Block{Kind: KindTable, Detail: true,
		Columns: []Column{{Title: "Khách"}, {Title: "Kho"}, {Title: "Nhóm"}, {Title: "Thành tiền", Kind: ColMoney}},
		Rows:    [][]any{{"An", "Quận 1", "Lẻ", 5.0}, {"An", "Quận 1", "Sỉ", 5.0}, {"An", "Quận 1", "Lẻ", 5.0}}}
	none := func(int) bool { return false }
	out := b.alike(none)
	if len(out.Columns) != 3 || out.Columns[1].Title != "Nhóm" || out.Columns[2].Title != "Thành tiền" || len(out.Rows[0]) != 3 {
		t.Errorf("%+v", out)
	}
	if b.Rows = b.Rows[:2]; len(b.alike(none).Columns) != 4 {
		t.Error("two rows can be alike by chance")
	}
}
