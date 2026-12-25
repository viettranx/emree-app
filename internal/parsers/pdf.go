package parsers

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"math"
	"slices"
	"strings"
	"time"
	"unicode"

	pdfium "github.com/klippa-app/go-pdfium"
	pdferrors "github.com/klippa-app/go-pdfium/errors"
	"github.com/klippa-app/go-pdfium/requests"
	"github.com/klippa-app/go-pdfium/webassembly"
	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"
	"github.com/tetratelabs/wazero/experimental"
	"golang.org/x/text/unicode/norm"

	"localai/internal/lang"
)

const (
	fewLetters = 8   // a page with fewer has no text worth reading
	cellGap    = 1.1 // heights of a letter between two cells; words of one sentence stand closer
	lookBack   = 6   // lines in which the rest of a table row is looked for
)

// openPDFium starts the PDF library. It runs as WebAssembly without files, network or clock of the computer, so that a bad file cannot get out of it.
// Making it ready takes a second or more; cache is a folder that keeps the result, or empty.
func openPDFium(cache string) (pdfium.Pdfium, error) {
	c := wazero.NewRuntimeConfig().WithCoreFeatures(api.CoreFeaturesV2 | experimental.CoreFeaturesExceptionHandling)
	if cache != "" {
		if kept, err := wazero.NewCompilationCacheWithDir(cache); err == nil { // without it everything is only slower
			c = c.WithCompilationCache(kept)
		}
	}
	pool, err := webassembly.Init(webassembly.Config{Context: context.Background(), MaxIdle: 1, MaxTotal: 1, RuntimeConfig: c, FSConfig: wazero.NewFSConfig()})
	if err != nil {
		return nil, err
	}
	return pool.GetInstance(time.Minute)
}

// leaf is one page of a PDF, or a whole picture. Drawn is the size of its JPEG when the words in it still have to be read.
type leaf struct {
	Text    string `json:"text,omitempty"`
	Scanned bool   `json:"scanned,omitempty"` // Text was read from a picture
	Width   int    `json:"width,omitempty"`   // of the JPEG, in dots
	Height  int    `json:"height,omitempty"`
	Drawn   int    `json:"drawn,omitempty"`
}

// look is how to treat the pages of a PDF that have no text that can be read.
type look int

const (
	leave look = iota
	scanNow
	drawOnly // the pages go back as JPEG files
)

// readPDF returns the pages, and the JPEG files of the drawn ones behind each other. It needs no clean-up: the process ends with the request.
func readPDF(file []byte, cache string, how look, l Limits) ([]leaf, []byte, error) {
	lib, err := openPDFium(cache)
	if err != nil {
		return nil, nil, &Error{Code: CodeCrashed}
	}
	d, err := lib.OpenDocument(&requests.OpenDocument{File: &file})
	if err != nil {
		if errors.Is(err, pdferrors.ErrPassword) || errors.Is(err, pdferrors.ErrSecurity) {
			return nil, nil, &Error{Code: CodeLocked}
		}
		return nil, nil, &Error{Code: CodeDamaged}
	}
	n, err := lib.FPDF_GetPageCount(&requests.FPDF_GetPageCount{Document: d.Document})
	if err != nil || n.PageCount == 0 {
		return nil, nil, &Error{Code: CodeDamaged}
	}
	pages := make([]leaf, n.PageCount)
	var drawn bytes.Buffer
	scanned, size := 0, int64(0)
	enough := time.Now().Add(l.Time * 3 / 4) // what was read by then is better than nothing
	for i := range pages {
		at := requests.Page{ByIndex: &requests.PageByIndex{Document: d.Document, Index: i}}
		p := &pages[i]
		if got, err := lib.GetPageTextStructured(&requests.GetPageTextStructured{Mode: requests.GetPageTextStructuredModeChars, Page: at}); err == nil {
			letters := make([]word, len(got.Chars))
			for i, c := range got.Chars {
				at := c.PointPosition
				letters[i] = word{c.Text, min(at.Left, at.Right), max(at.Left, at.Right), min(at.Top, at.Bottom), max(at.Top, at.Bottom)}
			}
			p.Text = strings.Join(layOut(spell(letters)), "\n")
		}
		if size += int64(len(p.Text)); size > l.Text {
			return nil, nil, &Error{Code: CodeBlocks, Value: l.Text}
		}
		if how == leave || legible(p.Text) && doubt(p.Text) == "" || scanned >= scanPages || time.Now().After(enough) || int64(drawn.Len()) > l.File {
			continue
		}
		scanned++
		if how == scanNow {
			if seen, err := scanPage(lib, at); err == nil && legible(seen) {
				p.Text, p.Scanned = seen, true
			}
		} else if err := drawPage(lib, at, p, &drawn); err != nil {
			return nil, nil, &Error{Code: CodeDamaged}
		}
	}
	return pages, drawn.Bytes(), nil
}

