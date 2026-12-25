package parsers

import (
	"bytes"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/xuri/excelize/v2"
)

func at(text string, left, right, top float64) word { return word{text, left, right, top - 8, top} }

func TestLayOutKeepsCellsInTheirColumns(t *testing.T) {
	cases := map[string]struct {
		words []word
		want  []string
	}{
		"an empty cell": {[]word{
			at("Tên", 50, 80, 700), at("Số", 200, 215, 700), at("Giá", 250, 270, 700), at("Tiền", 320, 350, 700),
			at("Ghế", 50, 80, 680), at("50", 205, 215, 680), at("1.250", 245, 270, 680), at("62.500", 315, 350, 680),
			at("Bàn", 50, 80, 660), at("2", 210, 215, 660), at("9.000", 320, 350, 660),
		}, []string{"| Tên | Số | Giá | Tiền |", "| Ghế | 50 | 1.250 | 62.500 |", "| Bàn | 2 |  | 9.000 |"}},
		"written cell by cell": {[]word{
			at("Tên", 50, 80, 700), at("Giá", 200, 220, 700), at("Ghế văn", 50, 95, 680), at("phòng", 50, 85, 669), at("9.000", 200, 230, 680),
		}, []string{"| Tên | Giá |", "| Ghế văn | 9.000 |", "| phòng |  |"}},
		"words of one line": {[]word{at("Tiền phạt", 50, 95, 700), at("0,05%", 98, 120, 700), at("mỗi ngày", 123, 160, 700)}, []string{"Tiền phạt 0,05% mỗi ngày"}},
		"two columns": {[]word{
			at("a1", 50, 200, 700), at("a2", 50, 200, 688), at("a3", 50, 200, 676), at("a4", 50, 200, 664), at("a5", 50, 200, 652), at("a6", 50, 200, 640), at("a7", 50, 200, 628),
			at("b1", 300, 450, 700), at("b2", 300, 450, 688),
		}, []string{"a1", "a2", "a3", "a4", "a5", "a6", "a7", "b1", "b2"}},
	}
	for name, c := range cases {
		if got := layOut(c.words); !slices.Equal(got, c.want) {
			t.Errorf("%s:\n%s", name, strings.Join(got, "\n"))
		}
	}
}

func TestReadsPDF(t *testing.T) {
	w := worker("worker")
	w.Cache = t.TempDir()
	scan := CodeScanned
	if ReadsScans() {
		scan = ""
	}
	for name, want := range map[string]string{"quote": "", "scan": scan, "locked": CodeLocked} {
		file, err := os.ReadFile("testdata/" + name + ".pdf")
		if os.IsNotExist(err) {
			t.Skip("test files are kept on the computer of the developer, not in git")
		} else if err != nil {
			t.Fatal(err)
		}
		text, err := w.Plain(t.Context(), PDF, file)
		if code(err) != want {
			t.Fatal(name, err)
		}
		if name == "quote" && !strings.Contains(text, "| 2 | Bàn họp 2,4 m | 2 |  | 9.000.000 |") {
			t.Fatal(text)
		}
		if name == "scan" && err == nil && !strings.Contains(text, scanNote) {
			t.Fatal(text)
		}
	}
	if _, err := w.Plain(t.Context(), PDF, []byte("%PDF-1.7 nothing")); code(err) != CodeDamaged {
		t.Fatal(err)
	}
}

func TestReadsXLSX(t *testing.T) {
	f := excelize.NewFile()
	set := func(sheet, cell string, v any) {
		if err := f.SetCellValue(sheet, cell, v); err != nil {
			t.Fatal(err)
		}
	}
	set("Sheet1", "A2", "Phòng")
	set("Sheet1", "C2", "Doanh thu")
	set("Sheet1", "A3", "Kinh doanh")
	set("Sheet1", "B3", time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC))
	set("Sheet1", "C3", 1250000)
	set("Sheet1", "C4", "dòng\nhai")
	_ = f.MergeCell("Sheet1", "A3", "A4")
	date, _ := f.NewStyle(&excelize.Style{NumFmt: 14})
	money, _ := f.NewStyle(&excelize.Style{NumFmt: 3})
	_ = f.SetCellStyle("Sheet1", "B3", "B3", date)
	_ = f.SetCellStyle("Sheet1", "C3", "C3", money)
	_, _ = f.NewSheet("Ẩn")
	set("Ẩn", "A1", "bí mật")
	_ = f.SetSheetVisible("Ẩn", false)
	var b bytes.Buffer
	if err := f.Write(&b); err != nil {
		t.Fatal(err)
	}
	got, err := worker("worker").Plain(t.Context(), XLSX, b.Bytes())
	want := "# Trang tính “Sheet1”\ndòng | A | B | C\n2 | Phòng |  | Doanh thu\n3 | Kinh doanh | 20/12/2026 | 1,250,000\n4 | Kinh doanh |  | dòng hai\n# Trang tính “Ẩn” (đang ẩn)\ndòng | A\n1 | bí mật"
	if err != nil || got != want {
		t.Fatal(got, err)
	}
	if _, err := worker("worker").Plain(t.Context(), XLSX, []byte{0xD0, 0xCF, 0x11, 0xE0, 1}); code(err) != CodeLocked {
		t.Fatal(err)
	}
}

