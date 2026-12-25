package report

import (
	"bytes"
	"fmt"
	"slices"
	"strings"
	"testing"
)

// built makes a sales report over the whole table and returns it with every sentence at its foot.
func built(t *testing.T, template string, table Table, p Period) (Report, string) {
	t.Helper()
	tpl, _ := Find(template)
	found := tpl.Tables[0].Assign(table, Choices{})
	r := Build(tpl, Input{Today: "2026-12-24", Period: p, Tables: map[string]Source{tpl.Tables[0].ID: {Table: table, Roles: found.Roles, Notices: found.Notices}}})
	var all []string
	for _, n := range r.Notices {
		all = append(all, n.Text)
	}
	return r, strings.Join(all, "\n")
}

func TestChecksSayWhatTheyDid(t *testing.T) {
	order := func(id, product string, total, quantity, price float64) []any {
		return []any{id, "2026-12-20", product, total, quantity, price}
	}
	var early [][]any
	for i := range 9 {
		early = append(early, []any{day(2026, 1+i, 1+i), 10.0})
	}
	for name, c := range map[string]struct {
		template string
		table    Table
		label    string
		want     float64
		say      string // all of what is said
	}{
		"nothing to say": {"kinh-doanh", columns("Ngày,Doanh thu", []any{"2026-12-20", 5.0}), "Doanh thu", 5, ""},
		"order totals on every line": {"kinh-doanh", columns("Mã đơn,Ngày,Tên hàng,Khách cần trả,SL,Đơn giá", order("A", "ghế", 90, 1, 40), order("A", "bàn", 90, 1, 60), order("B", "ghế", 40, 1, 40)), "Doanh thu", 130,
			"Tổng tiền của mỗi đơn lặp lại trên từng dòng hàng nên chỉ tính một lần cho mỗi đơn.\nPhần chia theo «Tên hàng» cộng tiền của từng dòng hàng, nên có thể khác tổng tiền của các đơn."},
		"line amounts that are equal by chance": {"kinh-doanh", columns("Mã đơn,Ngày,Tên hàng,Thành tiền,SL,Đơn giá", order("A", "ghế", 40, 1, 40), order("A", "bàn", 40, 2, 20)), "Doanh thu", 80, ""},
		"rows with totals": {"kinh-doanh", columns("Khách hàng,Ngày,Doanh thu", []any{"Nhóm lẻ", nil, nil}, []any{"Công ty Minh", "2026-12-20", 5.0}, []any{"Cộng nhóm", nil, 5.0}, []any{"Lan", "2026-12-21", 7.0}, []any{"Hà", "2026-12-22", 8.0}, []any{nil, nil, 20.0}, []any{"TỔNG CỘNG", nil, 20.0}), "Doanh thu", 20,
			"Đã bỏ 3 dòng tổng và 1 dòng tên nhóm trong bảng."},
		"two currencies": {"kinh-doanh", columns("Ngày,Doanh thu,Loại tiền", []any{"2026-12-20", 100.0, "VND"}, []any{"2026-12-20", 200.0, "VNĐ"}, []any{"2026-12-20", 9.0, "USD"}), "Doanh thu", 300,
			"Bảng có VND và USD: số liệu chỉ tính 2 dòng VND, chưa tính 1 dòng USD."},
		"dollars in the cells": {"kinh-doanh", columns("Ngày,Doanh thu", []any{"2026-12-20", 100.0}, []any{"2026-12-20", 200.0}, []any{"2026-12-20", 1.0}, []any{"2026-12-20", 1.0}, []any{"2026-12-20", 1.0}, []any{"2026-12-20", "$1,200.50"}), "Doanh thu", 303,
			"Bảng có VND và USD: số liệu chỉ tính 5 dòng VND, chưa tính 1 dòng USD."},
		"thousands in the header": {"kinh-doanh", columns("Ngày,Doanh thu (nghìn đồng)", []any{"2026-12-20", 100.0}), "Doanh thu", 100_000, "Cột «Doanh thu» ghi theo nghìn đồng, đã đổi ra đồng."},
		"millions in the header":  {"kinh-doanh", columns("Ngày,Doanh thu (ĐVT: 1.000.000đ)", []any{"2026-12-20", 1.5}), "Doanh thu", 1_500_000, "Cột «Doanh thu» ghi theo triệu đồng, đã đổi ra đồng."},
		"đồng in the header":      {"kinh-doanh", columns("Ngày,Doanh thu (đ)", []any{"2026-12-20", 100.0}), "Doanh thu", 100, ""},
		"cancelled and returned": {"kinh-doanh", columns("Mã đơn,Ngày,Doanh thu,Trạng thái", []any{"A", "2026-12-20", 100.0, "Hoàn thành"}, []any{"B", "2026-12-20", 50.0, "Đã hủy"}, []any{"C", "2026-12-20", 30.0, "Trả hàng"}, []any{"C", "2026-12-20", 20.0, "Trả hàng"}), "Doanh thu", 100,
			"Không tính 1 đơn đã hủy và 1 đơn trả hàng (100 đ)."},
		"days read the wrong way": {"kinh-doanh", columns("Ngày,Doanh thu", []any{"03/04/2026", 1.0}, []any{"05/06/2026", 1.0}), "Doanh thu", 2,
			"Cột «Ngày» chỉ có ngày từ 12 trở xuống, đang đọc theo kiểu ngày trước, tháng sau (03/04 là ngày 3 tháng 4).\nKhông có dữ liệu tháng 5/2026."},
		"days that were read before": {"kinh-doanh", Table{Columns: []string{"Ngày", "Doanh thu"}, Rows: early}, "Doanh thu", 90, "Cột «Ngày» chỉ có ngày từ 12 trở xuống. Nếu tệp ghi tháng trước ngày sau thì ngày và tháng đã bị đổi chỗ."},
		"a month without rows":       {"kinh-doanh", columns("Ngày,Doanh thu", []any{"2026-07-20", 1.0}, []any{"2026-09-20", 1.0}), "Doanh thu", 2, "Không có dữ liệu tháng 8/2026."},
		"worked out from pieces":     {"kinh-doanh", columns("Ngày,SL,Đơn giá", []any{"2026-12-20", 2.0, 30.0}), "Doanh thu", 60, "Bảng không có cột «Số tiền» nên lấy «SL» nhân «Đơn giá»."},
		"a plan on every row": {"kinh-doanh", columns("Ngày,Nhân viên,Doanh thu,Kế hoạch", []any{"2026-12-20", "Lan", 1.0, 100.0}, []any{"2026-12-21", "Lan", 2.0, 100.0}, []any{"2026-12-21", "Lan", 3.0, 100.0}), "Doanh thu", 6,
			"Cột «Kế hoạch» lặp lại cùng một số ở nhiều dòng nên không cộng được. Báo cáo bỏ qua phần so với kế hoạch."},
		"walk-in customers":                  {"kinh-doanh", columns("Ngày,Khách hàng,Doanh thu", []any{"2026-12-20", "Khách lẻ", 1.0}), "Doanh thu", 1, "«Khách lẻ» được tính là một khách, nên số khách thật có thể nhiều hơn."},
		"progress from 0 to 1":               {"cong-viec", columns("Việc,Tiến độ", []any{"a", 1.0}, []any{"b", 0.5}), "Đã xong", 1, "Cột «Tiến độ» ghi 1 cho 100%, đã đổi ra phần trăm."},
		"what is left, given and worked out": {"cong-no", columns("Khách hàng,Phải thu,Đã thu,Còn phải thu,Hạn thanh toán", []any{"Lan", 100.0, 40.0, 60.0, "2026-12-01"}), "Còn phải thu", 60, ""},
	} {
		r, said := built(t, c.template, c.table, Period{Preset: "all"})
		if f := figureOf(t, r, c.label); f.Value.V != c.want {
			t.Errorf("%s: %v, want %v", name, f.Value.V, c.want)
		}
		if said != c.say {
			t.Errorf("%s: said %q", name, said)
		}
	}
}

