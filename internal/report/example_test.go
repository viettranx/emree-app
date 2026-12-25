package report

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

const exampleDay = "2026-12-24"

// exampleInput gives a template its invented tables, with the columns found the way they are for a person's file.
func exampleInput(t *testing.T, x Template) Input {
	t.Helper()
	e, ok := ExampleOf(x.ID, exampleDay)
	if !ok {
		t.Fatal("no example for", x.ID)
	}
	in := Input{Today: exampleDay, Fields: e.Fields, Tables: map[string]Source{}}
	for _, spec := range x.Tables {
		table, ok := e.Tables[spec.ID]
		if !ok {
			continue
		}
		a := spec.Assign(table, Choices{})
		for _, n := range a.Notices {
			t.Errorf("%s: %s", x.ID, n.Text)
		}
		if lacks := spec.Missing(a.Roles); lacks != nil {
			t.Errorf("%s, table %s: no column for %v", x.ID, spec.ID, lacks)
		}
		in.Tables[spec.ID] = Source{Table: table, Roles: a.Roles}
	}
	return in
}

var unsafe = regexp.MustCompile(`(?i)<script|https?:|\sstyle=|\son[a-z]+=|url\(|<iframe|<img`)

func pageOfReport(t *testing.T, r Report, o Options) string {
	t.Helper()
	var b bytes.Buffer
	if err := Render(&b, r, o); err != nil {
		t.Fatal(err)
	}
	page := b.String()
	if bad := unsafe.FindString(page); bad != "" {
		t.Errorf("%s: the page has %q", r.Head.Title, bad)
	}
	return page
}

func empty(b Block) bool {
	return len(b.Figures)+len(b.Labels)+len(b.Parts)+len(b.Rows)+len(b.Items)+len(b.Signers) == 0 && b.Text == ""
}

func TestEveryTemplateWithItsExample(t *testing.T) { everyTemplate(t, "") }

func TestEveryTemplateWithItsExampleInEnglish(t *testing.T) {
	useEnglish(t)
	everyTemplate(t, "en-")
}

