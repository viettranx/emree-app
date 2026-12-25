package grounding

import (
	"strings"
	"testing"
)

func TestOnlySentencesWithUnknownFiguresGo(t *testing.T) {
	s := New("Doanh thu: 12.525.000 đ, giảm 10,8%")
	for _, c := range [][3]string{
		{"Doanh thu đạt 12,5 triệu. Trung bình 99.000 đ mỗi ngày. Giảm 10,8%.", "Doanh thu đạt 12,5 triệu. Giảm 10,8%.", "99.000"},
		{"1. Giảm 10,8%.\n2. Mất 1.510.000 đ.\n3. Nên gọi khách cũ.", "1. Giảm 10,8%.\n3. Nên gọi khách cũ.", "1.510.000"},
		{"Lỗ 7 tỷ.", "", "7 tỷ"},
		{"Ghế đạt 12,525.000 đ.", "Ghế đạt 12.525.000 đ.", ""},
		{"Ghế đạt 12,526.000 đ.", "", "12,526.000"},
		{"", "", ""},
	} {
		if kept, missing := s.Keep(c[0], 0); kept != c[1] || strings.Join(missing, "|") != c[2] {
			t.Errorf("%q: %q %q", c[0], kept, missing)
		}
	}
	if kept, _ := s.Keep("Khách rất vui", 5); kept != "Khách…" {
		t.Error(kept)
	}
}
