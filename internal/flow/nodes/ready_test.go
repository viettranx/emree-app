package nodes

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"os"
	"slices"
	"strings"
	"testing"

	"localai/internal/flow"
	"localai/internal/llm"
	"localai/internal/parsers"
	"localai/internal/report"
)

func worker() *parsers.Worker {
	return &parsers.Worker{Program: os.Args[0], Args: []string{"worker"}, Limits: parsers.DefaultLimits}
}

// allNodes are the nodes of the app, with fakes for everything that needs a model.
func allNodes(model func(system, user string, schema bool) string) ([]flow.Definition, *fakeTranslator) {
	m := fakeModel(8192, nil)
	m.Reply = func(r llm.Request) (string, error) {
		return model(r.Messages[0].Content, r.Messages[1].Content, r.Schema != nil), nil
	}
	f := &fakeTranslator{}
	l := &fakeListener{said: []string{"chào các bạn hôm nay mình giới thiệu máy pha cà phê", "giá là ba triệu"}}
	return slices.Concat(Reports(nil), WithPrinter(fakePrinter{}), WithSound(l), WithModels(m), WithTranslation(f), WithPictures(&fakePainter{}, worker())), f
}

func (b bench) word(run, node string) (string, string) {
	b.t.Helper()
	name, file := b.made(run, node)
	text, err := worker().Plain(b.t.Context(), parsers.DOCX, file)
	if err != nil {
		b.t.Fatal(err)
	}
	return name, text
}

// sheets writes the rows of each sheet shortly, with its name in front.
func (b bench) sheets(run, node string) (out []string) {
	b.t.Helper()
	_, file := b.made(run, node)
	list, err := worker().Sheets(b.t.Context(), file)
	if err != nil {
		b.t.Fatal(err)
	}
	for _, s := range list {
		text := s.Name + ":"
		for _, r := range s.Rows {
			var cells []string
			for _, c := range r.Cells {
				cells = append(cells, cellText(c))
			}
			text += " " + strings.Join(cells, ",") + ";"
		}
		out = append(out, text)
	}
	return out
}

func has(t *testing.T, text string, parts ...string) {
	t.Helper()
	for _, p := range parts {
		if !strings.Contains(text, p) {
			t.Errorf("%q is missing in\n%s", p, text)
		}
	}
}

func TestReadyWorkflowsAreInOrder(t *testing.T) {
	list, err := Ready()
	if err != nil {
		t.Fatal(err)
	}
	all, _ := allNodes(nil)
	r := registry(t, all...)
	forms := map[string]bool{}
	for _, m := range r.Manifests() {
		forms[m.Type] = m.Can.Form
	}
	files, _ := readyFiles.ReadDir("ready")
	if len(files) != len(list) {
		t.Error("a workflow is not in the list")
	}
	groups := map[string]bool{"Văn phòng": true, "Bảng tính": true, "Nội dung và marketing": true}
	for _, w := range list {
		if _, problems := r.Check(w); len(problems) > 0 {
			t.Errorf("%s: %+v", w.ID, problems)
		}
		if w.Name == "" || w.About == "" || w.Icon == "" || !groups[w.Group] || w.Base != "" {
			t.Errorf("%s: %q %q %q", w.ID, w.Name, w.Group, w.Base)
		}
		place, asked := map[string][2]float64{}, 0
		for i, n := range w.Nodes {
			place[n.ID] = n.Pos
			kind, _, _ := strings.Cut(n.Type, "@")
			if forms[kind] {
				asked++
			}
			for _, o := range w.Nodes[:i] {
				if math.Abs(n.Pos[0]-o.Pos[0]) < 240 && math.Abs(n.Pos[1]-o.Pos[1]) < 146 {
					t.Errorf("%s: %s covers %s", w.ID, n.ID, o.ID)
				}
			}
		}
		if asked == 0 || asked > 5 {
			t.Errorf("%s asks for %d things", w.ID, asked)
		}
		for _, e := range w.Edges {
			if place[e.From][0] >= place[e.To][0] {
				t.Errorf("%s: the wire %v does not go to the right", w.ID, e)
			}
		}
	}
}

