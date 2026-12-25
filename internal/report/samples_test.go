package report

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// Example data, all of it made up.

var (
	staff     = []string{"Nguyễn Thị Mai", "Trần Văn Hùng", "Lê Hoàng Anh", "Phạm Thu Trang", "Đỗ Minh Quân"}
	channels  = []string{"Cửa hàng", "Website", "Sàn thương mại điện tử", "Zalo"}
	customers = []string{"Công ty TNHH Thương mại Dịch vụ Xuất nhập khẩu Hoàng Gia Phát", "Cửa hàng Minh Châu", "Công ty CP Bình An", "Chị Lan (Gò Vấp)",
		"Siêu thị Tân Phú", "Công ty TNHH Việt Tín", "Anh Dũng (Thủ Đức)", "Nhà sách Hòa Bình", "Công ty CP Sao Mai", "Cửa hàng Thu Hà", "Công ty TNHH An Khang", "Quán Cà phê Mộc"}
)

func day(y, m, d int) string { return fmt.Sprintf("%04d-%02d-%02d", y, m, d) }

// salesTable makes rows that are the same on every run.
func salesTable(year, firstMonth, months, perMonth int) Table {
	t := Table{Columns: []string{"Ngày", "Nhân viên", "Kênh", "Khách hàng", "SL", "Thành tiền", "Kế hoạch"}}
	seed := 7
	next := func(n int) int { seed = (seed*1103515245 + 12345) & 0x7fffffff; return (seed >> 9) % n }
	for m := range months {
		for range perMonth {
			month := firstMonth + m
			amount := float64(800_000+next(40)*450_000) * (1 + float64(m)*0.06)
			t.Rows = append(t.Rows, []any{day(year+(month-1)/12, (month-1)%12+1, 1+next(28)), staff[next(len(staff))], channels[next(len(channels))],
				customers[next(len(customers))], float64(1 + next(12)), amount, amount * (0.8 + float64(next(5))*0.1)})
		}
	}
	return t
}

var salesRoles = map[string]string{"amount": "Thành tiền", "day": "Ngày", "staff": "Nhân viên", "channel": "Kênh", "customer": "Khách hàng", "quantity": "SL", "target": "Kế hoạch"}

func salesInput() Input {
	return Input{
		Head:    Head{Organisation: "Công ty TNHH Nội thất An Phát", Subtitle: "Khối bán lẻ, khu vực TP. Hồ Chí Minh", PreparedBy: "Trần Thị Bích Ngọc"},
		Today:   "2026-12-24",
		Compare: "6 tháng đầu năm",
		Tables: map[string]Source{
			"sales":    {Table: salesTable(2026, 7, 6, 60), Roles: salesRoles},
			"previous": {Table: salesTable(2026, 1, 6, 52)},
		},
		Fields: map[string]any{
			"remark":     "Doanh thu sáu tháng cuối năm cao hơn sáu tháng đầu năm. **Tháng 12** là tháng cao nhất của kỳ.\nKênh cửa hàng vẫn mang về nhiều doanh thu nhất.",
			"highlights": "Doanh thu tăng đều từ tháng 7 đến tháng 12\nKhách mua lại nhiều ở kênh cửa hàng\nSố giao dịch cao hơn kỳ trước",
			"risks":      "- Kênh Zalo thấp hơn các kênh còn lại\n- Hai nhân viên chưa đạt kế hoạch",
			"next":       "Giữ chương trình khách thân thiết ở cửa hàng\nXem lại chi phí quảng cáo trên sàn",
		},
	}
}

