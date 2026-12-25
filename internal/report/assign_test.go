package report

import (
	"maps"
	"slices"
	"strings"
	"testing"
)

func columns(names string, rows ...[]any) Table {
	return Table{Columns: strings.Split(names, ","), Rows: rows}
}

func tableOf(t *testing.T, template string) TableSpec {
	t.Helper()
	tpl, ok := Find(template)
	if !ok {
		t.Fatal(template)
	}
	return tpl.Tables[0]
}

func TestAssignKnowsTheUsualNames(t *testing.T) {
	for _, c := range []struct {
		template, columns string
		want              map[string]string
	}{
		{"kinh-doanh", "Ngày,Nhân viên,Kênh,Tên khách,SL,Doanh thu kế hoạch,Doanh thu", map[string]string{"day": "Ngày", "staff": "Nhân viên", "channel": "Kênh", "customer": "Tên khách", "quantity": "SL", "target": "Doanh thu kế hoạch", "amount": "Doanh thu"}},
		{"kinh-doanh", "NGAY,THANH TIEN (Đ)", map[string]string{"day": "NGAY", "amount": "THANH TIEN (Đ)"}},
		{"kinh-doanh", "Ngày,Tên hàng,SL,Đơn giá", map[string]string{"day": "Ngày", "product": "Tên hàng", "quantity": "SL", "price": "Đơn giá"}},
		{"kinh-doanh", "Ngày xuất HĐ,Tên KH,Tên SP,S.lượng,Đ.giá,T.tiền,NV bán", map[string]string{"day": "Ngày xuất HĐ", "customer": "Tên KH", "product": "Tên SP", "quantity": "S.lượng", "price": "Đ.giá", "amount": "T.tiền", "staff": "NV bán"}},
		{"kinh-doanh", "TRX_DATE,ORD_NO,CUST_NM,ITEM_DESC,QTY,UNIT_PRC,NET_AMT,SALES_REP", map[string]string{"day": "TRX_DATE", "order": "ORD_NO", "customer": "CUST_NM", "product": "ITEM_DESC", "quantity": "QTY", "price": "UNIT_PRC", "amount": "NET_AMT", "staff": "SALES_REP"}},
		{"cong-no", "Khách hàng,Số HĐ,Ngày,Ngày đến hạn,Số tiền,Đã thanh toán", map[string]string{"partner": "Khách hàng", "doc": "Số HĐ", "day": "Ngày", "due": "Ngày đến hạn", "amount": "Số tiền", "paid": "Đã thanh toán"}},
		{"cong-no", "Khách hàng,Phải thu,Đã thu,Còn phải thu", map[string]string{"partner": "Khách hàng", "amount": "Phải thu", "paid": "Đã thu", "remaining": "Còn phải thu"}},
		{"tai-chinh", "Ngày tháng,Nội dung,Thu,Chi,Địa chỉ", map[string]string{"day": "Ngày tháng", "note": "Nội dung", "income": "Thu", "expense": "Chi"}},
		{"cong-viec", "Công việc,Người phụ trách,Deadline,Trạng thái,Tiến độ,Ngày kết thúc", map[string]string{"task": "Công việc", "staff": "Người phụ trách", "due": "Deadline", "status": "Trạng thái", "progress": "Tiến độ", "end": "Ngày kết thúc"}},
	} {
		if got := tableOf(t, c.template).Assign(columns(c.columns), Choices{}).Roles; !maps.Equal(got, c.want) {
			t.Errorf("%s: %v", c.columns, got)
		}
	}
	cash := tableOf(t, "tai-chinh")
	if l := cash.Lacks(cash.Assign(columns("A,B"), Choices{}).Roles); len(l) != 2 {
		t.Error(l)
	}
	if l := cash.Lacks(map[string]string{"expense": "Chi"}); l != nil {
		t.Error("one of them is enough", l)
	}
	if l := tableOf(t, "kinh-doanh").Lacks(map[string]string{"quantity": "SL", "price": "Giá"}); l != nil {
		t.Error("the amount can be worked out", l)
	}
}

func TestCellsDecideNotTheName(t *testing.T) {
	sales := tableOf(t, "kinh-doanh")
	got := sales.Assign(columns("Ngày,Doanh thu,Khách hàng", []any{3.0, "cao", 12.0}, []any{4.0, "thấp", 15.0}), Choices{})
	if len(got.Roles) != 0 {
		t.Errorf("roles %v", got.Roles)
	}
	if len(got.Notices) != 3 || got.Notices[0].Text != "Cột «Doanh thu» phần lớn không phải là số nên chưa dùng làm «Số tiền»." {
		t.Errorf("%+v", got.Notices)
	}
	said := sales.Assign(columns("Ngày,Doanh thu", []any{3.0, "cao"}), Choices{Said: map[string]string{"amount": "Doanh thu"}})
	if said.Roles["amount"] != "Doanh thu" {
		t.Error("what the person says wins over the cells", said.Roles)
	}
	meeting := tableOf(t, "bien-ban-hop").Assign(columns("Việc,Hạn", []any{"Gọi khách", "thứ sáu tuần sau"}), Choices{})
	if meeting.Roles["due"] != "Hạn" {
		t.Error("a due day of the minutes may be words", meeting.Roles)
	}
}