// everyTemplate writes the pages into the folder REPORT_SAMPLES, when there is one, to be looked at.
func everyTemplate(t *testing.T, name string) {
	dir := os.Getenv("REPORT_SAMPLES")
	for _, x := range Templates() {
		in := exampleInput(t, x)
		for _, s := range x.Blocks { // every computed block has something to show
			if s.ByModel() || s.Kind == KindSignatures || s.Table == Earlier {
				continue
			}
			one := x
			one.Blocks = []Step{s}
			if r := Build(one, in); len(r.Blocks) != 1 || empty(r.Blocks[0]) {
				t.Errorf("%s: block %s %q is missing with full data", x.ID, s.Kind, s.Title)
			}
		}
		full := Build(x, in)
		for theme, o := range map[string]Options{"light": {Theme: "light"}, "dark": {Theme: "dark", App: true, Edit: true}} {
			page := pageOfReport(t, full, o)
			if o.App != strings.Contains(page, "data-only=") && x.ID != "bien-ban-hop" {
				t.Errorf("%s %s: values to filter by in the wrong page", x.ID, theme)
			}
			if dir != "" {
				if err := os.WriteFile(filepath.Join(dir, name+"full-"+x.ID+"-"+theme+".html"), []byte(page), 0o600); err != nil {
					t.Fatal(err)
				}
			}
		}
		if x.Auto {
			continue
		}
		spec := x.Tables[0]
		little := map[string]string{}
		for _, need := range spec.needs() {
			little[need[0]] = in.Tables[spec.ID].Roles[need[0]]
		}
		least := Build(x, Input{Today: exampleDay, Tables: map[string]Source{spec.ID: {Table: in.Tables[spec.ID].Table, Roles: little}}})
		if len(least.Blocks) == 0 {
			t.Errorf("%s: nothing from the least columns", x.ID)
		}
		for _, b := range least.Blocks {
			if empty(b) && b.Kind != KindSignatures {
				t.Errorf("%s: %q is empty with the least columns", x.ID, b.Title)
			}
		}
		page := pageOfReport(t, least, Options{})
		if dir != "" {
			if err := os.WriteFile(filepath.Join(dir, name+"least-"+x.ID+".html"), []byte(page), 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}
}

func TestTheGeneralTemplateLooksAtTheColumns(t *testing.T) {
	x, _ := Find("bang-bat-ky")
	r := Build(x, exampleInput(t, x))
	if len(r.Blocks) < 4 || r.Blocks[0].Figures[0].Label != "Chi phí" || !slices.ContainsFunc(r.Blocks, func(b Block) bool { return b.Form == "stack" }) {
		t.Errorf("blocks %v, figures %+v", titles(r), r.Blocks[0].Figures)
	}
	words := Table{Columns: []string{"Tên", "Nơi ở"}, Rows: [][]any{{"A", "Huế"}, {"B", "Huế"}, {"C", "Vinh"}}}
	r = Build(x, Input{Today: exampleDay, Tables: map[string]Source{"any": {Table: words}}})
	if f := figureOf(t, r, "Số dòng"); f.Value.V != 3 {
		t.Error("rows", f.Value)
	}
}

// sum adds a column up over the rows that a test chooses.
func sum(t Table, column string, keep func(row func(string) any) bool) (total float64) {
	for _, r := range t.Rows {
		cell := func(name string) any { return r[slices.Index(t.Columns, name)] }
		if v, ok := cell(column).(float64); ok && keep(cell) {
			total += v
		}
	}
	return total
}

func TestFiguresAreTheSumsOfTheChosenRows(t *testing.T) {
	x, _ := Find("kinh-doanh")
	in := exampleInput(t, x)
	book := Read(x, in.Tables, in.Today)
	table := in.Tables["sales"].Table
	for _, c := range []struct {
		period Period
		where  map[string][]string
		from   string
		to     string
	}{
		{Period{Preset: "this_month"}, nil, "2026-12-01", "2026-12-31"},
		{Period{Preset: "all"}, map[string][]string{"channel": {"Website"}}, "", "9"},
		{Period{Preset: "custom", From: "2026-05-10", To: "2026-08-02"}, map[string][]string{"channel": {"Website", "Zalo"}, "branch": {"Quận 1"}}, "2026-05-10", "2026-08-02"},
	} {
		in.Period, in.Where = c.period, c.where
		in.Period.Role = "day"
		want := sum(table, "Thành tiền", func(cell func(string) any) bool {
			d := cell("Ngày bán").(string)
			return d >= c.from && d <= c.to && cell("Tình trạng") != "Đã hủy" && (c.where["channel"] == nil || slices.Contains(c.where["channel"], cell("Kênh bán").(string))) &&
				(c.where["branch"] == nil || slices.Contains(c.where["branch"], cell("Chi nhánh").(string)))
		})
		r := book.Build(x, in)
		if got := figureOf(t, r, "Doanh thu").Value.V; !near(got, want) || want == 0 {
			t.Errorf("%+v %v: revenue %v, want %v", c.period, c.where, got, want)
		}
		for _, b := range r.Blocks {
			total := 0.0
			switch {
			case b.Form == "stack":
				for _, s := range b.Series {
					for _, v := range s.Values {
						total += v.V
					}
				}
			case b.Kind == KindTable && b.Totals != nil && b.Columns[1].Title == "Doanh thu":
				total, _ = b.Totals[1].(float64)
				rows := 0.0
				for _, row := range b.Rows {
					rows += row[1].(float64)
				}
				if !near(rows, total) {
					t.Errorf("%s: rows make %v, the total says %v", b.Title, rows, total)
				}
			default:
				continue
			}
			if !near(total, want) {
				t.Errorf("%s: %v, want %v", b.Title, total, want)
			}
		}
	}
}

func TestLookKnowsWhatThereIs(t *testing.T) {
	x, _ := Find("san-pham")
	in := exampleInput(t, x)
	book := Read(x, in.Tables, in.Today)
	l := book.Look(x, in)
	if l.Period != "latest_month" || l.From != "2026-12-01" || l.Empty || len(l.Dimensions) < 4 || l.Last > "2026-12-24" {
		t.Errorf("%+v", l)
	}
	if i := slices.IndexFunc(l.Compares, func(r Range) bool { return r.ID == ComparePlan }); i >= 0 {
		t.Error("a plan without a column for it")
	}
	in.Period = Period{Role: "day", Preset: "custom", From: "2020-01-01", To: "2020-01-31"}
	if l = book.Look(x, in); !l.Empty || len(l.Nearest) != 3 || l.Nearest[0].From > l.Nearest[1].From {
		t.Errorf("%+v", l.Nearest)
	}
}

func TestAWaterfallAddsUp(t *testing.T) {
	for _, id := range []string{"kinh-doanh", "tai-chinh", "ngan-sach", "quang-cao"} {
		x, _ := Find(id)
		for _, b := range Build(x, exampleInput(t, x)).Blocks {
			if b.Kind != KindWaterfall {
				continue
			}
			at := 0.0
			for i, p := range b.Parts {
				if p.Total && i > 0 && !near(at, p.Value.V) {
					t.Errorf("%s: the steps reach %v, the total is %v", b.Title, at, p.Value.V)
				}
				if at += p.Value.V; p.Total {
					at = p.Value.V
				}
			}
		}
	}
}

func TestClasses(t *testing.T) {
	s := sheetOf(t, "product,amount", []any{"A", 70.0}, []any{"B", 15.0}, []any{"C", 10.0}, []any{"D", 5.0})
	got := s.classes(s.byText(s.rows, "product"), metrics().formula(Measure{Metric: "sales.revenue"}))
	for name, want := range map[string]string{"A": "A", "B": "A", "C": "B", "D": "C"} {
		if got[name].name != want {
			t.Errorf("%s is %s, want %s", name, got[name].name, want)
		}
	}
}

func TestSwitchOfASavedPage(t *testing.T) {
	x, _ := Find("kinh-doanh")
	in := exampleInput(t, x)
	r := Build(x, in)
	for _, v := range []string{"Tất cả", "Website<script>"} {
		r.Views = append(r.Views, View{v, Build(x, in)})
	}
	page := pageOfReport(t, r, Options{})
	if strings.Count(page, `type="radio"`) != 2 || !strings.Contains(page, "#v1:checked~.views") || strings.Contains(page, "data-only=") {
		t.Error("the switch is not there")
	}
}