func debtTable(partners []string, n int) Table {
	t := Table{Columns: []string{"Đối tác", "Số HĐ", "Ngày HĐ", "Hạn TT", "Phải thu", "Đã thu"}}
	seed := 11
	next := func(k int) int { seed = (seed*1103515245 + 12345) & 0x7fffffff; return (seed >> 9) % k }
	for i := range n {
		month := 8 + next(5)
		later := month + next(3)
		due := any(day(2026+later/12, later%12+1, 1+next(28)))
		amount := float64(5_000_000 + next(60)*2_500_000)
		paid := any(nil)
		switch next(4) {
		case 0:
			paid = amount
		case 1:
			paid = amount * 0.4
		}
		if i%17 == 5 {
			due = "chưa chốt"
		}
		if i%23 == 7 {
			amount = float64(180_000_000 + next(5)*40_000_000)
		}
		t.Rows = append(t.Rows, []any{partners[next(len(partners))], fmt.Sprintf("HĐ-%04d", 1200+i), day(2026, month, 1+next(28)), due, amount, paid})
	}
	t.Rows[3][4] = "khoảng 12 triệu"
	return t
}

var debtRoles = map[string]string{"partner": "Đối tác", "doc": "Số HĐ", "day": "Ngày HĐ", "due": "Hạn TT", "amount": "Phải thu", "paid": "Đã thu"}

func debtInput() Input {
	suppliers := []string{"Công ty Gỗ Trường Thành", "Xưởng sơn Đại Phát", "Vận tải Thành Công", "Công ty Bao bì Tân Tiến", "Điện lực Thủ Đức"}
	return Input{
		Head:  Head{Organisation: "Công ty TNHH Nội thất An Phát", Period: "Đến ngày 24/12/2026", PreparedBy: "Lê Thị Hồng Nhung"},
		Today: "2026-12-24",
		Tables: map[string]Source{
			"receivable": {Table: debtTable(customers, 70), Roles: debtRoles},
			"payable":    {Table: debtTable(suppliers, 24), Roles: debtRoles},
		},
		Fields: map[string]any{
			"remark": "Khoảng một nửa số còn phải thu chưa đến hạn. Một số khoản đã quá hạn trên 90 ngày cần đối chiếu lại với khách.",
			"risks":  "Công ty CP Bình An có khoản quá hạn lâu nhất\nBa hóa đơn chưa ghi hạn thanh toán",
			"next":   "Gửi thư nhắc các khoản quá hạn trên 60 ngày\nBổ sung hạn thanh toán cho các hóa đơn còn thiếu\nĐối chiếu công nợ với Siêu thị Tân Phú",
		},
	}
}

func cashInput() Input {
	make := func(firstMonth, months int) Table {
		t := Table{Columns: []string{"Ngày", "Khoản mục", "Diễn giải", "Thu", "Chi"}}
		seed := 5
		next := func(k int) int { seed = (seed*1103515245 + 12345) & 0x7fffffff; return (seed >> 9) % k }
		income := []string{"Bán hàng", "Dịch vụ lắp đặt", "Thu khác"}
		cost := []string{"Lương", "Thuê mặt bằng", "Nguyên vật liệu", "Quảng cáo", "Điện nước", "Vận chuyển", "Phí ngân hàng", "Văn phòng phẩm"}
		for m := range months {
			month := firstMonth + m
			for range 14 {
				t.Rows = append(t.Rows, []any{day(2026, month, 1+next(28)), income[next(10)%3%len(income)], "Thu tiền khách", float64(20_000_000 + next(50)*4_000_000), nil})
			}
			for range 18 {
				c := next(len(cost))
				t.Rows = append(t.Rows, []any{day(2026, month, 1+next(28)), cost[c], "Chi " + cost[c], nil, float64(4_000_000+next(40)*2_200_000) * (1 + float64(m%3)*0.3)})
			}
		}
		return t
	}
	roles := map[string]string{"day": "Ngày", "category": "Khoản mục", "note": "Diễn giải", "income": "Thu", "expense": "Chi"}
	return Input{
		Head:    Head{Organisation: "Công ty TNHH Nội thất An Phát", Period: "Năm 2026", PreparedBy: "Lê Thị Hồng Nhung"},
		Today:   "2026-12-24",
		Compare: "năm 2025",
		Tables:  map[string]Source{"cash": {Table: make(1, 12), Roles: roles}, "previous": {Table: make(1, 11)}},
		Fields: map[string]any{
			"remark":     "Thu cả năm lớn hơn chi. Chi tăng ở các tháng cuối quý.\n\nSo với năm trước, cả thu và chi đều cao hơn.",
			"highlights": "Thu từ bán hàng chiếm phần lớn\nDòng tiền cộng dồn dương đến cuối năm",
			"risks":      "Chi nguyên vật liệu và lương là hai khoản lớn nhất\nCác tháng cuối quý chi cao hơn hẳn",
		},
	}
}