type fakePrinter struct{}

func (fakePrinter) PDF(_ context.Context, name string, file []byte) ([]byte, error) {
	return []byte("%PDF-" + name + string(file)), nil
}

func TestFilesToPDF(t *testing.T) {
	all, _ := allNodes(nil)
	b := readyBench(t, all...)
	run := b.runs("files-to-pdf", `{"files":[`+b.file("Báo giá.v2.txt", []byte("12 ghế"))+`]}`)
	b.until(run, "done")
	if name, file := b.made(run, "show"); name != "Báo giá.v2.pdf" || string(file) != "%PDF-Báo giá.v2.txt12 ghế" {
		t.Error(name, string(file))
	}
}

func TestSummarizeDocuments(t *testing.T) {
	all, _ := allNodes(func(_, user string, _ bool) string {
		if strings.Contains(user, "nghỉ Tết") {
			return "Nghỉ từ 14/02."
		}
		return "Mua 12 ghế."
	})
	b := readyBench(t, all...)
	run := b.runs("summarize-documents", `{"files":[`+b.file("thông báo.txt", []byte("Lịch nghỉ Tết từ 14/02"))+`,`+b.file("mua.md", []byte("Mua 12 ghế"))+`]}`)
	b.until(run, "done")
	name, file := b.made(run, "show")
	if !strings.HasSuffix(name, ".md") {
		t.Error(name)
	}
	has(t, string(file), "## thông báo.txt\n\nNghỉ từ 14/02.", "## mua.md\n\nMua 12 ghế.")
}

func TestCompareDocuments(t *testing.T) {
	all, _ := allNodes(func(_, user string, _ bool) string {
		switch {
		case strings.Contains(user, "| Bản cũ | Bản mới |"):
			return `{"Điểm khác":[{"Câu":"Tổng giá trị tăng từ 100.000.000 lên 120.000.000."},{"Câu":"Phạt 55 phần trăm."}]}`
		case strings.Contains(user, "120.000.000"):
			return `{"Tổng giá trị":120000000,"Ngày ký":"2026-12-05","Thời hạn":"12 tháng","Thanh toán":"trả 2 đợt |\nmỗi đợt một nửa","Giao hàng, bàn giao":null,"Việc của bên mua, bên thuê":null,"Việc của bên bán, cho thuê":null,"Bảo hành":null,"Phạt, bồi thường":"8 phần trăm"}`
		}
		return `{"Tổng giá trị":100000000,"Ngày ký":"2026-11-05","Thời hạn":"12 tháng","Thanh toán":null,"Giao hàng, bàn giao":null,"Việc của bên mua, bên thuê":null,"Việc của bên bán, cho thuê":null,"Bảo hành":"99 năm","Phạt, bồi thường":null}`
	})
	b := readyBench(t, all...)
	run := b.runs("compare-documents", `{"old":`+b.file("v1.txt", []byte("Ký ngày 05/11/2026. Tổng 100.000.000 đồng. Thời hạn 12 tháng."))+`,"new":`+
		b.file("v2.txt", []byte("Ký ngày 05/12/2026. Tổng 120.000.000 đồng. Thời hạn 12 tháng, trả 2 đợt, mỗi đợt một nửa. Phạt 8 phần trăm."))+`}`)
	b.until(run, "done")
	_, text := b.word(run, "show")
	has(t, text, "Bản cũ: v1.txt", "Bản mới: v2.txt", "Tổng giá trị tăng từ 100.000.000 lên 120.000.000.", "| Tổng giá trị | 100.000.000 | 120.000.000 |", "| Ngày ký | 05/11/2026 | 05/12/2026 |",
		"| Thanh toán | Chưa rõ | trả 2 đợt ¦ mỗi đợt một nửa |", "| Phạt, bồi thường | Chưa rõ | 8 phần trăm |", "| Bảo hành | Chưa rõ | Chưa rõ |",
		"| Tổng 100.000.000 đồng. | Tổng 120.000.000 đồng. |", "| (không có) | Phạt 8 phần trăm. |")
	if strings.Contains(text, "55") || strings.Contains(text, "99") {
		t.Error("a number that is in neither document was taken", text)
	}
}