// joinPages returns the text page by page, and how many pages have no text that can be read. Rows of tables stay on one line.
func joinPages(pages []leaf, l Limits) (string, int, error) {
	var b strings.Builder
	read, pictures := 0, 0
	old := &strings.Builder{}
	for i, p := range pages {
		if len(pages) > 1 {
			b.WriteString(lang.T("[Trang %d/%d]", i+1, len(pages)) + "\n")
		}
		if !legible(p.Text) {
			pictures++
			b.WriteString(lang.T("(Trang này là ảnh hoặc dùng phông chữ lạ nên không đọc được chữ.)") + "\n")
			continue
		}
		if p.Scanned {
			b.WriteString(lang.T(scanNote) + "\n")
		}
		read++
		if old.Len() < 20_000 {
			old.WriteString(p.Text)
		}
		b.WriteString(p.Text + "\n")
		if int64(b.Len()) > l.Text {
			return "", 0, &Error{Code: CodeBlocks, Value: l.Text}
		}
	}
	if read == 0 {
		return "", 0, &Error{Code: CodeScanned}
	}
	if doubt(old.String()) != "" {
		return "", 0, &Error{Code: CodeOldViet}
	}
	return strings.TrimSpace(b.String()), pictures, nil
}

// legible is false for a scanned page, which has almost no letters, and for fonts that do not say which letters they show.
func legible(text string) bool {
	letters, strange := 0, 0
	for _, r := range text {
		switch {
		case r == unicode.ReplacementChar || unicode.Is(unicode.Co, r) || unicode.IsControl(r) && r != '\n' && r != '\t':
			strange++
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			letters++
		}
	}
	return letters >= fewLetters && strange*4 < letters
}

// word is a stretch of text with its place on the page. y grows upwards.
type word struct {
	text                     string
	left, right, bottom, top float64
}

func (w word) height() float64 { return w.top - w.bottom }

// spell joins letters that follow each other on a line. The library gives the spaces, also those that the file only leaves out.
func spell(letters []word) []word {
	var out []word
	open := false // the last word can still grow
	for _, l := range letters {
		if strings.ContainsAny(l.text, "\r\n") {
			open = false
			continue
		}
		if strings.TrimSpace(l.text) == "" {
			if open {
				out[len(out)-1].text += " "
			}
			continue
		}
		if open {
			w := &out[len(out)-1]
			size, middle := max(w.height(), l.height()), (l.bottom+l.top)/2
			if gap := l.left - w.right; gap < cellGap*size && gap > -size && middle > w.bottom-size/2 && middle < w.top+size/2 {
				w.text += l.text
				w.left, w.right, w.bottom, w.top = min(w.left, l.left), max(w.right, l.right), min(w.bottom, l.bottom), max(w.top, l.top)
				continue
			}
		}
		out = append(out, l)
		open = true
	}
	return out
}

// row is what stands beside each other on a page, from left to right.
type row []word

func (r row) sameHeight(w word) bool {
	a := r[0]
	for _, x := range r {
		if x.height() > a.height() {
			a = x
		}
	}
	return min(a.top, w.top)-max(a.bottom, w.bottom) > 0.5*min(a.height(), w.height())
}