func workInput() Input {
	t := Table{Columns: []string{"Việc", "Dự án", "Người làm", "Hạn", "Tình trạng", "% xong", "Ghi chú"}}
	projects := []string{"Mở cửa hàng Thủ Đức", "Website bán hàng mới", "Chương trình Tết 2027", "Chuyển đổi phần mềm kế toán"}
	states := []string{"Xong", "Đang làm", "Chưa bắt đầu", "Xong", "Đang làm", "Chờ duyệt"}
	names := []string{"Khảo sát mặt bằng và ký hợp đồng thuê", "Thiết kế giao diện trang chủ", "Lên kịch bản quảng cáo Tết", "Nhập số dư đầu kỳ", "Tuyển 3 nhân viên bán hàng",
		"Chụp ảnh sản phẩm mới", "Đặt in bao lì xì và thiệp", "Tập huấn phần mềm cho phòng kế toán", "Lắp đặt kệ trưng bày", "Kết nối cổng thanh toán",
		"Chốt danh sách quà tặng khách thân thiết, gồm cả phần quà cho đại lý ở các tỉnh miền Tây và miền Trung", "Đối chiếu công nợ trước khi chuyển đổi"}
	seed := 3
	next := func(k int) int { seed = (seed*1103515245 + 12345) & 0x7fffffff; return (seed >> 9) % k }
	for i := range 34 {
		state := states[next(len(states))]
		progress := float64(next(9) * 10)
		if state == "Xong" {
			progress = 100
		}
		t.Rows = append(t.Rows, []any{names[i%len(names)], projects[next(len(projects))], staff[next(len(staff))], day(2026, 12, 19+next(12)), state, progress, nil})
	}
	miles := Table{Columns: []string{"Mốc", "Ngày", "Tình trạng", "Ghi chú"}, Rows: [][]any{
		{"Ký hợp đồng thuê mặt bằng", "2026-12-05", "Xong", nil},
		{"Website chạy thử nội bộ", "2026-12-18", "Trễ", "Chờ cổng thanh toán"},
		{"Khai trương cửa hàng Thủ Đức", "2027-01-10", "Đang chuẩn bị", "Cần đủ 3 nhân viên bán hàng"},
		{"Bắt đầu chương trình Tết", "2027-01-20", "Chưa bắt đầu", nil},
	}}
	return Input{
		Head:  Head{Organisation: "Công ty TNHH Nội thất An Phát", Title: "Báo cáo công việc tuần 52", Period: "21/12/2026 – 27/12/2026", PreparedBy: "Phạm Thu Trang"},
		Today: "2026-12-24",
		Tables: map[string]Source{
			"tasks":      {Table: t, Roles: map[string]string{"task": "Việc", "project": "Dự án", "staff": "Người làm", "due": "Hạn", "status": "Tình trạng", "progress": "% xong", "note": "Ghi chú"}},
			"milestones": {Table: miles, Roles: map[string]string{"task": "Mốc", "day": "Ngày", "status": "Tình trạng", "note": "Ghi chú"}},
		},
		Fields: map[string]any{
			"remark":     "Tuần này phần lớn việc của dự án cửa hàng Thủ Đức đi đúng hạn. Website còn chờ cổng thanh toán.",
			"highlights": "Đã ký hợp đồng thuê mặt bằng\nXong bộ ảnh sản phẩm mới",
			"risks":      "Cổng thanh toán chưa được ngân hàng duyệt\nChưa tuyển đủ nhân viên bán hàng",
			"next":       "Chạy thử website với đơn hàng thật\nPhỏng vấn vòng hai\nChốt kịch bản quảng cáo Tết",
		},
	}
}