func TestCVToTable(t *testing.T) {
	all, _ := allNodes(func(_, user string, _ bool) string {
		return `{"Họ tên":"Trần An","Điện thoại":"0901 234 567","E-mail":"an.tran@mail.vn","Số năm kinh nghiệm":9,"Kỹ năng":"Excel, bán hàng","Việc gần nhất":"Trưởng nhóm bán hàng tại Bình Minh"}`
	})
	b := readyBench(t, all...)
	word, err := parsers.NewDOCX("# Trần An\n\n0901 234 567, an.tran@mail.vn\n\nTrưởng nhóm bán hàng tại Bình Minh\n\nExcel, bán hàng")
	if err != nil {
		t.Fatal(err)
	}
	run := b.runs("cv-to-table", `{"files":[`+b.file("an.docx", word)+`]}`)
	b.until(run, "done")
	if got := b.sheets(run, "show")[0]; got != "Hồ sơ ứng viên: Tệp hồ sơ,Họ tên,Điện thoại,E-mail,Số năm kinh nghiệm,Kỹ năng,Việc gần nhất; an.docx,Trần An,0901 234 567,an.tran@mail.vn,,Excel, bán hàng,Trưởng nhóm bán hàng tại Bình Minh;" {
		t.Error(got)
	}
}

func TestReportsFromTables(t *testing.T) {
	seen, reply := "", ""
	all, _ := allNodes(func(_, user string, _ bool) string { seen = user; return reply })
	b := readyBench(t, all...)
	page := func(run string) string { b.until(run, "done"); _, f := b.made(run, "show"); return string(f) }

	reply = `{"Nhận xét":"Tổng doanh thu là 2.200.000 đ.","Điểm nổi bật":[{"Nội dung":"An bán 1.500.000 đ"},{"Nội dung":"TP. Hồ Chí Minh dẫn đầu. Tháng 12 tăng."}],"Điều cần lưu ý":[{"Nội dung":"Tổng giảm 37%"}],"Đề xuất":[]}`
	sales := b.file("ban.csv", []byte("Ngày,Người bán,Tiền hàng\n01/11/2026,An,1000000\n02/12/2026,Bình,700000\n03/12/2026,An,500000\n"))
	before := b.file("truoc.csv", []byte("Ngày,Người bán,Tiền hàng\n01/09/2026,An,2000000\n"))
	text := page(b.runs("sales-report", `{"file":`+sales+`,"file2":`+before+`,"who":"Công ty Thử <b>"}`))
	has(t, seen, "- Doanh thu: 2,2 triệu (2.200.000 đ), tăng 10% so với 01/09/2026 (2 triệu)", "- An; Doanh thu 1.500.000 đ; Số giao dịch 2")
	has(t, text, "Công ty Thử &lt;b&gt;", "Tổng doanh thu là 2.200.000 đ.", "<div>An bán 1.500.000 đ</div>", "<div>TP. Hồ Chí Minh dẫn đầu. Tháng 12 tăng.</div>", "<svg")
	if strings.Contains(text, "37%") || strings.Contains(text, "Đề xuất") {
		t.Error("something without a source is in the report")
	}
	// A column with a strange name is named by the person; without that the run ends with its name.
	odd := b.file("la.csv", []byte("Ngày,Cột X\n01/11/2026,5000000\n"))
	if v := b.ends(b.runs("sales-report", `{"file":`+odd+`}`), "failed"); v.Code != "report_column" || !strings.Contains(v.Message, "Ngày, Cột X") || strings.Contains(v.Message, "{") {
		t.Error(v.Code, v.Message)
	}
	reply = "{}"
	has(t, page(b.runs("sales-report", `{"file":`+odd+`,"sum":{"sales":{"amount":"Cột X"}}}`)), "5 triệu")
	// The second table is read with the same choice, and a column that is not to be used stays out.
	older := b.file("cu.csv", []byte("Ngày,Cột X\n01/10/2026,4000000\n"))
	page(b.runs("sales-report", `{"file":`+odd+`,"file2":`+older+`,"sum":{"sales":{"amount":"Cột X"}}}`))
	has(t, seen, "tăng 25%")
	if text = page(b.runs("sales-report", `{"file":`+sales+`,"sum":{"sales":{"staff":""}}}`)); strings.Contains(text, "Kết quả theo người bán") {
		t.Error("a column that is not to be used is in the report")
	}

	// One file with several months: the last one is the report, the one before is what it is compared with.
	months := b.file("nam.csv", []byte("Ngày,Người bán,Chi nhánh,Doanh thu (nghìn đồng)\n05/03/2020,An,Quận 1,1000\n20/03/2020,An,Quận 1,9000\n04/04/2020,An,Quận 1,2000\n15/04/2020,Bình,Quận 3,1000\n"))
	text = page(b.runs("sales-report", `{"file":`+months+`}`))
	has(t, seen, "Kỳ báo cáo: 01–15/04/2020", "So với: 01–15/03/2020", "- Doanh thu: 3 triệu (3.000.000 đ), tăng 200% so với 01–15/03/2020 (1 triệu)")
	has(t, text, "Doanh thu theo chi nhánh", "Kết quả theo người bán", "đã đổi ra đồng", "Tháng 4 mới có dữ liệu đến ngày 15, so với 1–15/3", "Cách tính và lưu ý")

	debts := b.file("no.csv", []byte("Khách hàng,Số HĐ,Còn nợ,Hạn thanh toán\nLan,1,3000000,01/01/2020\nMinh,2,1000000,01/01/2090\n"))
	text = page(b.runs("debt-report", `{"file":`+debts+`}`))
	has(t, text, "4 triệu", "Quá hạn trên 90 ngày", "Lan")
	if strings.Contains(text, "phải trả") {
		t.Error("the report speaks of a table that is not there")
	}
	has(t, page(b.runs("cash-report", `{"file":`+b.file("thu.csv", []byte("Ngày,Thu,Chi,Nội dung\n01/12/2026,9000000,,Bán hàng\n02/12/2026,,2000000,Thuê kho\n"))+`}`)), "9 triệu", "7 triệu")
	has(t, page(b.runs("work-report", `{"file":`+b.file("viec.csv", []byte("Công việc,Người phụ trách,Deadline,Trạng thái\nGửi giá,Lan,01/01/2020,Đang làm\nGọi khách,Minh,,Đã xong\n"))+`}`)), "Gửi giá", "Lan")
}

