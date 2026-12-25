package report

import (
	"fmt"
	"math"
	"slices"
	"time"

	"localai/internal/lang"
)

// Invented data for every template, so that a report can be looked at before a file is chosen. Every name in it is made up,
// and it is the same on every run apart from its days, which end at today.

// Example is the invented data of a template: its tables, and the texts a model would have written where the report is made of them.
type Example struct {
	Tables map[string]Table
	Fields map[string]any
}

type dice struct{ seed uint64 }

// up returns a number below n. The same seed always gives the same numbers.
func (d *dice) up(n int) int {
	d.seed ^= d.seed << 13
	d.seed ^= d.seed >> 7
	d.seed ^= d.seed << 17
	return int(d.seed % uint64(n))
}

// lean returns a number below n; the small ones come more often.
func (d *dice) lean(n int) int { return min(d.up(n), d.up(n)) }

type item struct {
	name, group string
	price, cost float64
}

var (
	exampleItems = []item{
		{"Cà phê rang xay 500 g", "Đồ uống", 185_000, 112_000}, {"Trà ô long hộp 100 g", "Đồ uống", 95_000, 52_000}, {"Mật ong rừng 700 ml", "Thực phẩm", 240_000, 150_000},
		{"Hạt điều rang muối 500 g", "Thực phẩm", 210_000, 148_000}, {"Bánh quy bơ hộp thiếc", "Thực phẩm", 135_000, 82_000}, {"Xoài sấy dẻo 250 g", "Thực phẩm", 78_000, 44_000},
		{"Bình giữ nhiệt 600 ml", "Đồ dùng", 265_000, 158_000}, {"Bộ ly sứ 4 món", "Đồ dùng", 320_000, 205_000}, {"Phin nhôm loại lớn", "Đồ dùng", 65_000, 31_000},
		{"Hộp quà Tết nhỏ", "Quà tặng", 390_000, 262_000}, {"Hộp quà Tết lớn", "Quà tặng", 750_000, 520_000}, {"Túi vải in hình", "Quà tặng", 55_000, 24_000}}
	exampleStaff     = []string{"Nguyễn Thu Hà", "Trần Minh Đức", "Lê Bảo Ngọc", "Phạm Quốc Huy", "Vũ Khánh Linh", "Đặng Hoài Nam", "Bùi Thảo Vy", "Hồ Gia Bảo", "Ngô Thanh Tâm", "Đỗ Hải Yến", "Lý Nhật Minh", "Mai Anh Thư"}
	exampleRooms     = []string{"Bán hàng", "Kho", "Kế toán", "Chăm sóc khách"}
	exampleCustomers = []string{"Cô Hạnh", "Anh Phúc", "Chị Ngân", "Quán Lá Me", "Tiệm Nắng Sớm", "Chú Tư", "Nhà trẻ Hoa Mai", "Anh Khoa", "Chị Diệp", "Văn phòng Trúc Xanh", "Bác Lâm", "Chị Oanh",
		"Quán Góc Phố", "Anh Toàn", "Cô Nhàn", "Tiệm Bánh Mây", "Chị Quyên", "Anh Vũ", "Lớp học Tre Làng", "Chị Hiền", "Anh Thịnh", "Cô Loan", "Quán Bên Suối", "Chị My"}
	exampleChannels = []string{"Cửa hàng", "Website", "Sàn thương mại", "Zalo"}
	exampleBranches = []string{"Quận 1", "Thủ Đức", "Gò Vấp"}
)

const exampleMonths = 13

// ExampleOf makes the invented data of a template for a day, in the language of the app. The numbers are the same in both.
func ExampleOf(id, today string) (Example, bool) {
	now, ok := dayOf(today)
	if !ok {
		return Example{}, false
	}
	e, ok := exampleOf(id, now)
	if !lang.IsEnglish() {
		return e, ok
	}
	word := func(v any) any {
		if s, text := v.(string); text && !slices.Contains(exampleStaff, s) {
			return lang.As("example", s)
		}
		return v
	}
	for _, t := range e.Tables {
		for i, c := range t.Columns {
			t.Columns[i] = lang.As("example", c)
		}
		for _, row := range t.Rows {
			for i, v := range row {
				row[i] = word(v)
			}
		}
	}
	for id, v := range e.Fields {
		e.Fields[id] = word(v)
	}
	return e, ok
}