func meetingInput() Input {
	tasks := Table{Columns: []string{"Việc", "Người làm", "Hạn"}, Rows: [][]any{
		{"Gửi bảng giá mới cho các đại lý", "Chị Mai", "2026-12-28"},
		{"Làm việc lại với ngân hàng về cổng thanh toán", "Anh Hùng", "thứ sáu tuần sau"},
		{"Lên lịch phỏng vấn nhân viên bán hàng", "Trang", "2026-12-20"},
		{"Chốt danh sách quà Tết", "Chưa rõ", nil},
	}}
	return Input{
		Head:   Head{Organisation: "Công ty TNHH Nội thất An Phát", Title: "Biên bản họp giao ban tháng 12", PreparedBy: "Phạm Thu Trang"},
		Today:  "2026-12-24",
		Tables: map[string]Source{"tasks": {Table: tasks, Roles: map[string]string{"task": "Việc", "staff": "Người làm", "due": "Hạn"}}},
		Fields: map[string]any{
			"Thời gian":  "9 giờ ngày 22/12/2026",
			"place":      "Phòng họp tầng 3",
			"chair":      "Nguyễn Văn Thành",
			"secretary":  "Phạm Thu Trang",
			"attendees":  "Ban giám đốc, trưởng các phòng Kinh doanh, Kế toán, Marketing",
			"summary":    "Cuộc họp rà soát kết quả bán hàng tháng 12 và việc chuẩn bị khai trương cửa hàng Thủ Đức. Mọi người thống nhất giữ ngày khai trương 10/01/2027. Phần website còn vướng cổng thanh toán nên chưa chốt ngày chạy chính thức.",
			"decisions":  []any{map[string]any{"Nội dung": "Giữ ngày khai trương cửa hàng Thủ Đức là 10/01/2027"}, map[string]any{"Nội dung": "Áp dụng bảng giá mới từ 01/01/2027"}, "Thưởng Tết chi trước ngày 05/02/2027"},
			"problems":   "Cổng thanh toán của website hay báo lỗi vì ngân hàng chưa duyệt hồ sơ\nCửa hàng Thủ Đức còn thiếu người bán",
			"insights":   "Cả hai việc bị chậm đều đang chờ bên ngoài trả lời",
			"open":       "Ngày chạy chính thức của website\nNgân sách quảng cáo Tết",
			"Điểm khác":  "không dùng",
			"Người nhận": 12,
		},
	}
}

var samples = []struct {
	id    string
	input func() Input
}{{"kinh-doanh", salesInput}, {"cong-no", debtInput}, {"tai-chinh", cashInput}, {"cong-viec", workInput}, {"bien-ban-hop", meetingInput}}

// sparse keeps only the first role of every table and one text: what a person gives who has little.
func sparse(t Template, in Input) Input {
	out := Input{Today: in.Today, Tables: map[string]Source{}, Fields: map[string]any{}}
	for i, spec := range t.Tables {
		src, ok := in.Tables[spec.ID]
		if !ok || i > 0 || len(spec.Roles) == 0 {
			continue
		}
		roles := map[string]string{}
		for _, r := range spec.Roles[:2] {
			roles[r] = src.Roles[r]
		}
		src.Roles = roles
		src.Rows = src.Rows[:min(len(src.Rows), 9)]
		out.Tables[spec.ID] = src
	}
	if len(t.Fields) > 0 {
		id := t.Fields[len(t.Fields)-1].ID
		out.Fields[id] = in.Fields[id]
	}
	return out
}

