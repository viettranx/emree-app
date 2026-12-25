package parsers

import (
	"bytes"
	"context"
	"image"
	"image/jpeg"
	"image/png"
	"math"
	"os"
	"slices"
	"strings"
	"testing"
)

func TestScanLinesPutRowsOfATableTogether(t *testing.T) {
	at := func(text string, left, right, top float64) word { return word{text, left, right, top - 20, top} }
	table := []word{at("Tên", 50, 100, 700), at("Ghế", 50, 100, 660), at("Bàn", 50, 100, 620), at("Tiền", 400, 450, 702), at("90", 400, 420, 661), at("75", 400, 420, 622)}
	if got, want := scanLines(table, 1000), []string{"| Tên | Tiền |", "| Ghế | 90 |", "| Bàn | 75 |"}; !slices.Equal(got, want) {
		t.Fatal(got)
	}
	var columns []word
	var want []string
	for _, left := range []float64{50, 550} {
		for i := range 6 {
			text := strings.Repeat("chữ ", i+1) + map[float64]string{50: "trái", 550: "phải"}[left]
			columns = append(columns, at(text, left, left+400, 700-float64(i)*25))
			want = append(want, text)
		}
	}
	if got := scanLines(columns, 1000); !slices.Equal(got, want) {
		t.Fatal(got)
	}
}

func TestReadsWordsInPictures(t *testing.T) {
	file, err := os.ReadFile("testdata/invoice-photo.jpg")
	if os.IsNotExist(err) {
		t.Skip("test files are kept on the computer of the developer, not in git")
	} else if err != nil {
		t.Fatal(err)
	}
	w := worker("worker")
	text, err := w.Plain(t.Context(), Picture, file)
	if !ReadsScans() {
		if code(err) != CodeScanned { // nothing was given to see with
			t.Fatal(err)
		}
		return
	}
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{scanNote, "HỢP ĐỒNG MUA BÁN", "121.250.000", "Nguyễn Thị Hướng Dương", "| 12 |"} {
		if !strings.Contains(text, want) {
			t.Fatalf("%q is missing in\n%s", want, text)
		}
	}
	var blank bytes.Buffer
	p := image.NewGray(image.Rect(0, 0, 300, 300))
	for i := range p.Pix {
		p.Pix[i] = 0xff
	}
	if err := png.Encode(&blank, p); err != nil {
		t.Fatal(err)
	}
	if _, err := w.Plain(t.Context(), Picture, blank.Bytes()); code(err) != CodeNoWords {
		t.Fatal(err)
	}
}

// tilted places texts on a page of 1000 by 1000 that was photographed at an angle.
func tilted(degrees float64, cells ...[3]any) []Seen {
	sin, cos := math.Sincos(degrees * math.Pi / 180)
	var out []Seen
	for _, c := range cells {
		x, y := c[1].(float64), c[2].(float64)
		s := Seen{Text: c[0].(string)}
		for i, p := range [4][2]float64{{x, y}, {x + 200, y}, {x + 200, y + 20}, {x, y + 20}} {
			s.Corners[i] = [2]float64{(p[0]*cos - p[1]*sin) / 1000, (p[0]*sin + p[1]*cos) / 1000}
		}
		out = append(out, s)
	}
	return out
}

func TestATiltedPhotoIsReadRowByRow(t *testing.T) {
	// The model goes down the columns. At this angle the end of a row stands lower than the beginning of the next one.
	seen := tilted(6, [3]any{"Tên", 100.0, 100.0}, [3]any{"Ghế", 100.0, 140.0}, [3]any{"Bàn", 100.0, 180.0}, [3]any{"Tiền", 700.0, 100.0}, [3]any{"90", 700.0, 140.0}, [3]any{"75", 700.0, 180.0})
	var photo bytes.Buffer
	if err := png.Encode(&photo, image.NewGray(image.Rect(0, 0, 400, 400))); err != nil {
		t.Fatal(err)
	}
	w := worker("worker")
	w.See = func(_ context.Context, file []byte) ([]Seen, error) {
		size, err := jpeg.DecodeConfig(bytes.NewReader(file))
		if err != nil || size.Width != 800 {
			t.Error("a small photo is drawn twice as large", size.Width, err)
		}
		return seen, nil
	}
	got, err := w.Plain(t.Context(), Picture, photo.Bytes())
	if want := scanNote + "\n| Tên | Tiền |\n| Ghế | 90 |\n| Bàn | 75 |"; err != nil || got != want {
		t.Fatal(got, err)
	}
	seen = nil
	if _, err := w.Plain(t.Context(), Picture, photo.Bytes()); code(err) != CodeNoWords {
		t.Fatal(err)
	}
	w.See = func(context.Context, []byte) ([]Seen, error) { return nil, &Error{Code: CodeScanned} }
	if _, err := w.Plain(t.Context(), Picture, photo.Bytes()); code(err) != CodeScanned {
		t.Fatal(err)
	}
}

func TestTwoColumnsReadAcrossAreTakenApart(t *testing.T) {
	line := func(text string, left, right, top float64) word { return word{text, left, right, top - 12, top} }
	words := []word{line("Tựa", 50, 950, 900)}
	want := []string{"Tựa"}
	for _, side := range []string{"trái", "phải"} {
		for i := range 6 {
			want = append(want, side+strings.Repeat(" chữ", i+1))
		}
	}
	for i := range 6 {
		words = append(words, line(want[1+i], 50, 450, 800-float64(i)*30), line(want[7+i], 550, 950, 801-float64(i)*30))
	}
	if got := scanLines(byColumn(words, 1000), 1000); !slices.Equal(got, want) {
		t.Fatal(got)
	}
}