func exampleOf(id string, now time.Time) (Example, bool) {
	d := &dice{0x9E3779B97F4A7C15}
	one := func(id string, t Table) (Example, bool) { return Example{Tables: map[string]Table{id: t}}, true }
	switch id {
	case "kinh-doanh":
		t := exampleSales(d, now)
		t.Columns = append(t.Columns, "Kế hoạch")
		for i, r := range t.Rows {
			t.Rows[i] = append(r, math.Round(r[8].(float64)*r[9].(float64)*float64(88+d.up(26))/100_000)*1000)
		}
		return one("sales", t)
	case "san-pham", "khach-hang":
		return one("sales", exampleSales(d, now))
	case "cong-no":
		return Example{Tables: map[string]Table{"receivable": exampleDebts(d, now, exampleCustomers[3:18], 34), "payable": exampleDebts(d, now, []string{"Nông trại Đồi Gió", "Xưởng gốm Bến Sông", "Bao bì Lá Sen", "Vận chuyển Cánh Én"}, 11)}}, true
	case "tai-chinh":
		return one("cash", exampleCash(d, now))
	case "cong-viec":
		return Example{Tables: map[string]Table{"tasks": exampleTasks(d, now), "milestones": {Columns: []string{"Mốc", "Ngày", "Tình trạng"}, Rows: [][]any{
			{"Chốt mẫu hộp quà", iso(now.AddDate(0, 0, -20)), "Xong"}, {"Nhận bao bì từ xưởng", iso(now.AddDate(0, 0, -6)), "Xong"}, {"Mở bán đợt đầu", iso(now.AddDate(0, 0, 5)), "Đang làm"}, {"Tổng kết đợt bán", iso(now.AddDate(0, 0, 26)), "Chưa làm"}}}}}, true
	case "bien-ban-hop":
		return exampleMeeting(now), true
	case "ton-kho":
		stock := Table{Columns: []string{"Mã hàng", "Tên hàng", "Nhóm hàng", "Kho", "Số lượng tồn", "Tồn tối thiểu", "Giá vốn", "Nhà cung cấp"}}
		for i, x := range exampleItems {
			for k, branch := range exampleBranches {
				n := d.up(90)
				if (i+k)%7 == 0 {
					n = d.up(8)
				}
				if (i*3+k)%17 == 0 {
					n = 0
				}
				stock.Rows = append(stock.Rows, []any{exampleCode("SP%02d", i+1), x.name, x.group, branch, float64(n), float64(8 + d.up(3)*4), x.cost, []string{"Nông trại Đồi Gió", "Xưởng gốm Bến Sông", "Bao bì Lá Sen"}[i%3]})
			}
		}
		return Example{Tables: map[string]Table{"stock": stock, "sales": exampleSales(d, now)}}, true
	case "ngan-sach":
		t := Table{Columns: []string{"Khoản mục", "Phòng ban", "Dự án", "Ngân sách", "Đã chi"}}
		for i, x := range []string{"Quảng cáo", "Lương thời vụ", "Thuê mặt bằng", "Bao bì", "Vận chuyển", "Sửa chữa", "Phần mềm", "Đi lại"} {
			for k := range 2 {
				plan := float64(12+d.up(30)) * 1_000_000
				t.Rows = append(t.Rows, []any{x, exampleRooms[(i+k)%len(exampleRooms)], []string{"Bán hàng Tết", "Việc thường ngày", "Cửa hàng mới"}[(i+k*2)%3], plan, math.Round(plan*float64(62+d.up(52))/100/100_000) * 100_000})
			}
		}
		return one("budget", t)
	case "quang-cao":
		return one("ads", exampleAds(d, now))
	case "cham-cong-luong":
		return exampleWork(d, now), true
	case "bang-bat-ky":
		t := Table{Columns: []string{"Ngày nhận", "Loại yêu cầu", "Khu vực", "Người xử lý", "Số giờ xử lý", "Chi phí", "Kết quả xử lý"}}
		for i := range 260 {
			t.Rows = append(t.Rows, []any{iso(now.AddDate(0, 0, -d.up(150))), []string{"Đổi hàng", "Hỏi giá", "Giao chậm", "Bảo hành"}[d.lean(4)], exampleBranches[d.up(3)], exampleStaff[d.lean(9)],
				float64(1 + d.up(9)), float64(20+d.up(90)) * 1000, []string{"Đã xong", "Chờ khách", "Chuyển kho"}[(d.lean(3)+i%2)%3]})
		}
		return one("any", t)
	}
	return Example{}, false
}

// exampleCode writes a number the way companies do: "DH1001" for an order, and "SO1001" in English.
func exampleCode(format string, n int) string { return fmt.Sprintf(lang.As("example", format), n) }

// back is a day within the months up to now; month 0 is the one of now.
func back(d *dice, now time.Time, month int) time.Time {
	first := date(now.Year(), now.Month()-time.Month(month), 1)
	days := first.AddDate(0, 1, -1).Day()
	if month == 0 {
		days = now.Day()
	}
	return first.AddDate(0, 0, d.up(days))
}