// hard is a report made by hand with what breaks layouts: one figure and twelve, long names, numbers below zero, a single point, many points.
func hard() Report {
	long := "Công ty TNHH Một thành viên Thương mại Dịch vụ Xuất nhập khẩu và Đầu tư Phát triển Hạ tầng Đô thị Miền Đông Nam Bộ"
	var twelve []Figure
	for i, l := range []string{"Doanh thu", "Giá vốn", "Lãi gộp", "Chi phí bán hàng", "Chi phí quản lý", "Lãi trước thuế", "Số đơn", "Khách mới", "Tỷ lệ hoàn đơn", "Tồn kho", "Phải thu", "Tiền mặt"} {
		f := Figure{Label: l, Value: N(float64(i+1) * 137_500_000), Unit: "đ", Previous: N(float64(12-i) * 120_000_000), UpIsBad: i%4 == 1}
		switch i {
		case 6, 7:
			f.Value, f.Previous, f.Unit = N(float64(1280-i*90)), N(0), "đơn"
		case 8:
			f.Value, f.Previous, f.Unit = N(3.4), N(3.4), "%"
		case 5:
			f.Value = N(-412_600_000)
		case 9:
			f.Previous = Num{}
		}
		twelve = append(twelve, f)
	}
	var days []string
	var daily []Num
	for i := range 45 {
		days = append(days, day(2026, 11+i/30, 1+i%30)[8:]+"/"+day(2026, 11+i/30, 1)[5:7])
		daily = append(daily, N(float64((i*37)%23-6)*4_100_000))
	}
	return Report{
		Head: Head{Organisation: long, Title: "Báo cáo tổng hợp tình hình hoạt động sản xuất kinh doanh và tài chính sáu tháng cuối năm 2026", Subtitle: "Bản dùng để thử các trường hợp khó",
			Period: "01/07/2026 – 31/12/2026", PreparedBy: "Nguyễn Hoàng Phương Thảo", Day: "2026-12-24", Facts: []Fact{{"Nơi nhận", "Ban giám đốc, phòng Kế toán, phòng Kinh doanh"}}},
		Blocks: []Block{
			{Kind: KindFigures, Figures: []Figure{{Label: "Lãi sau thuế", Value: N(1_284_500_000), Unit: "đ", Previous: N(1_100_000_000), Hint: "Đã trừ thuế thu nhập doanh nghiệp"}}},
			{Kind: KindFigures, Title: "Mười hai số liệu", Compare: "6 tháng đầu năm", Figures: twelve},
			{Kind: KindFigures, Title: "Năm số liệu", Figures: twelve[:5]},
			{Kind: KindChart, Title: "Lãi lỗ theo quý, có quý âm", Form: "column", Unit: "đ", Labels: []string{"Q1/25", "Q2/25", "Q3/25", "Q4/25", "Q1/26", "Q2/26", "Q3/26", "Q4/26"},
				Series: []Series{{Name: "Lãi", Values: []Num{N(320e6), N(-150e6), N(80e6), N(410e6), N(-260e6), N(0), N(190e6), N(520e6)}}}},
			{Kind: KindChart, Title: "Bốn mươi lăm ngày, có ngày âm", Form: "line", Unit: "đ", Labels: days, Series: []Series{{Name: "Dòng tiền ngày", Values: daily}}},
			{Kind: KindChart, Title: "Ba đường", Form: "line", Half: true, Labels: []string{"T7", "T8", "T9", "T10", "T11", "T12"}, Series: []Series{
				{Name: "Cửa hàng", Values: []Num{N(120), N(132), N(128), N(150), N(171), N(190)}},
				{Name: "Website", Values: []Num{N(80), N(95), N(140), N(138), N(160), N(155)}},
				{Name: "Sàn thương mại điện tử", Values: []Num{N(40), N(42), {}, N(70), N(66), N(92)}}}},
			{Kind: KindChart, Title: "Chênh lệch so với kế hoạch", Form: "bar", Unit: "đ", Half: true, Labels: []string{long, "Chi nhánh Đà Nẵng", "Chi nhánh Cần Thơ", "Kho Bình Dương"},
				Series: []Series{{Values: []Num{N(420e6), N(-180e6), N(65e6), N(-12e6)}}}},
			{Kind: KindChart, Title: "Chỉ có một điểm", Unit: "đ", Labels: []string{"Tháng 12"}, Series: []Series{{Values: []Num{N(688e6)}}}},
			{Kind: KindShare, Title: "Chín phần, gộp phần nhỏ", Unit: "đ", Half: true, Parts: []Part{{Label: long, Value: N(900)}, {Label: "B", Value: N(700)}, {Label: "C", Value: N(500)}, {Label: "D", Value: N(300)},
				{Label: "E", Value: N(200)}, {Label: "F", Value: N(100)}, {Label: "G", Value: N(50)}, {Label: "H", Value: N(20)}, {Label: "I", Value: N(1)}}},
			{Kind: KindProgress, Title: "Tiến độ, có mục vượt và mục chưa có kế hoạch", Unit: "đ", Half: true, Parts: []Part{{Label: long, Value: N(1.4e9), Target: N(1e9)},
				{Label: "Miền Trung", Value: N(120e6), Target: N(900e6)}, {Label: "Miền Tây", Value: N(0), Target: N(300e6)}, {Label: "Xuất khẩu", Value: N(75e6)}}},
			{Kind: KindTable, Title: "Bảng nhiều cột", Columns: []Column{{Title: "Khách hàng"}, {Title: "Hợp đồng"}, {Title: "Ngày ký", Kind: ColDay}, {Title: "Giá trị", Kind: ColMoney, Sum: true},
				{Title: "Đã thu", Kind: ColMoney, Sum: true}, {Title: "Tỷ lệ", Kind: ColPercent}, {Title: "Tình trạng", Kind: ColStatus}, {Title: "Ghi chú"}},
				Rows: [][]any{
					{long, "HĐ-2026/0012-XNK-ĐT", "2026-07-03", 12_450_000_000.0, 8_000_000_000.0, 64.3, "Đang thực hiện", "Chờ nghiệm thu đợt 3, dự kiến trong tháng 1"},
					{"Cửa hàng Minh Châu", "HĐ-0044", "2026-09-18", 86_000_000.0, 86_000_000.0, 100.0, "Đã thanh toán", nil},
					{"Công ty CP Bình An", "HĐ-0051", "2026-10-02", -15_500_000.0, "chưa rõ", 0.0, "Quá hạn 40 ngày", "Giá trị âm vì trả hàng"},
					{"Siêu thị Tân Phú", nil, "sắp ký", 240_000_000.0, nil, nil, "Tạm dừng", nil}}},
			{Kind: KindTimeline, Title: "Mốc", Items: []Item{{When: "2026-07-01", Text: "Bắt đầu kỳ"}, {When: "giữa tháng 9", Text: long, Detail: "Ghi chú dài hơn một chút để xem chữ xuống dòng ra sao trong phần này", Tone: Warn, Who: "Đang chờ"}, {When: "2026-12-31", Text: "Khóa sổ", Tone: Good}}},
			{Kind: KindText, Title: "Ghi chú", Text: "## Cách tính\nLãi gộp bằng **doanh thu** trừ *giá vốn*.\n\n- Số liệu lấy từ sổ bán hàng\n- Chưa gồm các khoản điều chỉnh sau kiểm toán\n\n1. Bước một\n2. Bước hai"},
			{Kind: KindNote, Text: "Số liệu tạm tính đến ngày 24/12/2026."},
			{Kind: KindSignatures, Signers: []Signer{{Role: "Người lập", Name: "Nguyễn Hoàng Phương Thảo"}, {Role: "Kế toán trưởng"}, {Role: "Giám đốc"}}},
		},
	}
}

// TestSamples writes every template with full and with little data, for looking at: REPORT_SAMPLES=/a/folder go test -run TestSamples
func TestSamples(t *testing.T) {
	dir := os.Getenv("REPORT_SAMPLES")
	if dir != "" {
		var b bytes.Buffer
		if err := Render(&b, hard(), Options{Accent: "#0f6e6e", Footer: "Công ty TNHH Nội thất An Phát · Lưu hành nội bộ"}); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "truong-hop-kho.html"), b.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, s := range samples {
		tpl, ok := Find(s.id)
		if !ok {
			t.Fatalf("no template %s", s.id)
		}
		for name, in := range map[string]Input{s.id: s.input(), s.id + "-it-du-lieu": sparse(tpl, s.input())} {
			var b bytes.Buffer
			r := Build(tpl, in)
			if err := Render(&b, r, Options{}); err != nil {
				t.Fatal(name, err)
			}
			if len(r.Blocks) == 0 {
				t.Errorf("%s has no blocks", name)
			}
			if dir != "" {
				if err := os.WriteFile(filepath.Join(dir, name+".html"), b.Bytes(), 0o644); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
}