func TestTwoLikelyColumnsAreAQuestion(t *testing.T) {
	sales := tableOf(t, "kinh-doanh")
	table := columns("Tổng tiền hàng,Khách cần trả,Khách đã trả", []any{100.0, 95.0, 95.0}, []any{200.0, 150.0, 0.0})
	got := sales.Assign(table, Choices{})
	if got.Roles["amount"] != "Tổng tiền hàng" || got.Roles["paid"] != "Khách đã trả" || len(got.Notices) != 1 {
		t.Fatalf("%+v", got)
	}
	n := got.Notices[0]
	if n.Outcome != Ask || n.Role != "amount" || len(n.Choices) != 2 || !slices.Equal(n.Choices[1].Samples, []string{"95", "150"}) ||
		n.Text != "Số tiền lấy theo cột «Tổng tiền hàng». Bảng còn có cột «Khách cần trả»." {
		t.Errorf("%+v", n)
	}
	again := sales.Assign(table, Choices{Remembered: map[string]string{"amount": "Khách cần trả"}})
	if again.Roles["amount"] != "Khách cần trả" || len(again.Notices) != 0 {
		t.Errorf("a remembered answer is not asked for again: %+v", again)
	}
	both := sales.Assign(table, Choices{Said: map[string]string{"amount": "Tổng tiền hàng"}, Remembered: map[string]string{"amount": "Khách cần trả"}})
	if both.Roles["amount"] != "Tổng tiền hàng" {
		t.Error("what is said now wins over what was said before")
	}

	tax := sales.Assign(columns("Doanh thu,Thành tiền", []any{100.0, 108.0}, []any{50.0, 55.0}, []any{200.0, 216.0}), Choices{})
	if tax.Roles["amount"] != "Thành tiền" || tax.Notices[0].Check != "tax" || tax.Notices[0].Text != "Số tiền lấy theo cột «Thành tiền» (đã gồm thuế)." {
		t.Errorf("%+v", tax)
	}
}

func TestProfiles(t *testing.T) {
	for _, p := range roles().Profiles {
		if p.Confirmed {
			t.Errorf("%s: no real file was seen yet", p.ID)
		}
	}
	d, err := newDictionary([]byte(`{"roles":[{"id":"amount","name":"Tiền","kind":"money"},{"id":"staff","name":"Người","kind":"text"}],
		"profiles":[{"id":"x","name":"X","confirmed":false,"source":"memory","headers":["A","B","C"],"roles":{"A":"amount","B":"staff"}}]}`))
	if err != nil {
		t.Fatal(err)
	}
	spec := TableSpec{Roles: []string{"amount", "staff"}}
	table := columns("A,B,C", []any{"chữ", "Lan", 1.0}, []any{"khác", "Minh", 2.0})
	got := spec.assign(d, table, Choices{})
	if got.Profile != "x" || got.Roles["staff"] != "B" || got.Roles["amount"] != "" {
		t.Errorf("an export nobody has seen helped against the cells: %+v", got)
	}
	d.Profiles[0].Confirmed = true
	if got = spec.assign(d, table, Choices{}); got.Roles["amount"] != "A" {
		t.Errorf("a confirmed export gives the roles: %+v", got)
	}
	if HeadersKey([]string{"Ngày ", "Tiền (đ)"}) != HeadersKey([]string{"ngày", "Tiền (VND)"}) || HeadersKey([]string{"a", "b"}) == HeadersKey([]string{"ab"}) {
		t.Error("the key of a header row")
	}
}

func TestDictionaryIsInOrder(t *testing.T) {
	d := roles()
	for i, r := range d.Roles {
		for _, n := range d.names[i] {
			if s, _ := d.score(n, i); s < otherName {
				t.Errorf("%s: its own name %q is spoken against", r.ID, n.plain)
			}
		}
	}
	for _, bad := range []string{`{"roles":[{"id":"a","name":"A","kind":"money"},{"id":"a","name":"B","kind":"money"}]}`, `{"roles":[{"id":"a","name":"A","kind":"colour"}]}`,
		`{"roles":[{"id":"a","name":"A","kind":"money","from":[{"op":"eval","a":"a"}]}]}`, `{"rolls":[]}`} {
		if _, err := newDictionary([]byte(bad)); err == nil {
			t.Errorf("%s was taken", bad)
		}
	}
	for name, want := range map[string]string{"doanh thu": "amount", "Số tiền phải thu": "amount", "Kế hoạch": "target", "Phí ship": "shipping", "gì đó": ""} {
		if got, _ := tableOf(t, "kinh-doanh").Role(name); got != want {
			t.Errorf("%q is %q", name, got)
		}
	}
}
