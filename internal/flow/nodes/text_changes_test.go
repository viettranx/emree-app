package nodes

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestChangesNamesEverySentenceThatDiffers(t *testing.T) {
	old := "# Hợp đồng thuê\n\nGiá thuê: 25.000.000 đồng mỗi tháng.\n\nTiền cọc: 50.000.000 đồng.\n\nBên thuê ở TP. Hồ Chí Minh. Báo trước 30 ngày khi chấm dứt.\n\nCấm nuôi thú."
	for name, c := range map[string]struct {
		text string
		want []change
	}{
		"nothing":             {old, nil},
		"lines cut by a page": {"[Trang 1/2]\nHợp đồng thuê\nGiá thuê: 25.000.000 đồng\nmỗi tháng.\nTiền cọc: 50.000.000 đồng. Bên thuê ở TP. Hồ Chí Minh. Báo trước 30 ngày\n\n[Trang 2/2]\nkhi chấm dứt.\nCấm nuôi thú.", nil},
		"all kinds": {"Hợp đồng thuê\nGiá thuê: 27.500.000 đồng mỗi tháng.\nTiền cọc: 50.000.000 đồng.\nBên thuê ở TP. Hồ Chí Minh.\nBáo trước 60 ngày khi chấm dứt.\nĐược dùng 3 chỗ đậu xe.", []change{
			{"Giá thuê: 25.000.000 đồng mỗi tháng.", "Giá thuê: 27.500.000 đồng mỗi tháng."},
			{"Báo trước 30 ngày khi chấm dứt.", "Báo trước 60 ngày khi chấm dứt."},
			{"Cấm nuôi thú.", ""}, {"", "Được dùng 3 chỗ đậu xe."},
		}},
	} {
		if got := changes(statements(old), statements(c.text)); !slices.Equal(got, c.want) {
			t.Errorf("%s: %q", name, got)
		}
	}
	if got := changesTable([]change{{"a|b", ""}, {"c", "d"}}, 1); got != "| Bản cũ | Bản mới |\n| --- | --- |\n| a¦b | (không có) |\n\nCòn 1 chỗ khác chưa ghi ra ở đây." {
		t.Error(got)
	}
}

func TestChangesInLongTexts(t *testing.T) {
	var a []string
	for i := range 6000 {
		a = append(a, fmt.Sprintf("Điều %d của hợp đồng này.", i))
	}
	b := slices.Clone(a)
	b[10], b[3500], b[5990] = "Điều 10 đã sửa của hợp đồng này.", "Điều 3500 đã sửa của hợp đồng này.", "Điều 5990 đã sửa của hợp đồng này."
	begun := time.Now()
	got := changes(a, b)
	if len(got) != 3 || !strings.Contains(got[1].new, "3500 đã sửa") || time.Since(begun) > 5*time.Second {
		t.Error(len(got), time.Since(begun))
	}
}