func TestReadyReportsAskForTheFieldsOfTheirTemplate(t *testing.T) {
	list, err := Ready()
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range list {
		var facts, data flow.Node
		for _, n := range w.Nodes {
			switch n.Type {
			case "ai.extract@1":
				facts = n
			case "report.data@1":
				data = n
			}
		}
		if data.ID == "" || w.ID == "meeting-minutes" { // the minutes have groups instead
			continue
		}
		var id string
		var fields []report.Field
		if json.Unmarshal(data.Params["template"], &id) != nil || json.Unmarshal(facts.Params["fields"], &fields) != nil {
			t.Fatal(w.ID)
		}
		of, _ := report.Find(id)
		want := slices.Clone(of.Fields)
		for i, f := range want {
			if want[i].Was = ""; of.Listed(f.ID) { // each point is a record of its own, so that none runs into the next
				want[i].Kind, want[i].Free = "group", false
			}
		}
		if !slices.Equal(want, fields) {
			t.Errorf("%s asks for %+v", w.ID, fields)
		}
	}
}

func TestAReportIsMadeWithoutTheModel(t *testing.T) {
	all, _ := allNodes(func(_, _ string, _ bool) string { return "no JSON" })
	b := readyBench(t, all...)
	run := b.runs("debt-report", `{"file":`+b.file("no.csv", []byte("Khách hàng,Số HĐ,Còn nợ,Hạn thanh toán\nLan,1,3000000,01/01/2020\nMinh,2,1000000,01/01/2090\n"))+`}`)
	v := b.ends(run, "done")
	if len(v.Errors) == 0 {
		t.Error("nobody is told that the remarks are missing")
	}
	_, page := b.made(run, "show")
	has(t, string(page), "4 triệu", "Lan")
	if strings.Contains(string(page), "Khoản cần lưu ý") {
		t.Error("an empty block is on the page")
	}
}

