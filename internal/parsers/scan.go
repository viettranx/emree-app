package parsers

import (
	"bytes"
	"cmp"
	"image"
	"image/jpeg"
	"slices"
	"strings"

	pdfium "github.com/klippa-app/go-pdfium"
	"github.com/klippa-app/go-pdfium/requests"

	"localai/internal/lang"
)

const (
	scanSide  = 2200 // dots of the longer side of a page, about 190 for each inch of A4
	scanPages = 100  // of one file; the rest is named as not read
	scanNote  = "(Chữ dưới đây được đọc từ ảnh, có thể sai vài chữ hoặc dấu.)"
)

// scanPage draws a page and reads the words in the drawing.
func scanPage(lib pdfium.Pdfium, page requests.Page) (string, error) {
	drawn, err := lib.RenderPageInPixels(&requests.RenderPageInPixels{Page: page, Width: scanSide, Height: scanSide})
	if err != nil {
		return "", err
	}
	defer drawn.Cleanup()
	return scan(drawn.Result.Image)
}

// drawPage adds the JPEG of a page to out and notes its size.
func drawPage(lib pdfium.Pdfium, at requests.Page, p *leaf, out *bytes.Buffer) error {
	drawn, err := lib.RenderPageInPixels(&requests.RenderPageInPixels{Page: at, Width: scanSide, Height: scanSide})
	if err != nil {
		return err
	}
	defer drawn.Cleanup()
	return p.draw(drawn.Result.Image, out)
}

func (p *leaf) draw(from image.Image, out *bytes.Buffer) error {
	before := out.Len()
	if err := jpeg.Encode(out, from, &jpeg.Options{Quality: pictureQuality}); err != nil {
		return err
	}
	p.Width, p.Height, p.Drawn = from.Bounds().Dx(), from.Bounds().Dy(), out.Len()-before
	return nil
}

func scan(p image.Image) (string, error) {
	var b bytes.Buffer
	if err := jpeg.Encode(&b, p, &jpeg.Options{Quality: pictureQuality}); err != nil {
		return "", err
	}
	words, err := wordsIn(b.Bytes())
	if err != nil {
		return "", err
	}
	w, h := float64(p.Bounds().Dx()), float64(p.Bounds().Dy())
	for i := range words {
		x := &words[i]
		x.left, x.right, x.bottom, x.top = x.left*w, x.right*w, x.bottom*h, x.top*h
	}
	return strings.Join(scanLines(words, w), "\n"), nil
}

// scanLines puts what was read into lines. Tables are read column by column by the system, so that their rows are put together again here.
// A page with columns of running text keeps the order it was read in.
func scanLines(words []word, width float64) []string {
	sorted := slices.Clone(words)
	slices.SortStableFunc(sorted, func(a, b word) int { return cmp.Compare(b.bottom+b.top, a.bottom+a.top) })
	var rows []row
	for _, w := range sorted {
		if last := len(rows) - 1; last >= 0 && rows[last].sameHeight(w) {
			rows[last] = append(rows[last], w)
		} else {
			rows = append(rows, row{w})
		}
	}
	beside, broad := 0, 0 // rows with several cells, and those of them where two are as broad as a column of text
	var ordered []word
	for _, r := range rows {
		slices.SortStableFunc(r, func(a, b word) int { return cmp.Compare(a.left, b.left) })
		ordered = append(ordered, r...)
		if len(r) < 2 {
			continue
		}
		beside++
		n := 0
		for _, w := range r {
			if w.right-w.left > 0.3*width {
				n++
			}
		}
		if n > 1 {
			broad++
		}
	}
	if broad >= 5 && broad*2 > beside {
		var out []string
		for _, w := range words {
			if text := clean(w.text); text != "" {
				out = append(out, text)
			}
		}
		return out
	}
	return layOut(ordered)
}

// scanPicture reads the words in a photo or a screenshot.
func scanPicture(file []byte, l Limits) (string, error) {
	if !ReadsScans() {
		return "", &Error{Code: CodeScanned}
	}
	p, err := openPicture(file, scanSide)
	if err != nil {
		return "", err
	}
	text, err := scan(p)
	switch {
	case err != nil:
		return "", err
	case strings.TrimSpace(text) == "":
		return "", &Error{Code: CodeNoWords}
	case int64(len(text)) > l.Text:
		return "", &Error{Code: CodeBlocks, Value: l.Text}
	}
	return lang.T(scanNote) + "\n" + text, nil
}
