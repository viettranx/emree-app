package grounding

import (
	"slices"
	"strings"
	"testing"
	"time"
)

func TestTrueSentencesPass(t *testing.T) {
	for _, c := range [][2]string{
		{"Giá trị hợp đồng: 45.000.000 đồng", "Hợp đồng trị giá 45 triệu."},
		{"Tổng cộng 1.234.567.000 đ", "Tổng khoảng 1,2 tỷ đồng."},
		{"Tổng cộng 1.234.567.000 đ", "Tổng 1 tỷ 234 triệu đồng."},
		{"Chi 1 tỷ 200 triệu", "Chi 1.200.000.000 đồng"},
		{"Revenue reached 1.24 billion VND, up 12.5 percent", "Doanh thu đạt 1,24 tỷ đồng, tăng 12,5%"},
		{"Phạt 0,05% mỗi ngày", "Mức phạt là 0,05% mỗi ngày."},
		{"Tỷ lệ 12,48%", "Tỷ lệ khoảng 12,5%"},
		{"Tỷ lệ 0,125", "Tỷ lệ là 12,5%"},
		{"Ký ngày 12/03/2026", "Ký ngày 12 tháng 3 năm 2026."},
		{"Ngày 5 tháng 9 năm 2026", "Hạn là 05/09/2026"},
		{"2026-09-05,Lan", "Lan nộp ngày 5/9"},
		{"Signed on March 12, 2026", "Ký ngày 12/3/2026"},
		{"Năm 2026: nghỉ từ 12/3", "Nghỉ từ 12/3/2026"},
		{"Họp lúc 8h30", "Cuộc họp bắt đầu lúc 8:30."},
		{"Bảo hành 24 tháng", "Bảo hành 24 tháng"},
		{"Giao trong hai tuần", "Giao trong 2 tuần"},
		{"Nguyễn An, 0901.234.567", "Gọi 0901 234 567"},
		{"Revenue: $1,250,000", "Doanh thu 1.250.000 USD"},
		{"Doanh thu (triệu đồng)\nTháng 1 | 45", "Tháng 1 được 45 triệu"},
		{"Hợp đồng số 12/2026/HĐ-AP", "Theo hợp đồng 12/2026/HĐ-AP"},
		{"Mở cửa cả tuần", "1. Mở cửa 24/7 [2]\n2. Có 3 điểm cần chú ý [1, 3]"},
	} {
		if m := New(c[0]).Missing(c[1]); len(m) > 0 {
			t.Errorf("%q does not back %q: %q", c[0], c[1], m)
		}
	}
}

func TestWrongFiguresAreFound(t *testing.T) {
	for _, c := range [][3]string{
		{"Giá 45.000.000 đồng", "Giá 54 triệu", "54 triệu"},
		{"Giá 45.000.000 đồng", "Giá 45 tỷ đồng", "45 tỷ"},
		{"It costs 45 million VND", "Giá 45 tỷ đồng", "45 tỷ"},
		{"Giá 45.000.000 đồng", "Giá 45.500.000 đồng", "45.500.000"},
		{"Giá 45.000 đồng", "Giá 45 đồng", "45"},
		{"Giá 1.234.567 đ", "Giá khoảng 1,3 triệu", "1,3 triệu"},
		{"Phạt 0,05%", "Phạt 0,5%", "0,5%"},
		{"Giảm 5 triệu", "Giảm 8%", "8%"},
		{"Tỷ lệ 12,48%", "Tỷ lệ 12,6%", "12,6%"},
		{"Ký ngày 12/03/2026", "Ký ngày 13/03/2026", "13/03/2026"},
		{"Ký ngày 12/03/2026", "Ký ngày 12/03/2025", "12/03/2025"},
		{"Ký ngày 12/03/2026", "Ký ngày 12 tháng 4", "12 tháng 4"},
		{"Hạn 5/9", "Hạn 9/5", "9/5"},
		{"Bảo hành 24 tháng", "Bảo hành 36 tháng", "36"},
		{"Trả trong 30 ngày", "Trả trong 15 ngày", "15"},
		{"Năm 2023 có 120 người", "Năm 2020 có 120 người", "2020"},
		{"Có 1.250 khách", "Có 1.520 khách", "1.520"},
		{"Gọi 0901234567", "Gọi 0901234576", "0901234576"},
		{"Diện tích 120,5 m2", "Diện tích 125,5 m2", "125,5"},
		{"Chi 1 tỷ 200 triệu", "Chi 1 tỷ 300 triệu", "300 triệu"},
		{"A 10 triệu, B 20 triệu", "Tổng 30 triệu", "30 triệu"},
	} {
		if m := New(c[0]).Missing(c[1]); !slices.Contains(m, c[2]) {
			t.Errorf("%q against %q: %q", c[1], c[0], m)
		}
	}
}

func TestMissingNamesEachFigureOnceInOrder(t *testing.T) {
	m := New("Giá 10 triệu").Missing("Giá 30 triệu, hạn 1/2/2026, đặt 10 triệu, rồi 30 triệu và 77 cái")
	if strings.Join(m, "|") != "30 triệu|1/2/2026|77" {
		t.Errorf("%q", m)
	}
	if m := New().Missing("Không có số nào. \xff "); len(m) != 0 {
		t.Errorf("%q", m)
	}
}

func TestFieldsOfADocument(t *testing.T) {
	s := New("Hóa đơn ngày 05/09/26, tổng 1.250.000 đ, giá 45.000", "Signed Sep 7, 2026")
	d := func(y, m, d int) time.Time { return time.Date(y, time.Month(m), d, 0, 0, 0, 0, time.UTC) }
	if !s.Amount(1_250_000) || !s.Amount(-45) || s.Amount(1_520_000) || !s.Day(d(2026, 9, 5)) || !s.Day(d(2026, 9, 7)) || s.Day(d(2026, 9, 8)) || !s.Word("hóa") || s.Word("bán") {
		t.Error("a field is read wrongly")
	}
}