func TestMatchTwoTables(t *testing.T) {
	b := readyBench(t, func() []flow.Definition { all, _ := allNodes(nil); return all }()...)
	run := b.runs("match-two-tables", `{"a":`+b.file("a.csv", []byte("Mã hàng,Tên\nA1,ghế\nA2,bàn\n,\n"))+`,"b":`+b.file("b.csv", []byte("SKU,Giá\na1,5\nA3,7\n"))+`,"on":"Mã hàng = SKU"}`)
	b.until(run, "done")
	if got := strings.Join(b.sheets(run, "show"), "\n"); got != "Chỉ có ở tệp thứ nhất: Mã hàng,Tên; A2,bàn;\nChỉ có ở tệp thứ hai: SKU,Giá; A3,7;\nCó ở cả hai tệp: Mã hàng,Tên,SKU,Giá; A1,ghế,a1,5;" {
		t.Error(got)
	}
}

func TestCustomerFeedback(t *testing.T) {
	answer := func(m map[string]any) string {
		all := map[string]any{"Chủ đề": "Hỏi thông tin", "Chuyển cho": "Bán hàng", "Cần làm gấp": false, "Muốn mua": false, "Cảm xúc": "Trung tính", "Dọa đăng bài": false, "Dọa báo cơ quan": false, "Có nguy hiểm": false, "Cả nơi làm việc phải ngừng": false, "Cần quản lý xử lý": false}
		for k, v := range m {
			all[k] = v
		}
		raw, _ := json.Marshal(all)
		return string(raw)
	}
	asked := ""
	all, _ := allNodes(func(_, user string, schema bool) string {
		switch {
		case !schema:
			asked = user
			return "Dạ em chào anh/chị."
		case strings.Contains(user, "Tin nhắn: máy có mùi khét"): // one answer that is missing must not hide the danger
			return answer(map[string]any{"Dọa đăng bài": nil, "Có nguy hiểm": true, "Chuyển cho": "Kỹ thuật"})
		case strings.Contains(user, "Tin nhắn: hẹn hoài"):
			return answer(map[string]any{"Cần quản lý xử lý": true})
		case strings.Contains(user, "Tin nhắn: máy nóng"): // nobody knows whether this is a danger, so it is not normal
			return answer(map[string]any{"Có nguy hiểm": nil})
		case strings.Contains(user, "Tin nhắn: lỗi máy"):
			return "không phải JSON"
		}
		return answer(nil)
	})
	b := readyBench(t, all...)
	run := b.runs("customer-feedback", `{"shop":"Mở cửa 8 giờ","file":`+b.file("chat.csv", []byte("Khách,Tin nhắn\nAn,mấy giờ mở cửa\nBình,hẹn hoài không trả\nCúc,lỗi máy\nDũng,máy có mùi khét\nGiang,máy nóng\n"))+`}`)
	if v := b.ends(run, "done"); v.Code != "partial" || len(v.Errors) != 1 || v.Errors[0].Node != "labels" {
		t.Errorf("%s %+v", v.Code, v.Errors)
	}
	rows := strings.Split(b.sheets(run, "show")[0], "; ")
	if len(rows) != 6 || !strings.HasPrefix(rows[0], "Phản hồi khách: Khách,Tin nhắn,Chủ đề,Chuyển cho,") || !strings.HasSuffix(rows[0], ",Nháp trả lời,Mức cần xử lý") {
		t.Fatal(rows)
	}
	for i, want := range [][2]string{{"Dũng,máy có mùi khét,Hỏi thông tin,Kỹ thuật,", ",Khẩn cấp"}, {"Bình,hẹn hoài không trả,", ",Cần quản lý"}, {"Cúc,lỗi máy,,", ",Dạ em chào anh/chị.,App chưa xếp được"}, {"Giang,máy nóng,Hỏi thông tin,", ",App chưa xếp được"}, {"An,mấy giờ mở cửa,", ",Dạ em chào anh/chị.,Bình thường;"}} {
		if !strings.HasPrefix(rows[i+1], want[0]) || !strings.HasSuffix(rows[i+1], want[1]) {
			t.Error(rows[i+1], want)
		}
	}
	has(t, asked, "Tin nhắn: ", "Mở cửa 8 giờ")
}

