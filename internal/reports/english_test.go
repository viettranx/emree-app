package reports

import (
	"encoding/json"
	"html"
	"regexp"
	"slices"
	"strings"
	"testing"

	"localai/internal/lang"
	"localai/internal/llm"
	"localai/internal/llm/llmtest"
	"localai/internal/report"
)

func useEnglish(t *testing.T) {
	t.Helper()
	lang.Set(lang.English)
	t.Cleanup(func() {
		lang.Set(lang.Vietnamese)
		if left := lang.Missing(); len(left) > 0 {
			t.Errorf("without English: %q", left)
		}
	})
}

var (
	unseen = regexp.MustCompile(`(?s)<style.*?</style>`)
	people = regexp.MustCompile(`Nguyễn Thu Hà|Trần Minh Đức|Lê Bảo Ngọc|Phạm Quốc Huy|Vũ Khánh Linh|Đặng Hoài Nam|Bùi Thảo Vy|Hồ Gia Bảo|Ngô Thanh Tâm|Đỗ Hải Yến|Lý Nhật Minh|Mai Anh Thư|M[rs]\. \pL+|MĐ`)
	money  = regexp.MustCompile(`đ(?:ồng)?(?:[^\p{L}]|$)`)
	unit   = regexp.MustCompile(`"unit":"[^"]*"`) // inside a template: it is put into words with the number
	marks  = regexp.MustCompile(`(?i)[^<>\n"]*[ăâđêôơưàáảãạằắẳẵặầấẩẫậèéẻẽẹềếểễệìíỉĩịòóỏõọồốổỗộờớởỡợùúủũụừứửữựỳýỷỹỵ][^<>\n"]*`)
)

func allEnglish(t *testing.T, name string, v any) {
	t.Helper()
	text, ok := v.(string)
	if !ok {
		var b strings.Builder
		e := json.NewEncoder(&b)
		e.SetEscapeHTML(false)
		if err := e.Encode(v); err != nil {
			t.Fatal(err)
		}
		text = b.String()
	}
	text = unseen.ReplaceAllString(html.UnescapeString(strings.ReplaceAll(text, `\n`, "\n")), "")
	text = money.ReplaceAllString(people.ReplaceAllString(unit.ReplaceAllString(text, ""), ""), " ")
	if l := marks.FindAllString(text, -1); len(l) > 0 {
		t.Errorf("%s is not English: %q", name, l[:min(5, len(l))])
	}
}

func TestEverySampleIsEnglish(t *testing.T) {
	d, _ := desk(t, nil)
	useEnglish(t)
	lib := must(d.Templates(t.Context()))(t)
	allEnglish(t, "library", lib)
	for _, a := range lib.Areas {
		for _, c := range a.Templates {
			o := must(d.Sample(t.Context(), c.ID))(t)
			allEnglish(t, c.ID, o)
			if !o.Ready || o.File != "Sample data" {
				t.Errorf("%s: %+v", c.ID, o.Missing)
			}
			allEnglish(t, c.ID, must(d.View(t.Context(), o.Session, detail))(t))
			for _, print := range []bool{true, false} {
				name, page, err := d.File(t.Context(), o.Session, detail, print)
				if err != nil {
					t.Fatal(err)
				}
				allEnglish(t, c.ID, name)
				allEnglish(t, c.ID, string(page))
			}
			allEnglish(t, c.ID, must(d.Draft(t.Context(), c.ID, o.Session))(t))
			d.CloseSession(o.Session)
		}
	}
}