func TestProductsOfAnOrderUseTheirOwnAmounts(t *testing.T) {
	r, _ := built(t, "kinh-doanh", columns("Mã đơn,Ngày,Tên hàng,Nhân viên,Khách cần trả,SL,Đơn giá",
		[]any{"A", "2026-12-20", "ghế", "Lan", 90.0, 1.0, 40.0}, []any{"A", "2026-12-20", "bàn", "Lan", 90.0, 1.0, 60.0}), Period{})
	products, people := block(t, r, "Doanh thu theo tên hàng"), block(t, r, "Kết quả theo nhân viên")
	if v := products.Series[0].Values; products.Labels[0] != "bàn" || v[0].V != 60 || v[1].V != 40 {
		t.Errorf("products %v %v", products.Labels, v)
	}
	if people.Rows[0][1] != 90.0 {
		t.Errorf("people %v", people.Rows)
	}
}

func TestMoreChecksOfMetrics(t *testing.T) {
	for name, c := range map[string]struct {
		s      *sheet
		metric string
		want   float64
		say    string
	}{
		"cost missing":    {sheetOf(t, "amount,cost", []any{100.0, 60.0}, []any{50.0, nil}), "sales.profit", 90, "1 dòng chưa có giá vốn nên đang tính giá vốn bằng 0, lãi gộp thật có thể thấp hơn."},
		"cost of a line":  {sheetOf(t, "amount,quantity,unit_cost", []any{100.0, 5.0, 60.0}), "sales.profit", 40, "Cột «unit_cost» được hiểu là giá vốn của cả dòng, không phải của một sản phẩm."},
		"discount taken":  {sheetOf(t, "amount,quantity,price,discount", []any{90.0, 1.0, 100.0, 10.0}), "sales.net", 90, "Cột «amount» đã trừ giảm giá nên không trừ thêm lần nữa."},
		"discount open":   {sheetOf(t, "amount,quantity,price,discount", []any{100.0, 1.0, 100.0, 10.0}), "sales.net", 90, ""},
		"stock over days": {sheetOf(t, "day,on_hand", []any{"2026-12-01", 5.0}, []any{"2026-12-24", 7.0}, []any{"2026-12-24", -1.0}), "stock.on_hand", 6, "Lấy số tồn của ngày 24/12/2026.\n1 mặt hàng có số tồn âm, làm tổng tồn kho thấp hơn thật."},
	} {
		got, ok := metric(t, c.s, c.metric)
		var said []string
		for _, n := range c.s.told(false) {
			said = append(said, n.Text)
		}
		if !ok || got != c.want || strings.Join(said, "\n") != c.say {
			t.Errorf("%s: %v %v, said %q", name, got, ok, said)
		}
	}
	long := sheetOf(t, "day,customer,amount", []any{"2026-10-01", "Lan", 1.0}, []any{"2026-12-01", "lan", 1.0}, []any{"2026-12-02", "Minh", 1.0})
	from, _ := dayOf("2026-12-01")
	to, _ := dayOf("2026-12-24")
	if v, ok := metric(t, long.cut("day", span{from, to}), "cust.new"); !ok || v != 1 {
		t.Errorf("new customers: %v %v", v, ok)
	}
}