func TestPostForChannels(t *testing.T) {
	seen := []string{}
	all, _ := allNodes(func(_, user string, _ bool) string {
		seen = append(seen, user)
		for _, k := range []string{"Facebook", "Zalo", "e-mail"} {
			if strings.Contains(user, k) {
				return "Bài cho " + k
			}
		}
		return ""
	})
	b := readyBench(t, all...)
	run := b.runs("post-for-channels", `{"idea":"Cà phê mới\nrang mộc"}`)
	b.until(run, "done")
	_, text := b.word(run, "show")
	has(t, text, "Facebook\nBài cho Facebook", "Zalo\nBài cho Zalo", "E-mail\nBài cho e-mail")
	has(t, seen[0], "Cà phê mới\nrang mộc", "liên hệ:\nkhông có", "Không tự thêm giá")
}

func TestVideoSubtitles(t *testing.T) {
	all, f := allNodes(func(_, _ string, _ bool) string {
		return `{"changes":[{"line":2,"wrong":"giá là ba triệu","right":"Giá là ba triệu."}]}`
	})
	b := readyBench(t, all...)
	film := b.file("phim.mp4", []byte("sound"))
	run := b.runs("video-subtitles", `{"media":`+film+`}`)
	b.until(run, "done")
	name, text := b.made(run, "show")
	if name != "Phụ đề phim.mp4.srt" || !strings.Contains(string(text), "00:00:05,000 --> 00:00:10,000\nGiá là ba triệu.") {
		t.Errorf("%s\n%s", name, text)
	}
	if got := b.shows(run, "second"); got != "[]" || len(f.asked) != 0 {
		t.Error("translated without being asked", got)
	}
	run = b.runs("video-subtitles", `{"media":`+film+`,"to":["Tiếng Anh","Tiếng Nhật"]}`)
	b.until(run, "done")
	res, err := b.Outputs(t.Context(), run, "second")
	list := res[flow.ResultPort].Files()
	if err != nil || len(list) != 2 || list[0].Name != "Phụ đề phim.mp4 kèm Tiếng Anh.srt" || len(f.asked) != 2 || f.asked[1].Target != "ja" {
		t.Fatalf("%+v %+v %v", list, f.asked, err)
	}
	if f.asked[0].Text != "chào các bạn hôm nay mình giới thiệu máy pha cà phê\n\nGiá là ba triệu." {
		t.Error(f.asked[0].Text)
	}
}

func TestATranslationKeepsTheTimes(t *testing.T) {
	in := script(t, "một", "hai")
	res, err := sameTimes(flow.Script{Lines: []flow.Said{{End: 5, Text: "một", Heard: "mốt"}, {Start: 5, End: 9, Text: "hai"}}}, "one\n\ntwo", "en")
	s, ok := res["o"].Script()
	if err != nil || !ok || s.Language != "en" || s.Lines[1].Start != 5 || s.Lines[1].Text != "two" || s.Lines[0].Heard != "" {
		t.Errorf("%+v %v", s, err)
	}
	long := strings.Repeat("dòng này dài như chữ được xuống dòng bằng tay trong tệp\n\n", 6)
	if n := len(parsers.Text(long).Blocks); n != 6 {
		t.Error("lines were taken for one paragraph", n)
	}
	x, _ := in.Script()
	for _, text := range []string{"one", "one\n\ntwo\n\nthree", "one\n\n "} {
		if _, err := sameTimes(x, text, "en"); err == nil {
			t.Error("lines and times do not belong together", text)
		}
	}
}