func TestSums(t *testing.T) {
	row := func(n int, cells ...string) sheetRow { return sheetRow{n, cells, cells} }
	rows := []sheetRow{row(1, "Tháng", "Tiền", "Khách"), row(2, "1", "1000.5", "a"), row(3, "2", "2000000", "b"), row(4, "3", "-5", "c"), row(5, "Tổng cộng", "2000995.5")}
	want := "Máy đã tính đúng: cột B dòng 2 đến 4 có 3 số, tổng 2.000.995,5, nhỏ nhất -5, lớn nhất 2.000.000 (không tính dòng tổng có sẵn)."
	if got := sums(rows); got != want {
		t.Fatal(got)
	}
}

func TestSheetsAndNewXLSX(t *testing.T) {
	head := []string{"Ngày", "Khách", "Điện thoại", "Tiền", "Đã trả", "Ghi chú"}
	rows := [][]any{{"2026-12-20", "An", "0901234567", 1250000.0, true, "=1+1"}, {"1899-01-01", "Bình", "12345678901234567890", 0.5, false, nil}}
	file, err := NewXLSX([]NewSheet{{"Tháng 12/2026", head, rows}, {"tháng 12-2026", []string{"a"}, nil}}, SheetStyle{Lines: true, Money: true})
	if err != nil {
		t.Fatal(err)
	}
	got, err := worker("worker").Sheets(t.Context(), file)
	if err != nil || len(got) != 2 || got[0].Name != "Tháng 12-2026" || got[1].Name != "tháng 12-2026 2" || len(got[0].Rows) != 3 {
		t.Fatalf("%+v %v", got, err)
	}
	for i, r := range got[0].Rows[1:] {
		for j, c := range r.Cells {
			if c != rows[i][j] {
				t.Errorf("row %d, %s: %#v, want %#v", r.Number, head[j], c, rows[i][j])
			}
		}
	}
	f, _ := excelize.OpenReader(bytes.NewReader(file))
	if x, _ := f.GetCellFormula("Tháng 12-2026", "F2"); x != "" {
		t.Error("a text became a formula", x)
	}
	if x, _ := f.GetCellValue("Tháng 12-2026", "D2"); x != "1,250,000" {
		t.Error(x)
	}
	if x, _ := f.GetCellValue("Tháng 12-2026", "A2"); x != "20/12/2026" {
		t.Error(x)
	}
}

func TestSheetsOfAForeignFile(t *testing.T) {
	f := excelize.NewFile()
	for cell, v := range map[string]any{"A2": "Nhóm", "B2": "Số", "A4": "x", "B4": 1, "B5": 2.5, "C4": "1E5", "C5": time.Date(2026, 1, 2, 8, 30, 0, 0, time.UTC)} {
		_ = f.SetCellValue("Sheet1", cell, v)
	}
	_ = f.MergeCell("Sheet1", "A4", "A5")
	var b bytes.Buffer
	if err := f.Write(&b); err != nil {
		t.Fatal(err)
	}
	got, err := worker("worker").Sheets(t.Context(), b.Bytes())
	if err != nil || len(got) != 1 || len(got[0].Rows) != 3 {
		t.Fatalf("%+v %v", got, err)
	}
	if r := got[0].Rows; r[0].Number != 2 || r[1].Number != 4 || !slices.Equal(r[1].Cells, []any{"x", 1.0, "1E5"}) || !slices.Equal(r[2].Cells, []any{"x", 2.5, "2026-01-02"}) {
		t.Errorf("%+v", r)
	}
	if _, err := worker("worker").Sheets(t.Context(), []byte("PK nothing")); code(err) != CodeDamaged {
		t.Fatal(err)
	}
}

func TestTextsOfThousandsInXLSX(t *testing.T) {
	f := excelize.NewFile()
	for i, r := range [][]any{{"Đơn giá", "Cân nặng"}, {"420.000", 1.255}, {"1.260.000", 2.5}, {"-90.000", 420.125}} {
		if err := f.SetSheetRow("Sheet1", "A"+strconv.Itoa(i+1), &r); err != nil {
			t.Fatal(err)
		}
	}
	var b bytes.Buffer
	if err := f.Write(&b); err != nil {
		t.Fatal(err)
	}
	got, err := worker("worker").Sheets(t.Context(), b.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	for i, want := range [][]any{{"420.000", 1.255}, {"1.260.000", 2.5}, {"-90.000", 420.125}} {
		if c := got[0].Rows[i+1].Cells; !slices.Equal(c, want) {
			t.Errorf("%#v, want %#v", c, want)
		}
	}
}