func TestACopyIsNotChangedByTheLanguage(t *testing.T) {
	d, _ := desk(t, nil)
	vi := must(d.Copy(t.Context(), "kinh-doanh"))(t)
	useEnglish(t)
	en := must(d.Copy(t.Context(), "kinh-doanh"))(t)
	if en.Name != "Sales results (my version)" || must(d.Copy(t.Context(), "kinh-doanh"))(t).Name != "Sales results (my version 2)" {
		t.Error(en.Name)
	}
	_, file, err := d.Export(t.Context(), en.ID)
	if err != nil {
		t.Fatal(err)
	}
	in := must(d.Import(t.Context(), file))(t)
	for _, code := range []string{lang.English, lang.Vietnamese} {
		lang.Set(code)
		for id, title := range map[string]string{vi.ID: "Doanh thu theo thời gian", en.ID: "Revenue over time", in.ID: "Revenue over time"} {
			k := must(d.find(t.Context(), id))(t)
			if c := k.card(); c.BaseChanged || len(c.News) > 0 {
				t.Errorf("%s: only the language is another one: %+v", code, c)
			}
			if !slices.ContainsFunc(k.Blocks, func(s report.Step) bool { return s.Title == title }) {
				t.Errorf("%s: a copy keeps its language, no %q", code, title)
			}
		}
	}
	lang.Set(lang.English)
	if _, err := d.o.DB.Exec(`UPDATE report_template SET base_body = replace(base_body, 'Sản phẩm bán chạy', 'Cũ') WHERE id = ?`, vi.ID); err != nil {
		t.Fatal(err)
	}
	k := must(d.find(t.Context(), vi.ID))(t)
	if c := k.card(); !c.BaseChanged || !slices.Equal(c.News, []string{"Best-selling products"}) {
		t.Errorf("%+v", c)
	}
}

func TestAnOpenTableFollowsTheLanguage(t *testing.T) {
	d, _ := desk(t, nil)
	file := must(d.Open(t.Context(), "kinh-doanh", "a.xlsx", []Sheet{sales()}))(t)
	must(d.Assign(t.Context(), file.Session, "", map[string]string{"amount": "Thành tiền"}, false))(t)
	sample := must(d.Sample(t.Context(), "kinh-doanh"))(t)
	useEnglish(t)
	if p := must(d.View(t.Context(), file.Session, detail))(t); p.Title != "Sales report" || !strings.Contains(p.HTML, "830 đ") && !strings.Contains(p.HTML, `830<`) {
		t.Errorf("what the person said has to stay: %s", p.Title)
	}
	allEnglish(t, "sample", must(d.View(t.Context(), sample.Session, detail))(t))
	lang.Set(lang.Vietnamese)
	if p := must(d.View(t.Context(), sample.Session, detail))(t); p.Title == "Sales report" || p.File != "Số liệu mẫu" {
		t.Error(p.Title, p.File)
	}
}

func TestSheetsFindTheirTablesInBothLanguages(t *testing.T) {
	d, _ := desk(t, nil)
	table := func(who string) report.Table {
		return report.Table{Columns: []string{"Partner", "Due date", "Balance due"}, Rows: [][]any{{who, "2026-12-01", 100.0}}}
	}
	check := func() {
		for _, names := range [][2]string{{"Payables", "Receivables"}, {"Phải trả", "Phải thu"}} {
			o := must(d.Open(t.Context(), "cong-no", "a.xlsx", []Sheet{{names[0], table("A")}, {names[1], table("B")}}))(t)
			if o.Tables[0].Sheet != names[1] || o.Tables[1].Sheet != names[0] {
				t.Errorf("%s: %q and %q", lang.Code(), o.Tables[0].Sheet, o.Tables[1].Sheet)
			}
		}
	}
	check()
	useEnglish(t)
	check()
}

// says is a model that gives these answers one after the other.
func says(size int, answers ...llm.Answer) *llmtest.Model {
	at := 0
	m := &llmtest.Model{Size: size}
	m.Call = func(llm.Request) *llm.Call {
		if len(answers[at].Calls) == 0 {
			return nil
		}
		at++
		return &answers[at-1].Calls[0]
	}
	m.Reply = func(llm.Request) (string, error) { at++; return answers[at-1].Text, nil }
	return m
}