func TestRecordsBesideATable(t *testing.T) {
	record := func(s string) flow.Value { v, _ := flow.NewValue(flow.JSON, json.RawMessage(s)); return v }
	in := map[string]flow.Value{"b": tableOf(t, `{"columns":["k","n"],"rows":[["a",1],["b",2],["c",3],["d",4]]}`),
		"r": flow.ListValue(record(`{"n":10}`), flow.Value{Gap: flow.GapFailed}, record(`[{"n":30},{"n":31}]`))}
	res, code := direct(t, tableFromList(), `{}`, in)
	if got := lines(res["b"]); code != "" || got != "k,n,n (2)/a,1,10/b,2,/c,3,30/c,3,31/d,4," {
		t.Error(got, code)
	}
	in["b"] = tableOf(t, `{"columns":["k"],"rows":[["a"]]}`)
	if _, code = direct(t, tableFromList(), `{}`, in); code != "cells_many" {
		t.Error(code)
	}
}

func TestRestore(t *testing.T) {
	b := readyBench(t, func() []flow.Definition { all, _ := allNodes(nil); return all }()...)
	ctx := t.Context()
	list, _ := Ready()
	same := func(w, o *flow.Workflow) bool {
		x, _ := json.Marshal([]any{w.Nodes, w.Edges, w.Groups, w.About, w.Icon, w.Group})
		y, _ := json.Marshal([]any{o.Nodes, o.Edges, o.Groups, o.About, o.Icon, o.Group})
		return string(x) == string(y)
	}
	mine, err := b.Copy(ctx, "translate-documents", "Của tôi")
	if err != nil || mine.Base != "translate-documents" {
		t.Fatal(mine, err)
	}
	mine.Nodes, mine.Edges, mine.Group = mine.Nodes[:1], nil, "x"
	if mine, err = b.Save(ctx, mine); err != nil {
		t.Fatal(err)
	}
	again, err := b.Copy(ctx, mine.ID, "Bản sao")
	if err != nil || again.Base != "translate-documents" {
		t.Fatal(again, err)
	}
	for _, w := range []*flow.Workflow{mine, again} {
		got, err := b.Restore(ctx, w.ID)
		if err != nil || got.ID != w.ID || got.Name != w.Name || got.Base != w.Base || got.Rev != w.Rev+1 || !same(got, list[2]) {
			t.Errorf("%+v %v", got, err)
		}
		if old, err := b.Get(ctx, w.ID, w.Rev); err != nil || len(old.Nodes) != 1 {
			t.Error("the version before is gone", err)
		}
	}
	blank, _ := b.Create(ctx, &flow.Workflow{Format: 1, Name: "Trống"}, flow.Mine)
	odd, err := b.Create(ctx, &flow.Workflow{Format: 1, ID: "x", Name: "Lạ", Base: "../" + mine.ID}, flow.Imported)
	if err != nil {
		t.Fatal(err)
	}
	other, _ := b.Create(ctx, &flow.Workflow{Format: 1, Name: "Lạ", Base: mine.ID}, flow.Imported) // of the person, not of the app
	for id, want := range map[string]error{"translate-documents": flow.ErrOriginal, blank.ID: flow.ErrNoOrigin, odd.ID: flow.ErrNoOrigin, other.ID: flow.ErrNoOrigin, "gone": flow.ErrNoWorkflow} {
		if _, err := b.Restore(ctx, id); !errors.Is(err, want) || strings.Contains(want.(*flow.Failure).Message(), "ngoài dự kiến") {
			t.Error(id, err)
		}
	}
	infos, _ := b.List(ctx)
	for _, i := range infos {
		if want := map[bool]string{true: "translate-documents"}[i.ID == mine.ID || i.ID == again.ID]; i.Base != want {
			t.Errorf("%+v", i)
		}
	}
	if _, err := flow.Decode([]byte(`{"format":1,"id":"x","rev":1,"name":"x","nodes":[],"edges":[],"base":"` + strings.Repeat("a", 5000) + `"}`)); !errors.Is(err, flow.ErrTooBig) {
		t.Error(err)
	}
}