func exampleSales(d *dice, now time.Time) Table {
	t := Table{Columns: []string{"Ngày bán", "Mã đơn", "Khách hàng", "Sản phẩm", "Nhóm hàng", "Kênh bán", "Chi nhánh", "Nhân viên", "Số lượng", "Đơn giá", "Giảm giá", "Thành tiền", "Tổng giá vốn", "Tình trạng"}}
	order := 1000
	for m := exampleMonths - 1; m >= 0; m-- {
		orders := 62 + (exampleMonths-m)*3 + d.up(12)
		if m == 0 {
			orders = max(6, orders*now.Day()/30)
		}
		for range orders {
			order++
			day, who, channel, branch, staff := iso(back(d, now, m)), exampleCustomers[d.lean(min(len(exampleCustomers), 14+exampleMonths-m))], exampleChannels[d.lean(4)], exampleBranches[d.lean(3)], exampleStaff[d.lean(6)]
			state := "Hoàn thành"
			if d.up(28) == 0 {
				state = "Đã hủy"
			}
			first := d.lean(len(exampleItems))
			for k := range 1 + d.up(2) {
				x := exampleItems[(first+k*5)%len(exampleItems)]
				n, off := float64(1+d.lean(6)), 0.0
				if d.up(5) == 0 {
					off = math.Round(x.price*n/10_000) * 1000
				}
				t.Rows = append(t.Rows, []any{day, exampleCode("DH%d", order), who, x.name, x.group, channel, branch, staff, n, x.price, off, x.price*n - off, x.cost * n, state})
			}
		}
	}
	return t
}

func exampleDebts(d *dice, now time.Time, names []string, n int) Table {
	t := Table{Columns: []string{"Đối tác", "Số chứng từ", "Ngày chứng từ", "Hạn thanh toán", "Số tiền", "Đã trả", "Còn nợ"}}
	for i := range n {
		due := now.AddDate(0, 0, 24-d.up(110))
		all := float64(4+d.up(46)) * 500_000
		paid := all * float64(d.up(3)) / 4
		t.Rows = append(t.Rows, []any{names[d.lean(len(names))], exampleCode("CT%03d", i+1), iso(due.AddDate(0, 0, -30)), iso(due), all, paid, all - paid})
	}
	return t
}

func exampleCash(d *dice, now time.Time) Table {
	t := Table{Columns: []string{"Ngày", "Diễn giải", "Khoản mục", "Thu", "Chi", "Số dư"}}
	type entry struct {
		text, group string
		in          bool
		most        int
	}
	list := []entry{{"Bán hàng tại quầy", "Bán hàng", true, 30}, {"Khách chuyển khoản", "Bán hàng", true, 42}, {"Thu nợ cũ", "Thu nợ", true, 18}, {"Nhập hàng", "Tiền hàng", false, 26}, {"Trả lương", "Lương", false, 22},
		{"Tiền thuê nhà", "Mặt bằng", false, 15}, {"Tiền điện nước", "Điện nước", false, 5}, {"Chạy quảng cáo", "Quảng cáo", false, 9}, {"Phí giao hàng", "Vận chuyển", false, 6}}
	balance := 85_000_000.0
	for m := exampleMonths - 1; m >= 0; m-- {
		days := date(now.Year(), now.Month()-time.Month(m)+1, 0).Day()
		if m == 0 {
			days = now.Day()
		}
		for k := 1; k <= days; k++ {
			x := list[d.up(len(list))]
			if k%3 == 0 {
				x = list[d.up(2)]
			}
			v := float64(2+d.up(x.most)) * 200_000
			row := []any{iso(date(now.Year(), now.Month()-time.Month(m), k)), x.text, x.group, nil, nil, nil}
			if x.in {
				row[3], balance = v, balance+v
			} else {
				row[4], balance = v, balance-v
			}
			row[5] = balance
			t.Rows = append(t.Rows, row)
		}
	}
	return t
}

func exampleTasks(d *dice, now time.Time) Table {
	t := Table{Columns: []string{"Việc", "Dự án", "Người làm", "Hạn", "Tình trạng", "Tiến độ"}}
	for i, x := range []string{"Chụp ảnh hộp quà", "Viết bài giới thiệu", "Đặt in bao bì", "Kiểm kho trước Tết", "Lên lịch giao hàng", "Gọi khách cũ", "Sửa trang bán hàng", "Tính lại giá vốn", "Tập huấn nhân viên mới", "Trang trí cửa hàng",
		"Gửi báo giá cho quán", "Đối chiếu công nợ", "Chuẩn bị quà tặng kèm", "Chốt số lượng nhập", "Trả lời đánh giá của khách", "Xếp ca làm cuối tuần", "Làm bảng giá mới", "Thử món trà mới"} {
		due, state, part := now.AddDate(0, 0, d.up(36)-16), "Đang làm", float64(10+d.up(8)*10)
		switch {
		case i%3 == 0:
			state, part = "Xong", 100
		case i%5 == 0:
			state, part = "Chưa làm", 0
		}
		t.Rows = append(t.Rows, []any{x, []string{"Bán hàng Tết", "Cửa hàng", "Vận hành"}[i%3], exampleStaff[d.lean(6)], iso(due), state, part})
	}
	return t
}