// layOut puts the words of a page into lines, in the order in which they are written in the file. That order keeps columns of text apart.
func layOut(words []word) []string {
	var rows []row
next:
	for _, w := range words {
		w.text = clean(w.text)
		if w.text == "" || w.height() <= 0 || math.IsNaN(w.left+w.right) {
			continue
		}
		// Some programs write a table cell by cell, so the rest of a row can come a few lines later.
		for i := len(rows) - 1; i >= max(0, len(rows)-lookBack); i-- {
			r := rows[i]
			if r.sameHeight(w) && (i == len(rows)-1 || w.left >= r[len(r)-1].right) {
				rows[i] = append(r, w)
				continue next
			}
		}
		rows = append(rows, row{w})
	}
	cells := make([]row, len(rows))
	for i, r := range rows {
		cells[i] = r.cells()
	}
	var out []string
	for i := 0; i < len(cells); {
		end := tableEnd(cells, i)
		if end-i > 1 {
			out = append(out, table(cells[i:end])...)
			i = end
			continue
		}
		var parts []string
		for _, c := range cells[i] {
			parts = append(parts, c.text)
		}
		out = append(out, strings.Join(parts, "   "))
		i++
	}
	return out
}

func clean(s string) string {
	s = strings.Map(func(r rune) rune {
		if r == '\u00ad' || r == '\ufeff' || r == '\u200b' {
			return -1
		}
		return r
	}, s)
	return norm.NFC.String(strings.Join(strings.Fields(s), " "))
}

// cells joins words that stand close to each other.
func (r row) cells() row {
	r = slices.Clone(r)
	slices.SortStableFunc(r, func(a, b word) int { return cmp.Compare(a.left, b.left) })
	out := row{r[0]}
	for _, w := range r[1:] {
		last := &out[len(out)-1]
		gap, size := w.left-last.right, max(w.height(), last.height())
		if gap > cellGap*size {
			out = append(out, w)
			continue
		}
		if gap > 0.12*size {
			last.text += " "
		}
		last.text += w.text
		last.right, last.top, last.bottom = max(last.right, w.right), max(last.top, w.top), min(last.bottom, w.bottom)
	}
	return out
}

// tableEnd returns where the table that starts at from ends. A lone line inside it is the second line of a cell or a row with one word.
func tableEnd(rows []row, from int) int {
	if len(rows[from]) < 2 {
		return from
	}
	end := from + 1
	for i := end; i < len(rows); i++ {
		before, r := rows[i-1], rows[i]
		if gap := before[0].bottom - r[0].top; gap < -before[0].height() || gap > 3*before[0].height() {
			break
		}
		if len(r) > 1 {
			end = i + 1
		} else if i > end {
			break // two lone lines are text again
		} else if gap := before[0].bottom - r[0].top; gap < 0.6*r[0].height() && inside(rows[from:end], r[0]) {
			end = i + 1
		}
	}
	return end
}

// inside is true when w stands within one column of the last full row.
func inside(rows []row, w word) bool {
	for _, r := range slices.Backward(rows) {
		for i, c := range r {
			if len(r) > 1 && w.left > c.left-1 && (i == len(r)-1 && w.right < c.right+w.height() || i < len(r)-1 && w.right < r[i+1].left) {
				return true
			}
		}
		if len(r) > 1 {
			return false
		}
	}
	return false
}

// table writes rows with every cell in its column, so that an empty cell does not move the ones behind it.
func table(rows []row) []string {
	most := slices.MaxFunc(rows, func(a, b row) int { return cmp.Compare(len(a), len(b)) })
	columns := slices.Clone(most)
	for _, r := range rows {
		if len(r) == len(columns) {
			for i, c := range r {
				columns[i].left, columns[i].right = min(columns[i].left, c.left), max(columns[i].right, c.right)
			}
		}
	}
	var out []string
	for _, r := range rows {
		cells := make([]string, len(columns))
		at := 0
		for i, c := range r {
			best, most := at, math.Inf(-1)
			for k := at; k < len(columns)-(len(r)-1-i); k++ {
				if shared := min(c.right, columns[k].right) - max(c.left, columns[k].left); shared > most+0.01 {
					best, most = k, shared
				}
			}
			cells[best] = c.text
			at = best + 1
		}
		out = append(out, "| "+strings.Join(cells, " | ")+" |")
	}
	return out
}
