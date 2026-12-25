package reports

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"localai/internal/llm"
	"localai/internal/llm/llmtest"
	"localai/internal/report"
	"localai/internal/storage"
)

type told struct {
	mu   sync.Mutex
	list []any
	done chan any // the last event of each piece of work
}

func (l *told) emit(_ string, data any) {
	l.mu.Lock()
	l.list = append(l.list, data)
	l.mu.Unlock()
	switch e := data.(type) {
	case RemarkEvent:
		if e.State != "writing" {
			l.done <- e
		}
	case AssistantEvent:
		if e.State != "working" {
			l.done <- e
		}
	}
}

func (l *told) wait(t *testing.T) any {
	t.Helper()
	select {
	case e := <-l.done:
		return e
	case <-time.After(10 * time.Second):
		t.Fatal("no event came")
		return nil
	}
}

func desk(t *testing.T, m llm.Source) (*Desk, *told) {
	t.Helper()
	store, err := storage.Open(t.Context(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	l := &told{done: make(chan any, 10)}
	if m == nil {
		m = &llmtest.Model{Size: 8000}
	}
	d := New(Options{DB: store.DB, Chat: m, Emit: l.emit, Now: func() time.Time { return time.Date(2026, 12, 24, 9, 0, 0, 0, time.Local) }})
	t.Cleanup(func() { d.Close(); _ = store.Close() })
	return d, l
}

func must[T any](v T, err error) func(*testing.T) T {
	return func(t *testing.T) T {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
}

// noNulls: the page reads lists without asking whether they are there.
func noNulls(t *testing.T, v any, but ...string) {
	t.Helper()
	b, _ := json.Marshal(v)
	for _, m := range regexp.MustCompile(`"(\w+)":null`).FindAllStringSubmatch(string(b), -1) {
		if !slices.Contains(but, m[1]) {
			t.Errorf("%T: %s is null", v, m[1])
		}
	}
}

var detail = Query{Detail: true}

func TestEveryTemplateOpensWithItsSample(t *testing.T) {
	d, _ := desk(t, nil)
	lib := must(d.Templates(t.Context()))(t)
	noNulls(t, lib)
	n := 0
	for _, a := range lib.Areas {
		for _, c := range a.Templates {
			n++
			o := must(d.Sample(t.Context(), c.ID))(t)
			noNulls(t, o)
			if !o.Ready || !o.Sample || c.Icon == "" || len(c.Needs) == 0 {
				t.Errorf("%s: %+v", c.ID, o.Missing)
			}
			p := must(d.View(t.Context(), o.Session, detail))(t)
			noNulls(t, p, "empty")
			if p.HTML == "" || p.Empty != nil || p.Title == "" {
				t.Errorf("%s has no page", c.ID)
			}
			draft := must(d.Draft(t.Context(), c.ID, o.Session))(t)
			noNulls(t, draft, "proposal")
			q := detail
			q.Draft = draft.ID
			if p := must(d.View(t.Context(), o.Session, q))(t); !strings.Contains(p.HTML, `data-b="`+draft.Blocks[0].ID+`"`) {
				t.Errorf("%s: the editor cannot find its blocks", c.ID)
			}
			d.CloseSession(o.Session)
		}
	}
	if n != len(report.Templates()) {
		t.Errorf("%d templates in the library, %d in the app", n, len(report.Templates()))
	}
}

func sales() Sheet {
	return Sheet{"Bán hàng", report.Table{Columns: []string{"Ngày", "Mã đơn", "Kênh", "Tiền hàng", "Thành tiền"}, Rows: [][]any{
		{"2026-11-20", "D1", "Quầy", 100.0, 100.0}, {"2026-12-02", "D2", "Web", 200.0, 180.0}, {"2026-12-03", "D3", "Quầy", 300.0, 300.0}, {"2026-12-05", "D4", "<img src=x>", 400.0, 350.0}}}}
}

func TestAFileOfThePerson(t *testing.T) {
	d, _ := desk(t, nil)
	o := must(d.Open(t.Context(), "kinh-doanh", "ban-hang.xlsx", []Sheet{sales(), {"Ghi chú", report.Table{Columns: []string{"A"}, Rows: [][]any{{"x"}}}}}))(t)
	noNulls(t, o)
	if o.Ready || len(o.Ask) != 1 || o.Ask[0].Role != "amount" || o.Ask[0].Choices[0].Column != "Thành tiền" || !strings.Contains(o.Ask[0].Choices[0].Hint, "nên chọn") || o.Ask[0].Choices[0].Samples[0] != (Sample{"D2", "180"}) {
		t.Fatalf("%+v", o.Ask)
	}
	if _, err := d.Assign(t.Context(), o.Session, "", map[string]string{"amount": "Cột lạ"}, true); !errors.Is(err, ErrColumn) {
		t.Error("a column that is not there", err)
	}
	o = must(d.Assign(t.Context(), o.Session, "", map[string]string{"amount": "Thành tiền", "channel": ""}, true))(t)
	if !o.Ready || slices.ContainsFunc(o.Roles, func(r Role) bool { return r.ID == "channel" && r.Column != "" }) {
		t.Fatalf("%+v", o.Roles)
	}
	p := must(d.View(t.Context(), o.Session, detail))(t)
	if !strings.Contains(p.HTML, "830") || !strings.Contains(p.Notes[0].Text, "«Ghi chú»") || slices.ContainsFunc(p.Dimensions, func(x Dimension) bool { return x.Role == "channel" }) {
		t.Errorf("december makes 830: %+v", p.Notes)
	}
	again := must(d.Open(t.Context(), "san-pham", "thang-sau.xlsx", []Sheet{sales()}))(t)
	if len(again.Ask) != 0 {
		t.Error("asked again for the same columns")
	}
	if again.Ready || again.Missing[0].ID != "product" || !again.Instead[0].Fits || again.Instead[len(again.Instead)-1].Fits {
		t.Errorf("%+v %+v", again.Missing, again.Instead)
	}
	back := must(d.Assign(t.Context(), o.Session, "", map[string]string{"channel": "Kênh"}, false))(t)
	q := Query{Where: map[string][]string{"channel": {"<img src=x>"}}, Detail: true}
	p = must(d.View(t.Context(), back.Session, q))(t)
	if strings.Contains(p.HTML, "<img") || !strings.Contains(p.HTML, "350") {
		t.Error("a cell became a part of the page, or the filter does not work")
	}
	q = Query{Period: "custom", From: "2025-01-01", To: "2025-01-31"}
	p = must(d.View(t.Context(), back.Session, q))(t)
	if p.Empty == nil || p.HTML != "" || len(p.Empty.Nearest) != 2 || p.Empty.First != "2026-11-20" {
		t.Errorf("%+v", p.Empty)
	}
	if _, _, err := d.File(t.Context(), back.Session, q, false); !errors.Is(err, ErrNothing) {
		t.Error("an empty file", err)
	}
	d.CloseSession(o.Session)
	if _, err := d.View(t.Context(), o.Session, detail); !errors.Is(err, ErrClosed) {
		t.Error(err)
	}
}

func TestTheSameFileWithAnotherTemplate(t *testing.T) {
	d, _ := desk(t, nil)
	o := must(d.Open(t.Context(), "san-pham", "ban-hang.xlsx", []Sheet{sales()}))(t)
	draft := must(d.Draft(t.Context(), "san-pham", o.Session))(t)
	now := must(d.Switch(t.Context(), o.Session, "kinh-doanh"))(t)
	if o.Ready || now.Session != o.Session || now.Template.ID != "kinh-doanh" || now.File != o.File || len(now.Missing) != 0 || len(now.Ask) != 1 {
		t.Fatalf("%+v", now)
	}
	must(d.Assign(t.Context(), o.Session, "", map[string]string{"amount": "Thành tiền"}, false))(t)
	if p := must(d.View(t.Context(), o.Session, detail))(t); !strings.Contains(p.HTML, "830") {
		t.Error("the report of the new template")
	}
	if _, err := d.Current(draft.ID); !errors.Is(err, ErrNoDraft) {
		t.Error("a draft for the tables of the template before", err)
	}
	if _, err := d.Switch(t.Context(), o.Session, "la"); !errors.Is(err, ErrGone) {
		t.Error(err)
	}
	if p := must(d.View(t.Context(), o.Session, detail))(t); p.HTML == "" {
		t.Error("a refused switch changed the session")
	}
	x := must(d.Sample(t.Context(), "san-pham"))(t)
	if _, err := d.Switch(t.Context(), x.Session, "kinh-doanh"); !errors.Is(err, ErrSample) {
		t.Error(err)
	}
}

func TestSheetsFindTheirTables(t *testing.T) {
	d, _ := desk(t, nil)
	cols := []string{"Đối tác", "Còn nợ", "Hạn thanh toán"}
	row := func(v float64) report.Table {
		return report.Table{Columns: cols, Rows: [][]any{{"A", v, "2026-12-01"}}}
	}
	o := must(d.Open(t.Context(), "cong-no", "no.xlsx", []Sheet{{"Phải trả T12", row(7)}, {"Phải thu T12", row(5)}, {"Phải thu T11", row(9)}}))(t)
	s, _ := d.session(o.Session)
	if s.at["receivable"] != 1 || s.at["payable"] != 0 {
		t.Errorf("%v", s.at)
	}
	o = must(d.Open(t.Context(), "cong-no", "no.xlsx", []Sheet{{"Tháng 12", row(5)}, {"Tháng 11", row(9)}}))(t)
	if s, _ = d.session(o.Session); len(s.at) != 1 || s.at["receivable"] != 0 {
		t.Errorf("last month was taken for what has to be paid: %v", s.at)
	}
}

func TestSavedPage(t *testing.T) {
	d, _ := desk(t, nil)
	o := must(d.Sample(t.Context(), "kinh-doanh"))(t)
	draft := must(d.Draft(t.Context(), "kinh-doanh", o.Session))(t)
	draft = must(d.Change(draft.ID, report.Change{Op: "switch", Value: "customer"}))(t)
	q := Query{Detail: true, Draft: draft.ID}
	name, page, err := d.File(t.Context(), o.Session, q, false)
	html := string(page)
	if err != nil || !strings.HasSuffix(name, ".html") || strings.Count(html, `type="radio"`) != 6 || !strings.Contains(html, "khách hàng khác, mở app để xem.") || !strings.Contains(html, "dòng chi tiết. Không có dữ liệu nào khác.") {
		t.Errorf("%s %v", name, err)
	}
	for _, bad := range []string{"<script", "http:", "https:", " style=", "data-only=", "data-b="} {
		if strings.Contains(html, bad) {
			t.Errorf("the saved page has %q", bad)
		}
	}
	q.Detail = false
	if _, page, _ = d.File(t.Context(), o.Session, q, true); strings.Contains(string(page), `type="radio"`) || !strings.Contains(string(page), "không có dòng chi tiết") {
		t.Error("a printed page has one view")
	}
	draft = must(d.Change(draft.ID, report.Change{Op: "switch", Value: "period"}))(t)
	if _, page, err = d.File(t.Context(), o.Session, q, false); err != nil || !strings.Contains(string(page), "Tháng 11/2026</label>") {
		t.Error("months to switch between", err)
	}
}

func TestOwnTemplates(t *testing.T) {
	d, _ := desk(t, nil)
	c := must(d.Copy(t.Context(), "kinh-doanh"))(t)
	if c.Source != mine || c.Base != "kinh-doanh" || c.BaseChanged || c.Area != "sales" {
		t.Errorf("%+v", c)
	}
	if two := must(d.Copy(t.Context(), "kinh-doanh"))(t); two.Name == c.Name {
		t.Error("two templates with one name")
	}
	if _, err := d.Rename(t.Context(), "kinh-doanh", "x"); !errors.Is(err, ErrBuiltIn) {
		t.Error(err)
	}
	if err := d.Delete(t.Context(), "kinh-doanh"); !errors.Is(err, ErrBuiltIn) {
		t.Error(err)
	}
	c = must(d.Rename(t.Context(), c.ID, "  Của   tôi "))(t)
	if c.Name != "Của tôi" {
		t.Error(c.Name)
	}
	draft := must(d.Draft(t.Context(), c.ID, ""))(t)
	first := draft.Blocks[0].ID
	draft = must(d.Change(draft.ID, report.Change{Op: "remove", Block: first}))(t)
	if !draft.Changed || !draft.CanUndo || draft.Blocks[0].ID == first {
		t.Error("nothing was taken out")
	}
	draft = must(d.Undo(draft.ID))(t)
	if draft.Changed || draft.Blocks[0].ID != first {
		t.Error("undo")
	}
	must(d.Change(draft.ID, report.Change{Op: "remove", Block: first}))(t)
	must(d.Keep(t.Context(), draft.ID))(t)
	kept := must(d.Find(t.Context(), c.ID))(t)
	base, _ := report.Find("kinh-doanh")
	if len(kept.Blocks) != len(base.Blocks)-1 {
		t.Error("the change was not stored")
	}
	name, file, err := d.Export(t.Context(), c.ID)
	if err != nil || name != "Của tôi.report.json" {
		t.Fatal(name, err)
	}
	in := must(d.Import(t.Context(), file))(t)
	if in.Source != imported || in.ID == c.ID || in.Name != "Của tôi" || in.Base != "kinh-doanh" {
		t.Errorf("%+v", in)
	}
	before := len(must(d.owned(t.Context()))(t))
	if _, err := d.Import(t.Context(), []byte(strings.Replace(string(file), `"format"`, `"onload": 1, "format"`, 1))); !errors.Is(err, report.ErrTemplate) {
		t.Error(err)
	}
	if after := len(must(d.owned(t.Context()))(t)); after != before {
		t.Error("something of a refused file was kept")
	}
	must(d.Restore(t.Context(), c.ID))(t)
	if back := must(d.Find(t.Context(), c.ID))(t); len(back.Blocks) != len(base.Blocks) || back.Name != "Của tôi" {
		t.Error("restored")
	}
	if _, err := d.o.DB.Exec(`UPDATE report_template SET base_body = replace(base_body, 'Sản phẩm bán chạy', 'Cũ') WHERE id = ?`, c.ID); err != nil {
		t.Fatal(err)
	}
	k, _ := d.find(t.Context(), c.ID)
	if now := k.card(); !now.BaseChanged || !slices.Equal(now.News, []string{"Sản phẩm bán chạy"}) {
		t.Errorf("%+v", now)
	}
	if err := d.Delete(t.Context(), c.ID); err != nil {
		t.Error(err)
	}
	if _, err := d.find(t.Context(), c.ID); !errors.Is(err, ErrGone) {
		t.Error(err)
	}
}

func TestADraftOfATemplateOfTheAppIsACopy(t *testing.T) {
	d, _ := desk(t, nil)
	o := must(d.Sample(t.Context(), "bang-bat-ky"))(t)
	draft := must(d.Draft(t.Context(), "bang-bat-ky", o.Session))(t)
	if len(draft.Blocks) < 5 || len(must(d.owned(t.Context()))(t)) != 0 {
		t.Fatal("the general template shows the blocks it chose, and nothing is stored yet")
	}
	c := must(d.Keep(t.Context(), draft.ID))(t)
	if c.Source != mine || c.Base != "bang-bat-ky" {
		t.Errorf("%+v", c)
	}
	if p := must(d.View(t.Context(), o.Session, detail))(t); p.HTML == "" {
		t.Error("the open table goes on with the new template")
	}
	if _, err := d.Change(draft.ID, report.Change{}); !errors.Is(err, ErrNoDraft) {
		t.Error(err)
	}
	if again := must(d.Sample(t.Context(), c.ID))(t); !again.Ready {
		t.Error("an own template has the invented data of its base")
	}
}

func TestRemark(t *testing.T) {
	answers := []string{`{"remark": "Doanh thu là 999.999.999 đồng.", "risks": []}`, `{"remark": "Kỳ này có đơn hàng đều ở các kênh. Lãi 777.123 đồng.", "risks": ["Cần theo dõi đơn đã hủy", "Lỗ 888.123 đồng", "Xem lại giá"]}`}
	m := &llmtest.Model{Size: 8000}
	m.Reply = func(llm.Request) (string, error) { return answers[min(len(m.Asked), len(answers))-1], nil }
	d, l := desk(t, m)
	o := must(d.Sample(t.Context(), "kinh-doanh"))(t)
	q := Query{Detail: true, Where: map[string][]string{}}
	if err := d.WriteRemark(o.Session, q); err != nil {
		t.Fatal(err)
	}
	if e := l.wait(t).(RemarkEvent); e.State != "done" {
		t.Fatalf("%+v", e)
	}
	p := must(d.View(t.Context(), o.Session, Query{Dark: true}))(t)
	if p.Remark != "ready" || !strings.Contains(p.HTML, "đều ở các kênh") || strings.Contains(p.HTML, "777.123") || strings.Contains(p.HTML, "888.123") || !strings.Contains(p.HTML, "<div>Xem lại giá</div>") || strings.Contains(p.HTML, "999.999.999") {
		t.Error("the remark is missing, or has a number nobody computed")
	}
	if p = must(d.View(t.Context(), o.Session, Query{Where: map[string][]string{"channel": {"Website"}}}))(t); p.Remark != "none" || strings.Contains(p.HTML, "đều ở các kênh") {
		t.Error("the remark stands beside other numbers")
	}
	if !strings.Contains(m.Asked[1].Messages[0].Content, "999.999.999") || strings.Contains(m.Asked[0].Messages[0].Content, "Cô Hạnh, ") {
		t.Error("the second try does not know what was wrong")
	}
	broken := &llmtest.Model{Size: 8000, Reply: func(llm.Request) (string, error) { return "", llm.ErrEngine }}
	d, l = desk(t, broken)
	o = must(d.Sample(t.Context(), "kinh-doanh"))(t)
	_ = d.WriteRemark(o.Session, q)
	if e := l.wait(t).(RemarkEvent); e.State != "failed" || e.Code != "engine" {
		t.Errorf("%+v", e)
	}
	o = must(d.Sample(t.Context(), "bien-ban-hop"))(t)
	if err := d.WriteRemark(o.Session, q); !errors.Is(err, ErrNoRemark) {
		t.Error(err)
	}
}

func TestAssistant(t *testing.T) {
	m := &llmtest.Model{Size: 8000, Reply: func(llm.Request) (string, error) { return "Đã đổi biểu đồ thành cột theo tháng.", nil }}
	calls := []llm.Call{{ID: "1", Name: "change_block", Args: `{"n":3,"form":"gauge"}`}, {ID: "2", Name: "change_block", Args: `{"n":3,"form":"column","grain":"month"}`}}
	m.Call = func(llm.Request) *llm.Call {
		if i := len(m.Asked) - 1; i < len(calls) {
			return &calls[i]
		}
		return nil
	}
	d, l := desk(t, m)
	o := must(d.Sample(t.Context(), "kinh-doanh"))(t)
	draft := must(d.Draft(t.Context(), "kinh-doanh", o.Session))(t)
	if err := d.Ask(draft.ID, "", "  "); !errors.Is(err, ErrAsk) {
		t.Error(err)
	}
	ask := func() Draft {
		t.Helper()
		if err := d.Ask(draft.ID, draft.Blocks[2].ID, "đổi biểu đồ này thành cột theo tháng"); err != nil {
			t.Fatal(err)
		}
		if e := l.wait(t).(AssistantEvent); e.State != "done" || e.Text == "" {
			t.Fatalf("%+v", e)
		}
		now := must(d.Current(draft.ID))(t)
		if again := must(d.Current(draft.ID))(t); (again.Proposal == nil) != (now.Proposal == nil) {
			t.Error("looking at a draft changed it")
		}
		return now
	}
	if err := d.Ask(draft.ID, "b-la", "đổi"); err == nil {
		t.Error("a block that is not there was selected")
	}
	got := ask()
	if lines := strings.Split(m.Asked[0].Messages[1].Content, "\n"); !slices.ContainsFunc(lines, func(l string) bool { return strings.HasPrefix(l, "3. ") && strings.Contains(l, "đang chọn") }) || strings.Count(m.Asked[0].Messages[1].Content, "đang chọn") != 1 {
		t.Error("the model does not know which block is selected")
	}
	if got.Proposal == nil || len(got.Proposal.Changes) != 2 || got.Blocks[2].Form != "column" || got.Blocks[2].Grain != "month" || got.Changed {
		t.Fatalf("%+v", got.Proposal)
	}
	if last := m.Asked[1].Messages; !strings.Contains(last[len(last)-1].Content, "chỉ vẽ được dạng") {
		t.Error("the model did not learn what is allowed")
	}
	if _, err := d.Change(draft.ID, report.Change{Op: "hide", Block: got.Blocks[0].ID}); !errors.Is(err, ErrWaiting) {
		t.Error("a change while a proposal waits", err)
	}
	if no := must(d.Accept(draft.ID, false))(t); no.Proposal != nil || no.Blocks[2].Form != "stack" || no.Changed {
		t.Error("given up, and still there")
	}
	m.Asked = nil
	ask()
	if yes := must(d.Accept(draft.ID, true))(t); yes.Blocks[2].Form != "column" || !yes.CanUndo {
		t.Error("kept, and not there")
	}
	if back := must(d.Undo(draft.ID))(t); back.Blocks[2].Form != "stack" {
		t.Error("one undo takes back all of it")
	}
	calls = nil
	m.Reply = func(llm.Request) (string, error) { return "Tôi đã đổi xong rồi.", nil }
	if err := d.Ask(draft.ID, "", "ẩn phần đầu"); err != nil {
		t.Fatal(err)
	}
	if e := l.wait(t).(AssistantEvent); !strings.Contains(e.Text, "chưa đổi gì") {
		t.Error("a claim without a change:", e.Text)
	}
	if strings.Contains(m.Asked[len(m.Asked)-1].Messages[1].Content, "đang chọn") {
		t.Error("nothing was selected")
	}
}

func TestStoppedWorkSaysNothing(t *testing.T) {
	began := make(chan bool, 1)
	d, l := desk(t, slow{began})
	o := must(d.Sample(t.Context(), "kinh-doanh"))(t)
	if err := d.WriteRemark(o.Session, detail); err != nil {
		t.Fatal(err)
	}
	<-began
	if err := d.StopRemark(o.Session); err != nil {
		t.Fatal(err)
	}
	d.Close()
	if len(l.done) != 0 {
		t.Error("an event after the stop")
	}
}

// slow waits until it is stopped.
type slow struct{ began chan bool }

func (s slow) Use(ctx context.Context, _ llm.Role) (llm.Model, func(), error) {
	s.began <- true
	<-ctx.Done()
	return nil, nil, ctx.Err()
}

func TestFilesForTheSecondTable(t *testing.T) {
	d, _ := desk(t, nil)
	ctx := t.Context()
	debts := func(who string, v float64) report.Table {
		return report.Table{Columns: []string{"Đối tác", "Còn nợ", "Hạn thanh toán"}, Rows: [][]any{{who, v, "2026-12-01"}}}
	}
	table := func(o Opened, id string) TableNeed {
		return o.Tables[slices.IndexFunc(o.Tables, func(x TableNeed) bool { return x.ID == id })]
	}
	o := must(d.Open(ctx, "cong-no", "phai-thu.xlsx", []Sheet{{"Trang 1", debts("Lan", 5e6)}}))(t)
	if x := table(o, "payable"); x.Filled || !x.Optional || !table(o, "receivable").Ready {
		t.Fatalf("%+v", o.Tables)
	}
	o = must(d.Add(ctx, o.Session, "payable", "phai-tra.xlsx", []Sheet{{"Ghi chú", report.Table{Columns: []string{"A"}, Rows: [][]any{{"x"}}}}, {"Nợ", debts("Xưởng gỗ", 7e6)}}))(t)
	noNulls(t, o)
	if x := table(o, "payable"); !x.Ready || !x.Added || x.File != "phai-tra.xlsx" || x.Sheet != "Nợ" || o.File != "phai-thu.xlsx" || o.Rows != 1 {
		t.Fatalf("%+v", x)
	}
	if p := must(d.View(ctx, o.Session, detail))(t); !strings.Contains(p.HTML, "Xưởng gỗ") || !strings.Contains(p.HTML, "Lan") {
		t.Error("both files are in the report")
	}
	if _, err := d.Assign(ctx, o.Session, "payable", map[string]string{"partner": "Cột lạ"}, false); !errors.Is(err, ErrColumn) {
		t.Error(err)
	}
	o = must(d.Assign(ctx, o.Session, "payable", map[string]string{"due": ""}, false))(t)
	if x := table(o, "payable"); slices.ContainsFunc(x.Roles, func(r Role) bool { return r.ID == "due" && r.Column != "" }) || !slices.ContainsFunc(o.Roles, func(r Role) bool { return r.ID == "due" && r.Column != "" }) {
		t.Error("an answer about one table changed the other one")
	}
	o = must(d.Remove(ctx, o.Session, "payable"))(t)
	if p := must(d.View(ctx, o.Session, detail))(t); table(o, "payable").Filled || strings.Contains(p.HTML, "Xưởng gỗ") {
		t.Error("the second table is still there")
	}
	for _, id := range []string{"receivable", "la"} {
		if _, err := d.Add(ctx, o.Session, id, "x.csv", []Sheet{sales()}); !errors.Is(err, ErrTable) {
			t.Error(id, err)
		}
	}
	if _, err := d.Assign(ctx, o.Session, "payable", nil, false); !errors.Is(err, ErrTable) {
		t.Error(err)
	}
	x := must(d.Sample(ctx, "cong-no"))(t)
	if _, err := d.Add(ctx, x.Session, "payable", "x.csv", []Sheet{sales()}); !errors.Is(err, ErrSample) {
		t.Error(err)
	}
}

func TestThePeriodBeforeInAFileOfItsOwn(t *testing.T) {
	d, _ := desk(t, nil)
	month := func(m string, v float64) []Sheet {
		return []Sheet{{"T", report.Table{Columns: []string{"Ngày", "Tiền hàng", "Thành tiền"}, Rows: [][]any{{"2026-" + m + "-01", v, v}, {"2026-" + m + "-20", v, v}}}}}
	}
	o := must(d.Open(t.Context(), "kinh-doanh", "t12.xlsx", month("12", 3e6)))(t)
	o = must(d.Assign(t.Context(), o.Session, "", map[string]string{"amount": "Thành tiền"}, false))(t)
	o = must(d.Add(t.Context(), o.Session, report.Earlier, "t11.xlsx", month("11", 2e6)))(t)
	if x := o.Tables[1]; !x.Ready || !slices.ContainsFunc(x.Roles, func(r Role) bool { return r.ID == "amount" && r.Column == "Thành tiền" }) {
		t.Fatalf("%+v", x)
	}
	for _, q := range []Query{{}, {Period: "this_month"}} {
		p := must(d.View(t.Context(), o.Session, q))(t)
		if !strings.Contains(p.HTML, "50%</b>") || p.Compare != "before" || slices.ContainsFunc(p.Compares, func(c Compare) bool { return c.ID == "before" && c.None }) {
			t.Errorf("%q: %+v", q.Period, p.Compares)
		}
	}
	if p := must(d.View(t.Context(), o.Session, Query{Period: "this_month", Compare: "year"}))(t); strings.Contains(p.HTML, "50%</b>") {
		t.Error("compared with days nobody asked for")
	}
}

func TestTheModelGuessesColumnsWithUnusualNames(t *testing.T) {
	m := &llmtest.Model{Size: 8000}
	m.Reply = func(llm.Request) (string, error) {
		return `{"day":"c1","amount":"c2","product":"c3","staff":"c3","quantity":"c1","cost":"c9"}`, nil // one column twice, days for a number and a column that is not there
	}
	d, _ := desk(t, m)
	odd := report.Table{Columns: []string{"Bán hôm nào", "Thu về", "Cái gì", "Trống"}, Rows: [][]any{{"01/12/2026", 120000.0, "Trà đào", nil}, {"02/12/2026", 90000.0, "Cà phê", nil}, {"03/12/2026", 45000.0, "Bánh mì", nil}}}
	o := must(d.Open(t.Context(), "kinh-doanh", "la.xlsx", []Sheet{{"Sheet1", odd}}))(t)
	if o.Ready || !slices.Equal(o.Tables[0].Unknown, odd.Columns[:3]) {
		t.Fatalf("%v %q", o.Ready, o.Tables[0].Unknown)
	}
	got := must(d.Guess(t.Context(), o.Session, ""))(t)
	said := map[string]string{}
	for _, g := range got {
		said[g.Role] = g.Column
	}
	if len(said) != 3 || said["day"] != "Bán hôm nào" || said["amount"] != "Thu về" || said["product"]+said["staff"] != "Cái gì" {
		t.Errorf("%v", said)
	}
	if o = must(d.Assign(t.Context(), o.Session, "", nil, false))(t); o.Ready {
		t.Error("a guess counts before the person agreed")
	}
	_ = must(d.Guess(t.Context(), o.Session, ""))(t)
	if len(m.Asked) != 1 {
		t.Errorf("the model was asked %d times about the same columns", len(m.Asked))
	}
	if o = must(d.Assign(t.Context(), o.Session, "", said, false))(t); !o.Ready {
		t.Errorf("%+v", o.Missing)
	}
	noNulls(t, o)
}