func TestAnAllDollarTableStaysInDollars(t *testing.T) {
	r, said := built(t, "kinh-doanh", columns("Ngày,Khách hàng,Doanh thu (USD)", []any{"2026-12-20", "Lan", 12.5}), Period{})
	f := figureOf(t, r, "Doanh thu")
	if f.Unit != "USD" || f.Value.V != 12.5 || !strings.Contains(said, "giữ nguyên USD") {
		t.Errorf("%+v, said %q", f, said)
	}
	if c := block(t, r, "Khách hàng mua nhiều nhất").Columns[1]; c.Kind != ColNumber || c.Title != "Doanh thu (USD)" {
		t.Errorf("%+v", c)
	}
}

func TestSourceIsNotChanged(t *testing.T) {
	table := columns("Mã đơn,Ngày,Khách cần trả (nghìn đồng),SL,Đơn giá", []any{"A", "2026-12-20", 90.0, 1.0, 40.0}, []any{"A", "2026-12-20", 90.0, 1.0, 60.0}, []any{"short"})
	before := fmt.Sprint(table)
	built(t, "kinh-doanh", table, Period{})
	if fmt.Sprint(table) != before {
		t.Error("the table of the caller was written to")
	}
}

func TestFootOfThePage(t *testing.T) {
	r, _ := built(t, "kinh-doanh", columns("Ngày,Khách hàng,Thành tiền (nghìn đồng)", []any{"2026-12-20", "Khách <b>lẻ</b>", 90.0}), Period{})
	if !slices.ContainsFunc(r.Methods, func(m Explained) bool {
		return m.Name == "Doanh thu" && strings.HasPrefix(m.About, "Cộng số tiền của các đơn")
	}) {
		t.Errorf("%+v", r.Methods)
	}
	var page bytes.Buffer
	if err := Render(&page, r, Options{}); err != nil {
		t.Fatal(err)
	}
	for _, part := range []string{`<details class="how"><summary>Cách tính và lưu ý</summary>`, `<section class="how paper">`, "Khách &lt;b&gt;lẻ"} {
		if !strings.Contains(page.String(), part) {
			t.Errorf("the page has no %q", part)
		}
	}
	if strings.Count(page.String(), "<li>Cột «Thành tiền» ghi theo nghìn đồng") != 2 {
		t.Error("the notes stand folded, and once more for paper")
	}
}
