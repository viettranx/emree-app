package report

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"testing"
	"time"
)

func TestVietnameseFormats(t *testing.T) {
	for got, want := range map[string]string{
		Full(1_250_000, "đ"):      "1.250.000 đ",
		Full(-1_250_000.4, "VND"): "-1.250.000 đ",
		Full(12.5, "%"):           "12,5%",
		Full(48, "đơn"):           "48 đơn",
		Full(-0.2, "đ"):           "0 đ",
		Short(1_250_000_000, "đ"): "1,25 tỷ",
		Short(840_000_000, "đ"):   "840 triệu",
		Short(999_999_600, "đ"):   "1 tỷ",
		Short(12_500_000, "đ"):    "12,5 triệu",
		Short(-3_690_200_000, ""): "-3,69 tỷ",
		Short(950_000, "đ"):       "950.000 đ",
		Short(2_400_000, "lượt"):  "2,4 triệu lượt",
		Short(1.25e12, "đ"):       "1.250 tỷ",
		brief(515_000_000, "đ"):   "515 tr",
		Day("2026-12-24"):         "24/12/2026",
		Day("24/12/2026"):         "24/12/2026",
		Day("thứ sáu tuần sau"):   "thứ sáu tuần sau",
	} {
		if got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}

func TestTemplatesAreWellFormed(t *testing.T) {
	list := Templates()
	if len(list) != 12 {
		t.Fatalf("%d templates", len(list))
	}
	for _, tpl := range list {
		if got, ok := Find(tpl.ID); !ok || got.Name != tpl.Name {
			t.Errorf("%s is not found", tpl.ID)
		}
		for _, f := range tpl.Fields {
			if f.Kind != "text" || f.Title == "" { // the model's part stays flat: short texts, never numbers or groups
				t.Errorf("%s: field %s is a %s", tpl.ID, f.ID, f.Kind)
			}
		}
		if len(tpl.Fields) > 10 {
			t.Errorf("%s asks the model for %d fields", tpl.ID, len(tpl.Fields))
		}
	}
}

func block(t *testing.T, r Report, title string) Block {
	t.Helper()
	for _, b := range r.Blocks {
		if b.Title == title {
			return b
		}
	}
	t.Fatalf("no block %q in %v", title, titles(r))
	return Block{}
}

func titles(r Report) (out []string) {
	for _, b := range r.Blocks {
		out = append(out, b.Kind+":"+b.Title)
	}
	return out
}

func figureOf(t *testing.T, r Report, label string) Figure {
	t.Helper()
	for _, b := range r.Blocks {
		for _, f := range b.Figures {
			if f.Label == label {
				return f
			}
		}
	}
	t.Fatalf("no figure %q", label)
	return Figure{}
}

func TestTotalsNeverLoseRowsSilently(t *testing.T) {
	tpl, _ := Find("kinh-doanh")
	table := Table{Columns: []string{"Tiền", "Ngày", "NV"}, Rows: [][]any{
		{1_000_000.0, "2026-11-03", "Mai"},
		{"2.500.000 đ", "2026-12-01", "Hùng"}, // a text that is a number is read
		{"khoảng hai triệu", "2026-12-02", "Mai"},
		{nil, "2026-12-05", "Mai"}, // an empty cell is nothing, not a mistake
		{-500_000.0, "hôm qua", ""},
	}}
	r := Build(tpl, Input{Today: "2026-12-24", Period: Period{Preset: "all"}, Tables: map[string]Source{"sales": {Table: table, Roles: map[string]string{"amount": "Tiền", "day": "Ngày", "staff": "NV"}}}})
	if f := figureOf(t, r, "Doanh thu"); f.Value.V != 3_000_000 {
		t.Errorf("sum %v", f.Value.V)
	}
	if f := figureOf(t, r, "Số giao dịch"); f.Value.V != 5 {
		t.Errorf("count %v", f.Value.V)
	}
	if note := r.Blocks[0].Note; !strings.Contains(note, "1 dòng có ô «Tiền» không phải là số") {
		t.Errorf("the unreadable row is not told: %q", note)
	}
	chart := block(t, r, "Doanh thu theo thời gian")
	if !strings.Contains(chart.Note, "1 dòng có ô «Ngày» không đọc được ngày") || strings.Contains(chart.Note, "Tiền") {
		t.Errorf("note of the chart: %q", chart.Note) // the day is told here, the amount was told once already
	}
	if got := strings.Join(chart.Labels, " "); got != "T11 T12" {
		t.Errorf("months %q", got)
	}
	groups := block(t, r, "Kết quả theo NV")
	if len(groups.Rows) != 3 || groups.Rows[0][0] != "Hùng" || groups.Rows[1][0] != "Mai" || groups.Rows[2][0] != nameless() {
		t.Errorf("groups %v", groups.Rows) // the row without a name keeps its place in the total
	}
	for _, b := range r.Blocks {
		if b.Kind == KindProgress || strings.Contains(b.Title, "kênh") {
			t.Errorf("block %q needs a column nobody named", b.Title)
		}
	}
}

func TestChangeAgainstThePeriodBefore(t *testing.T) {
	tpl, _ := Find("tai-chinh")
	cash := func(income, cost float64) Source {
		return Source{Table: Table{Columns: []string{"Thu", "Chi"}, Rows: [][]any{{income, nil}, {nil, cost}}}, Roles: map[string]string{"income": "Thu", "expense": "Chi"}}
	}
	before := cash(0, 50)
	before.Roles = nil // the roles of the first table
	r := Build(tpl, Input{Tables: map[string]Source{"cash": cash(200, 80), "previous": before}})
	if f := figureOf(t, r, "Thu trừ chi"); f.Value.V != 120 || f.Previous.V != -50 {
		t.Errorf("net %+v", f)
	}
	var page bytes.Buffer
	if err := Render(&page, r, Options{}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(page.String(), "trước đó 0\u00a0đ") || strings.Contains(page.String(), "Inf") || strings.Contains(page.String(), "NaN") {
		t.Error("a period before of zero is not shown as it is")
	}
	if strings.Contains(page.String(), "Tỷ lệ chi so với thu") && figureOf(t, r, "Tỷ lệ chi so với thu").Previous.OK {
		t.Error("a ratio to an income of zero was computed")
	}
}

func TestAgeingByDueDay(t *testing.T) {
	tpl, _ := Find("cong-no")
	table := Table{Columns: []string{"Khách", "Tiền", "Đã thu", "Hạn"}, Rows: [][]any{
		{"A", 100.0, nil, "2026-12-30"},  // not due
		{"A", 100.0, 40.0, "2026-12-14"}, // 10 days late, 60 left
		{"B", 100.0, nil, "2026-08-01"},  // more than 90 days
		{"B", 100.0, 100.0, "2026-01-01"},
		{"C", 70.0, nil, "sau Tết"},
	}}
	r := Build(tpl, Input{Today: "2026-12-24", Tables: map[string]Source{"receivable": {Table: table, Roles: map[string]string{"partner": "Khách", "amount": "Tiền", "paid": "Đã thu", "due": "Hạn"}}}})
	got := map[string]float64{}
	for _, p := range block(t, r, "Tuổi nợ phải thu").Parts {
		got[p.Label] = p.Value.V
	}
	want := map[string]float64{"Chưa đến hạn": 100, "Quá hạn 1–30 ngày": 60, "Quá hạn trên 90 ngày": 100, "Không rõ hạn": 70}
	if len(got) != len(want) {
		t.Errorf("buckets %v", got)
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s: %v, want %v", k, got[k], v)
		}
	}
	if f := figureOf(t, r, "Còn phải thu"); f.Value.V != 330 {
		t.Errorf("owed %v", f.Value.V)
	}
	if f := figureOf(t, r, "Phải thu đã quá hạn"); f.Value.V != 160 {
		t.Errorf("overdue %v", f.Value.V)
	}
	late := block(t, r, "Khoản phải thu đã quá hạn")
	if len(late.Rows) != 2 || late.Rows[0][len(late.Rows[0])-1] != "Quá hạn 145 ngày" || late.Totals[len(late.Totals)-2] != 160.0 {
		t.Errorf("late rows %v, totals %v", late.Rows, late.Totals)
	}
	for _, b := range r.Blocks {
		if strings.Contains(b.Title, "phải trả") {
			t.Errorf("block %q without its table", b.Title)
		}
	}
}

func TestWhatMattersIsChosenFromAllRows(t *testing.T) {
	tpl, _ := Find("cong-no")
	table := Table{Columns: []string{"Khách", "Số", "Nợ", "Hạn"}}
	for i := range 40 { // the last one is the largest, and far behind what a page or a model gets
		amount := 1_000_000.0
		if i == 39 {
			amount = 74_000_000
		}
		table.Rows = append(table.Rows, []any{fmt.Sprintf("Khách %d", i), fmt.Sprintf("HD%d", i), amount, time.Date(2026, 11, 1+i, 0, 0, 0, 0, time.UTC).Format(time.DateOnly)})
	}
	debts := func(rows [][]any) Report {
		return Build(tpl, Input{Today: "2026-12-24", Tables: map[string]Source{"receivable": {Table: Table{Columns: table.Columns, Rows: rows}, Roles: map[string]string{"partner": "Khách", "doc": "Số", "remaining": "Nợ", "due": "Hạn"}}}})
	}
	r := debts(table.Rows)
	late := block(t, r, "Khoản phải thu đã quá hạn")
	want := []string{"Khoản lớn nhất: Khách 39, HD39, 74.000.000 đ, quá hạn 14 ngày", "Quá hạn lâu nhất: Khách 0, HD0, 1.000.000 đ, quá hạn 53 ngày"}
	if len(late.Key) != 2 || late.Key[0].Text != want[0] || late.Key[1].Text != want[1] || len(late.Rows) != 15 {
		t.Fatalf("%+v", late.Key)
	}
	var page strings.Builder
	if err := Render(&page, r, Options{}); err != nil || !strings.Contains(page.String(), want[0]) {
		t.Error("the page does not say it", err)
	}
	if words := Words(r); !strings.Contains(words, "- "+want[0]) || !strings.Contains(words, "(Chỉ nêu 12 trong 40 dòng)") {
		t.Error(words)
	}
	if few := debts(table.Rows[:3]); len(block(t, few, "Khoản phải thu đã quá hạn").Key) != 0 || strings.Contains(Words(few), "Chỉ nêu") {
		t.Error("three rows need no choice")
	}

	tpl, _ = Find("cong-viec")
	tasks := Table{Columns: []string{"Việc", "Người", "Hạn", "Tình trạng"}, Rows: [][]any{
		{"In tờ rơi", "Lan", "2026-12-20", "Đang làm"}, {"Gia hạn", "Mai", "2026-12-12", "Chưa làm"}, {"Đặt cọc", "Mai", "2026-12-13", "Chưa làm"}, {"Lắp máy", "Hùng", "2026-12-23", "Chưa làm"}, {"Đã xong lâu", "Hùng", "2026-01-01", "Hoàn thành"}}}
	r = Build(tpl, Input{Today: "2026-12-24", Tables: map[string]Source{"tasks": {Table: tasks, Roles: map[string]string{"task": "Việc", "staff": "Người", "due": "Hạn", "status": "Tình trạng"}}}, Fields: map[string]any{"Kế hoạch kỳ tới": "Làm nốt"}})
	if k := block(t, r, "Việc trễ hạn").Key; len(k) != 2 || k[0].Text != "Trễ lâu nhất: Gia hạn, Mai, trễ 12 ngày" || k[1].Text != "Giữ nhiều việc trễ nhất: Mai, 2/4 việc trễ" {
		t.Errorf("%+v", k)
	}
	if !strings.Contains(Words(r), "- In tờ rơi: Lan; 20/12/2026; trễ 4 ngày") {
		t.Error(Words(r))
	}
	if items := block(t, r, "Đề xuất kỳ tới").Items; len(items) != 1 {
		t.Error("a copy of the workflow with the earlier title lost its words")
	}
}

func TestLargeAndEmptyTables(t *testing.T) {
	tpl, _ := Find("kinh-doanh")
	big := Table{Columns: []string{"Khách", "Tiền"}}
	for i := range 5000 {
		big.Rows = append(big.Rows, []any{"Khách " + Plain(float64(i%40), 0), 1000.0})
	}
	roles := map[string]string{"customer": "Khách", "amount": "Tiền"}
	r := Build(tpl, Input{Tables: map[string]Source{"sales": {Table: big, Roles: roles}}})
	rows := block(t, r, "Giao dịch lớn nhất")
	if len(rows.Rows) != 10 || rows.Count != 5000 || rows.Totals[1] != 5_000_000.0 {
		t.Errorf("%d rows of %d, totals %v", len(rows.Rows), rows.Count, rows.Totals)
	}
	top := block(t, r, "Khách hàng mua nhiều nhất")
	if last := top.Rows[len(top.Rows)-1]; len(top.Rows) != 11 || last[0] != "Khác (30 mục)" || last[1] != 3_750_000.0 || top.Totals[1] != 5_000_000.0 {
		t.Errorf("top groups: %v, totals %v", last, top.Totals)
	}
	var page bytes.Buffer
	if err := Render(&page, r, Options{}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(page.String(), "Đang hiện 10/5.000 dòng. Dòng tổng cộng tính cho tất cả các dòng.") {
		t.Error("the page does not say that rows are left out")
	}

	empty := Build(tpl, Input{Tables: map[string]Source{"sales": {Table: Table{Columns: big.Columns}, Roles: roles}}})
	page.Reset()
	if err := Render(&page, empty, Options{}); err != nil {
		t.Fatal(err)
	}
	if f := figureOf(t, empty, "Doanh thu"); f.Value.V != 0 || !strings.Contains(page.String(), "Không có dòng nào.") {
		t.Error("a table without rows")
	}
	if nothing := Build(tpl, Input{}); len(nothing.Blocks) != 0 {
		t.Errorf("blocks from nothing: %v", titles(nothing))
	}
}

func TestFieldsOfTheModel(t *testing.T) {
	tpl, _ := Find("bien-ban-hop")
	r := Build(tpl, Input{Fields: map[string]any{
		"Tóm tắt":   "Chưa rõ", // what the extraction writes when it found nothing
		"decisions": []any{map[string]any{"Nội dung": "Giữ ngày khai trương"}, "- Áp dụng giá mới từ 2026-12-30", 12, nil},
		"open":      "• Ngân sách\n\n- Chưa rõ\n",
		"place":     "Phòng họp",
	}})
	if got := titles(r); strings.Join(got, " ") != "points:Quyết định points:Điểm còn mở" {
		t.Fatalf("blocks %v", got)
	}
	if items := block(t, r, "Quyết định").Items; len(items) != 2 || items[1].Text != "Áp dụng giá mới từ 30/12/2026" {
		t.Errorf("decisions %v", items)
	}
	if items := block(t, r, "Điểm còn mở").Items; len(items) != 1 {
		t.Errorf("open %v", items)
	}
	if len(r.Head.Facts) != 1 || r.Head.Facts[0].Value != "Phòng họp" {
		t.Errorf("facts %v", r.Head.Facts)
	}
}

func TestParseTakesWhatItCanRead(t *testing.T) {
	raw := `{"head":{"title":"Báo cáo  quý\u0000 4","day":5,"extra":true},"zzz":1,"blocks":[
		"not a block",
		{"kind":"figures","figures":[{"label":"Doanh thu","value":"1.250.000 đ","unit":"đ","previous":"n/a"},{"label":7,"value":{"a":1}},{"label":"Trống"}]},
		{"kind":"chart","form":"pie","labels":["A","B"],"series":[{"name":"x","values":[1,"2",null,4]},{"name":"empty","values":["?"]}]},
		{"kind":"table","columns":[{"title":"Tên"},{"title":"Tiền","kind":"money","sum":true}],"rows":[["a",1,"too many"],["b"],[{"x":1},"3"],"row"],"count":"many"},
		{"kind":"share","parts":[{"label":"A","value":5},{"label":"B","value":-2}]},
		{"kind":"points","items":{"text":"wrong shape"}},
		{"kind":"mystery","text":"x"},
		{"kind":"text","text":""}
	]}`
	r, err := Parse([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	if r.Head.Title != "Báo cáo quý 4" || r.Head.Day != "" {
		t.Errorf("head %+v", r.Head)
	}
	if got := titles(r); strings.Join(got, " ") != "figures: chart: table: chart:" {
		t.Fatalf("blocks %v", got)
	}
	if f := r.Blocks[0].Figures; len(f) != 1 || f[0].Value.V != 1_250_000 || f[0].Previous.OK {
		t.Errorf("figures %+v", f)
	}
	if c := r.Blocks[1]; c.Form != "column" || len(c.Series) != 1 || len(c.Series[0].Values) != 2 || c.Series[0].Values[1].V != 2 {
		t.Errorf("chart %+v", c)
	}
	if tb := r.Blocks[2]; len(tb.Rows) != 4 || tb.Rows[1][1] != nil || tb.Rows[2][0] != nil || tb.Totals[1] != 4.0 {
		t.Errorf("table %v totals %v", tb.Rows, tb.Totals)
	}
	if bars := r.Blocks[3]; bars.Form != "bar" || len(bars.Labels) != 2 {
		t.Errorf("a whole with a negative part: %+v", bars)
	}
	for _, bad := range []string{``, `[1]`, `"x"`, `{"head":`, strings.Repeat(" ", MaxBytes+1)} {
		if _, err := Parse([]byte(bad)); err == nil {
			t.Errorf("%.20q was taken", bad)
		}
	}
}

func TestLimits(t *testing.T) {
	var r Report
	for range maxBlocks + 5 {
		r.Blocks = append(r.Blocks, Block{Kind: KindText, Text: strings.Repeat("ă", maxText+50)})
	}
	b := Block{Kind: KindFigures}
	for range 20 {
		b.Figures = append(b.Figures, Figure{Label: strings.Repeat("x", 900), Value: N(1)})
	}
	table := Block{Kind: KindTable, Columns: make([]Column, 40), Rows: make([][]any, maxRows+7)}
	r.Blocks[0], r.Blocks[1] = b, table
	r = r.clean()
	if len(r.Blocks) != maxBlocks || len([]rune(r.Blocks[2].Text)) > maxText+1 {
		t.Error("blocks or text over the limit")
	}
	if f := r.Blocks[0]; len(f.Figures) != maxFigures || len([]rune(f.Figures[0].Label)) > maxTitle+1 || !strings.Contains(f.Note, "Còn 8 số liệu") {
		t.Errorf("figures: %d, note %q", len(f.Figures), f.Note)
	}
	if tb := r.Blocks[1]; len(tb.Columns) != maxColumns || len(tb.Rows) != maxRows || tb.Count != maxRows+7 {
		t.Errorf("table %d×%d of %d", len(tb.Columns), len(tb.Rows), tb.Count)
	}
}

const attack = `"><script>alert(1)</script><img src=x onerror=alert(2)> </style><style>*{display:none}</style> [x](javascript:alert(3)) <a href="https://example.com">x</a> ' onload='x`

// everywhere puts one text into every place of a report that holds a text.
func everywhere(s string) Report {
	n := N(-12.5)
	return Report{
		Notices: []Notice{{Check: s, Outcome: s, Text: s, Choices: []Choice{{Column: s, Samples: []string{s}}}}}, Methods: []Explained{{Name: s, About: s}},
		Head: Head{Title: s, Subtitle: s, Organisation: s, Period: s, Compare: s, PreparedBy: s, Day: s, Facts: []Fact{{s, s}}},
		Blocks: []Block{
			{Kind: KindFigures, Title: s, Note: s, Compare: s, Figures: []Figure{{Label: s, Value: n, Unit: s, Previous: N(0), Hint: s}, {Label: s, Text: s}}},
			{Kind: KindChart, Title: s, Unit: s, Form: s, Labels: []string{s, s + "2"}, Series: []Series{{Name: s, Values: []Num{n, N(3)}}, {Name: s, Values: []Num{N(1), n}}}},
			{Kind: KindChart, Title: s, Form: "line", Labels: []string{s, "b", "c"}, Series: []Series{{Name: s, Values: []Num{n, N(3), N(0)}}}},
			{Kind: KindChart, Title: s, Form: "bar", Unit: s, Labels: []string{s, "b"}, Series: []Series{{Values: []Num{n, N(3)}}}},
			{Kind: KindChart, Title: s, Labels: []string{s}, Series: []Series{{Name: s, Values: []Num{n}}}},
			{Kind: KindShare, Title: s, Unit: s, Parts: []Part{{Label: s, Value: N(2), Tone: s}, {Label: s, Value: N(3)}}},
			{Kind: KindAgeing, Title: s, Parts: []Part{{Label: s, Value: N(2), Tone: Neutral, Count: 2}, {Label: s, Value: N(3)}}},
			{Kind: KindProgress, Title: s, Unit: s, Parts: []Part{{Label: s, Value: N(250), Target: N(100)}, {Label: s, Value: n}}},
			{Kind: KindTable, Title: s, Columns: []Column{{Title: s, Kind: s}, {Title: s, Kind: ColStatus, Tones: map[string]string{s: s}}, {Title: s, Kind: ColMoney, Sum: true}, {Title: s, Kind: ColDay}},
				Rows: [][]any{{s, s, s, s}, {true, "Xong", 5.0, "2026-01-02"}}, Totals: []any{s, nil, 1.0, nil}},
			{Kind: KindPoints, Title: s, Tone: s, Items: []Item{{Text: s, Detail: s, Tone: s}}},
			{Kind: KindTasks, Title: s, Items: []Item{{Text: s, Who: s, Due: s, Done: true}, {Text: s, Due: "2020-01-01"}}},
			{Kind: KindTimeline, Title: s, Items: []Item{{Text: s, When: s, Who: s, Detail: s, Tone: Bad}}},
			{Kind: KindText, Title: s, Text: "# " + s + "\n\n- **" + s + "**\n- *" + s + "*\n\n1. " + s + "\n\n" + s},
			{Kind: KindNote, Text: s},
			{Kind: KindSignatures, Signers: []Signer{{Role: s, Name: s}}},
			{Kind: s, Title: s, Text: s},
		},
	}
}

var (
	tagPattern   = regexp.MustCompile(`<[a-zA-Z/!][^>]*>`)
	stylePattern = regexp.MustCompile(`(?s)<style>(.*?)</style>`)
	policy       = regexp.MustCompile(`Content-Security-Policy" content="([^"]*)"`)
)

// tags returns the tags of a page with what the report put into them taken out, so that two pages can be compared.
func tags(page string) string {
	return strings.Join(tagPattern.FindAllString(stylePattern.ReplaceAllString(page, ""), -1), "")
}

func TestDataCannotChangeThePage(t *testing.T) {
	render := func(r Report, o Options) string {
		var b bytes.Buffer
		if err := Render(&b, r, o); err != nil {
			t.Fatal(err)
		}
		return b.String()
	}
	tame := strings.NewReplacer("<", "x", ">", "x", `"`, "x", "'", "x").Replace(attack) // as long, with the same words, and nothing that opens or closes a tag
	plain, hostile := render(everywhere(tame), Options{Footer: tame}), render(everywhere(attack), Options{Footer: attack, Accent: `red}</style><script>alert(4)</script>`})
	// The same report with harmless words has the same tags with the same attributes: the attack added none. Titles and labels hold the
	// report's words, so the values of those are left out of the comparison; classes and links are compared as they are.
	words := regexp.MustCompile(`(title|aria-label|content)="[^"]*"`)
	clean := func(page string) string { return words.ReplaceAllString(tags(page), `$1=""`) }
	if a, b := clean(plain), clean(hostile); a != b {
		for i := range min(len(a), len(b)) {
			if a[i] != b[i] {
				t.Fatalf("the tags differ at %d:\n%s\n%s", i, a[max(0, i-200):min(len(a), i+200)], b[max(0, i-200):min(len(b), i+200)])
			}
		}
		t.Fatalf("the tags differ in length: %d and %d", len(a), len(b))
	}
	for _, page := range []string{plain, hostile} {
		if n := len(stylePattern.FindAllString(page, -1)); n != 1 {
			t.Fatalf("%d style elements", n)
		}
		for _, banned := range []string{"<script", "<img", "<a ", "<link", "<iframe", "<form", "<object", "<base", "<meta http-equiv=\"refresh", "@import", "url("} {
			if strings.Contains(page, banned) {
				t.Errorf("the page has %q", banned)
			}
		}
		for _, banned := range []string{` style=`, ` src=`, ` on[a-z]+=`, `https?:`, `javascript:`} { // in a tag, outside the words of the report
			if regexp.MustCompile(banned).MatchString(clean(page)) {
				t.Errorf("a tag of the page has %q", banned)
			}
		}
		for _, href := range regexp.MustCompile(`href="([^"]*)"`).FindAllStringSubmatch(page, -1) {
			if !strings.HasPrefix(href[1], "#i-") || strings.ContainsAny(href[1], "/:") {
				t.Errorf("a link to %q", href[1])
			}
		}
		// The policy allows exactly the one style of the page and nothing else.
		sum := sha256.Sum256([]byte(stylePattern.FindStringSubmatch(page)[1]))
		want := "default-src &#39;none&#39;; style-src &#39;sha256-" + strings.ReplaceAll(base64.StdEncoding.EncodeToString(sum[:]), "+", "&#43;") + "&#39;; base-uri &#39;none&#39;; form-action &#39;none&#39;"
		if got := policy.FindStringSubmatch(page); got == nil || got[1] != want {
			t.Errorf("policy %q, want %q", got, want)
		}
	}
	if !strings.Contains(hostile, "--mark-light:"+usualAccent) {
		t.Error("a colour that is none was taken")
	}
	if page := render(Report{}, Options{Accent: "#ffee00"}); !strings.Contains(page, "<title>Báo cáo</title>") || strings.Contains(page, `class="blocks"`) || strings.Contains(page, "-light:#ffee00") {
		t.Error("an empty report, or a colour too pale to read on white")
	}
}

func TestWhatIsMissingLeavesNoTrace(t *testing.T) {
	r := Report{Blocks: []Block{
		{Kind: KindFigures, Title: "Không có số", Figures: []Figure{{Label: "Trống"}}},
		{Kind: KindChart, Title: "Không có điểm", Labels: []string{"a"}, Series: []Series{{Values: []Num{{}}}}},
		{Kind: KindPoints, Title: "Không có ý", Half: true, Items: []Item{{Text: " "}}},
		{Kind: KindPoints, Title: "Một mình", Half: true, Items: []Item{{Text: "x"}}},
		{Kind: KindTable, Title: "Bảng", Columns: []Column{{Title: "A"}, {Title: "B", Kind: ColNumber}}, Rows: [][]any{{"x", nil}}},
		{Kind: KindPoints, Title: "Trái", Half: true, Items: []Item{{Text: "x"}}},
		{Kind: KindPoints, Title: "Phải", Half: true, Items: []Item{{Text: "x"}}},
		{Kind: KindPoints, Title: "Thừa", Half: true, Items: []Item{{Text: "x"}}},
	}}
	var b bytes.Buffer
	if err := Render(&b, r, Options{}); err != nil {
		t.Fatal(err)
	}
	page := b.String()
	for _, gone := range []string{"Không có", "<h1>", `class="facts"`, `class="foot"`, "<tfoot>"} {
		if strings.Contains(page, gone) {
			t.Errorf("the page has %q", gone)
		}
	}
	spans := regexp.MustCompile(`class="block card (full|first|second)`).FindAllStringSubmatch(page, -1)
	got := ""
	for _, s := range spans {
		got += s[1] + " "
	}
	if got != "full full first second full " { // a half block alone takes the whole line
		t.Errorf("spans %q", got)
	}
}

func TestReportSurvivesJSON(t *testing.T) {
	tpl, _ := Find("cong-viec")
	r := Build(tpl, workInput())
	raw, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	back, err := Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	var a, b bytes.Buffer
	if Render(&a, r, Options{}) != nil || Render(&b, back, Options{}) != nil || a.String() != b.String() {
		t.Error("a stored report draws another page")
	}
	if strings.Contains(string(raw), `"value":null`) || strings.Contains(string(raw), `"previous"`) && !strings.Contains(a.String(), "so với") {
		t.Error("missing numbers are written out")
	}
}

func TestSmallMarkdown(t *testing.T) {
	got := marked("## Tiêu đề\nDòng **đậm** và *nghiêng*\ndòng hai\n\n- một\n- hai\n1. ba\n\n2 * 3 * 4 = 24")
	if len(got) != 5 || got[0].Tag != "h3" || got[1].Tag != "p" || !got[1].Spans[1].Bold || !got[1].Spans[3].Italic || !got[1].Spans[4].Break ||
		got[2].Tag != "ul" || len(got[2].Items) != 2 || got[3].Tag != "ol" || len(got[4].Spans) != 1 {
		t.Errorf("%+v", got)
	}
}

func TestSpendingOverTheBudgetIsBad(t *testing.T) {
	tpl, _ := Find("ngan-sach")
	src := Source{Table: Table{Columns: []string{"Khoản", "Ngân sách", "Thực chi"}, Rows: [][]any{{"Đi lại", 100.0, 150.0}, {"Lương", 100.0, 90.0}}},
		Roles: map[string]string{"category": "Khoản", "budget": "Ngân sách", "actual": "Thực chi"}}
	r := Build(tpl, Input{Today: "2026-12-24", Tables: map[string]Source{"budget": src}})
	for _, p := range block(t, r, "Tỷ lệ đã dùng theo khoản").Parts {
		if (p.Tone == Bad) != (p.Label == "Đi lại") {
			t.Errorf("%+v", p)
		}
	}
}

func TestReturnsHangUnderAStack(t *testing.T) {
	b := Block{Kind: KindChart, Form: "stack", Labels: []string{"a", "b"}, Series: []Series{{Name: "x", Values: []Num{N(10), N(-4)}}, {Name: "y", Values: []Num{N(5), N(-6)}}}}
	c, ok := b.clean()
	if !ok || c.Form != "stack" {
		t.Fatalf("%v %q", ok, c.Form)
	}
	v := view(c, Head{}, Options{})
	if low := v.Plot.Ticks[0].Label; low != "-10" {
		t.Errorf("the lowest line says %s", low)
	}
	if n := len(v.Plot.Slots[1].Marks); n != 2 {
		t.Errorf("%d parts below zero", n)
	}
}

func TestTilesLeaveALargeRestOut(t *testing.T) {
	long := "Bàn làm việc gỗ công nghiệp chống trầy xuất khẩu"
	b := Block{Kind: KindShare, Form: "tree", Parts: []Part{{Label: long, Value: N(30)}, {Label: "Kệ", Value: N(20)}, {Label: "Khác (385 mục)", Value: N(50)}}}
	c, _ := b.clean()
	v := view(c, Head{}, Options{})
	if len(v.Tree) != 2 || !strings.HasPrefix(v.Note, "385 mục khác: 50") || len(v.Twin.Rows) != 3 {
		t.Errorf("%d tiles, %q, %d rows", len(v.Tree), v.Note, len(v.Twin.Rows))
	}
	name := ""
	for _, l := range v.Tree[0].Name {
		name += l.Text + " "
	}
	if strings.TrimSpace(name) != long {
		t.Errorf("the name of a tile is %q", name)
	}
}

func TestInitialsAreOfPeople(t *testing.T) {
	for label, want := range map[string]string{"Nguyễn Thị Mai": "TM", "Công ty Minh Phát": "", "Khách 12": ""} {
		v := blockView{Bars: []barView{{Label: label}}}
		if v.monograms(); v.Bars[0].Mono != want {
			t.Errorf("%s: %q", label, v.Bars[0].Mono)
		}
	}
}