func exampleAds(d *dice, now time.Time) Table {
	t := Table{Columns: []string{"Ngày", "Tên chiến dịch", "Nền tảng", "Số tiền đã chi tiêu", "Lượt hiển thị", "Lượt nhấp", "Kết quả", "Giá trị chuyển đổi"}}
	for back := 110; back >= 0; back-- {
		for i, c := range [][2]string{{"Hộp quà Tết", "Facebook"}, {"Khách cũ quay lại", "Facebook"}, {"Cà phê mỗi sáng", "TikTok"}, {"Tìm quà biếu", "Google"}, {"Mật ong rừng", "Google"}} {
			spend := float64(150+d.up(260)-i*18) * 1000
			shown := math.Round(spend / float64(38+d.up(20)))
			clicks := math.Round(shown * float64(12+d.up(16)) / 1000)
			orders := math.Round(clicks * float64(26-i*4+d.up(10)) / 1000)
			t.Rows = append(t.Rows, []any{iso(now.AddDate(0, 0, -back)), c[0], c[1], spend, shown, clicks, orders, orders * float64(210+d.up(160)) * 1000})
		}
	}
	return t
}

func exampleWork(d *dice, now time.Time) Example {
	days := Table{Columns: []string{"Ngày", "Họ tên", "Phòng ban", "Số công", "Công chuẩn", "Nghỉ phép", "Số phút đi muộn"}}
	pay := Table{Columns: []string{"Ngày", "Họ tên", "Phòng ban", "Tổng lương", "Thực lĩnh"}}
	for m := 2; m >= 0; m-- {
		first := date(now.Year(), now.Month()-time.Month(m), 1)
		last := first.AddDate(0, 1, -1)
		if m == 0 {
			last = now
		}
		worked := make([]float64, len(exampleStaff))
		for day := first; !day.After(last); day = day.AddDate(0, 0, 1) {
			if day.Weekday() == time.Sunday {
				continue
			}
			for i, name := range exampleStaff {
				done, off, late := 1.0, 0.0, 0.0
				if r := d.up(40); r == 0 {
					done, off = 0, 1
				} else if r < 4 && i%3 != 0 {
					late = float64(5 + d.up(35))
				}
				worked[i] += done
				days.Rows = append(days.Rows, []any{iso(day), name, exampleRooms[i%len(exampleRooms)], done, 1.0, off, late})
			}
		}
		for i, name := range exampleStaff {
			gross := math.Round(worked[i]*float64(330+i%5*45)) * 1000
			pay.Rows = append(pay.Rows, []any{iso(last), name, exampleRooms[i%len(exampleRooms)], gross, math.Round(gross*0.895/1000) * 1000})
		}
	}
	return Example{Tables: map[string]Table{"attendance": days, "payroll": pay}}
}

func exampleMeeting(now time.Time) Example {
	return Example{
		Tables: map[string]Table{"tasks": {Columns: []string{"Việc", "Người làm", "Hạn"}, Rows: [][]any{
			{"Gửi mẫu hộp quà cho xưởng in", exampleStaff[0], iso(now.AddDate(0, 0, 2))}, {"Gọi lại 10 khách mua nhiều nhất năm ngoái", exampleStaff[1], iso(now.AddDate(0, 0, 4))},
			{"Tính giá vốn cho hộp quà lớn", exampleStaff[2], iso(now.AddDate(0, 0, 3))}, {"Xếp thêm người giao hàng cuối tuần", exampleStaff[3], iso(now.AddDate(0, 0, 6))}}}},
		Fields: map[string]any{
			"time": lang.T("9 giờ ngày %s", lang.Day(now)), "place": "Phòng họp nhỏ", "chair": exampleStaff[4], "secretary": exampleStaff[5], "attendees": "Bán hàng, Kho, Kế toán",
			"summary":   "Cuộc họp bàn việc chuẩn bị hàng Tết. Mọi người chốt hai cỡ hộp quà và ngày mở bán. Số lượng hộp lớn còn chờ tính lại giá vốn.",
			"problems":  "Xưởng in trả bao bì chậm vì chưa nhận đủ mẫu\nCuối tuần thiếu người giao hàng",
			"decisions": "Bán hai cỡ hộp quà\nBáo cho khách cũ trước một tuần",
			"open":      "Số lượng hộp quà lớn cần đặt",
			"insights":  "Cả hai việc bị chậm đều do chờ mẫu",
		},
	}
}