func TestTheAssistantInEnglish(t *testing.T) {
	call := func(name, args string) llm.Answer {
		return llm.Answer{Calls: []llm.Call{{ID: "1", Name: name, Args: args}}}
	}
	m := says(16000,
		call("change_block", `{"n":3,"form":"line","grain":"month","half":false}`), call("move_block", `{"n":4,"to":1}`), call("hide_block", `{"n":2}`), call("set_period", `{"period":"last_month"}`),
		call("change_block", `{"n":3,"form":"tree"}`), llm.Answer{Text: "Revenue over time is a line now."},
		llm.Answer{Text: "I've changed the chart."}, llm.Answer{Text: "I haven't changed anything, the chart is hidden."},
	)
	d, l := desk(t, m)
	useEnglish(t)
	draft := must(d.Draft(t.Context(), "kinh-doanh", ""))(t)
	ask := func() AssistantEvent {
		if err := d.Ask(draft.ID, draft.Blocks[2].ID, "Make it a line"); err != nil {
			t.Fatal(err)
		}
		return l.wait(t).(AssistantEvent)
	}
	if e := ask(); e.State != "done" || e.Text != "Revenue over time is a line now." {
		t.Fatalf("%+v", e)
	}
	p := must(d.Current(draft.ID))(t)
	allEnglish(t, "draft", p)
	if want := []string{"“Revenue over time”: change to a line", "“Revenue over time”: split over time by month", "“Revenue over time”: full page wide", "Move “Share by sales channel” to place 1", "Hide “Key figures”", "Default period: Last month"}; !slices.Equal(p.Proposal.Changes, want) {
		t.Errorf("%q", p.Proposal.Changes)
	}
	must(d.Accept(draft.ID, false))(t)
	if e := ask(); !strings.HasPrefix(e.Text, "I haven't changed anything. Tell me") {
		t.Error("a claim that is not true", e.Text)
	}
	if e := ask(); e.Text != "I haven't changed anything, the chart is hidden." {
		t.Error("this is no claim", e.Text)
	}
	for _, r := range m.Asked {
		allEnglish(t, "request", r)
	}
	for _, c := range []report.Change{{Op: "form", Block: draft.Blocks[2].ID, Value: "tree"}, {Op: "filters", Value: "x"}, {Op: "period", Value: "x"}, {Op: "title", Block: draft.Blocks[2].ID}, {Op: "x"}} {
		if _, err := d.Change(draft.ID, c); err == nil {
			t.Errorf("%s was taken", c.Op)
		} else {
			allEnglish(t, c.Op, err.Error())
		}
	}
}

func TestTheModelIsAskedInEnglish(t *testing.T) {
	m := says(8000,
		llm.Answer{Text: `{"remark":"Revenue was 830 đ. It was 777 đ before."}`}, llm.Answer{Text: `{"remark":"Revenue was 830 đ. It was 777 đ before."}`}, llm.Answer{Text: `{"customer":"c1"}`},
	)
	d, l := desk(t, m)
	useEnglish(t)
	s := Sheet{"Data", report.Table{Columns: []string{"Date", "Amount", "Whom"}, Rows: [][]any{{"2026-12-02", 330.0, "Lan"}, {"2026-12-03", 500.0, "Hoa"}}}}
	o := must(d.Open(t.Context(), "kinh-doanh", "a.xlsx", []Sheet{s}))(t)
	if err := d.WriteRemark(o.Session, detail); err != nil {
		t.Fatal(err)
	}
	if e := l.wait(t).(RemarkEvent); e.State != "done" {
		t.Fatalf("%+v", e)
	}
	if p := must(d.View(t.Context(), o.Session, detail))(t); !strings.Contains(p.HTML, "Revenue was 830 đ.") || strings.Contains(p.HTML, "777") {
		t.Error("the remark holds what stands in the figures and nothing else")
	}
	got := must(d.Guess(t.Context(), o.Session, "sales"))(t)
	if len(got) != 1 || got[0].Name != "Customer" || got[0].Column != "Whom" {
		t.Errorf("%+v", got)
	}
	for i, r := range m.Asked {
		ask := r.Messages[0].Content
		if i == 2 { // the names of a column may be in both languages
			ask, _, _ = strings.Cut(ask, "\n- ")
		}
		allEnglish(t, "request", ask)
	}
}
