package parsers

import (
	"cmp"
	"context"
	"image"
	"math"
	"slices"
	"strings"

	"golang.org/x/image/draw"

	"localai/internal/lang"
)

// Seen is a line of text in a picture. The corners go round from the upper left one, as shares of the width and the height. y grows downwards.
type Seen struct {
	Text    string
	Corners [4][2]float64
}

// See reads the words in a JPEG file. It gives an Error with CodeScanned when nothing on this computer can do that now.
type See func(ctx context.Context, jpeg []byte) ([]Seen, error)

const smallScan = 1500 // dots of the longer side; the lines of a smaller picture are found better when it is drawn twice as large

// letters is how much of the height of a line its letters fill. The gap between two cells is judged by them.
const letters = 0.8

// openScan opens a picture in the size in which its words are read best.
func openScan(file []byte) (image.Image, error) {
	p, err := openPicture(file, scanSide)
	if err != nil {
		return nil, err
	}
	b := p.Bounds()
	if max(b.Dx(), b.Dy()) >= smallScan {
		return p, nil
	}
	big := image.NewRGBA(image.Rect(0, 0, 2*b.Dx(), 2*b.Dy()))
	draw.CatmullRom.Scale(big, big.Bounds(), p, b, draw.Src, nil)
	return big, nil
}

// seen lets the worker draw what has no text, and reads the words in the drawings.
func (w *Worker) seen(ctx context.Context, q request, file []byte) (string, error) {
	q.Draw = true
	a, files, err := w.ask(ctx, q, file)
	if err != nil {
		return "", err
	}
	for i := range a.Pages {
		p := &a.Pages[i]
		if p.Drawn == 0 {
			continue
		}
		if p.Drawn < 0 || p.Drawn > len(files) {
			return "", &Error{Code: CodeCrashed}
		}
		list, err := w.See(ctx, files[:p.Drawn])
		if err != nil {
			return "", err
		}
		files = files[p.Drawn:]
		width := float64(p.Width)
		if text := strings.Join(scanLines(byColumn(level(list, width, float64(p.Height)), width), width), "\n"); q.Format == Picture || legible(text) {
			p.Text, p.Scanned = text, true
		}
	}
	if q.Format == PDF {
		text, _, err := joinPages(a.Pages, w.Limits)
		return text, err
	}
	switch {
	case len(a.Pages) != 1:
		return "", &Error{Code: CodeCrashed}
	case strings.TrimSpace(a.Pages[0].Text) == "":
		return "", &Error{Code: CodeNoWords}
	case int64(len(a.Pages[0].Text)) > w.Limits.Text:
		return "", &Error{Code: CodeBlocks, Value: w.Limits.Text}
	}
	return lang.T(scanNote) + "\n" + a.Pages[0].Text, nil
}

// level turns a page that was photographed at an angle, so that the cells of a row have the same height.
func level(list []Seen, width, height float64) []word {
	type point [2]float64
	corners := make([][4]point, len(list))
	apart := func(a, b point) float64 { return math.Hypot(b[0]-a[0], b[1]-a[1]) }
	var angles []float64
	for i, s := range list {
		c := &corners[i]
		for k, x := range s.Corners {
			c[k] = point{x[0] * width, x[1] * height}
		}
		if long := apart(c[0], c[1]); long > 3*apart(c[0], c[3]) { // short words say little about the angle
			angles = append(angles, math.Atan2(c[1][1]-c[0][1], c[1][0]-c[0][0]))
		}
	}
	turn := 0.0
	if len(angles) > 0 {
		slices.SortFunc(angles, cmp.Compare)
		turn = angles[len(angles)/2]
	}
	sin, cos := math.Sincos(-turn)
	out := make([]word, 0, len(list))
	for i, s := range list {
		c := corners[i]
		half := letters * (apart(c[0], c[3]) + apart(c[1], c[2])) / 4
		w := word{text: s.Text, left: math.Inf(1), right: math.Inf(-1)}
		middle := 0.0
		for _, p := range c {
			x := p[0]*cos - p[1]*sin
			w.left, w.right = min(w.left, x), max(w.right, x)
			middle -= (p[0]*sin + p[1]*cos) / 4 // y of a word grows upwards
		}
		w.bottom, w.top = middle-half, middle+half
		out = append(out, w)
	}
	return out
}

// byColumn puts the left one of two columns of running text before the right one: the model reads across both.
// A line as broad as the page, such as a title, stays between what is above and below it.
func byColumn(words []word, width float64) []word {
	var starts []float64 // where the right column begins
	for i, a := range words {
		for _, b := range words[i+1:] {
			if (row{a}).sameHeight(b) && min(a.right-a.left, b.right-b.left) > 0.3*width {
				starts = append(starts, max(a.left, b.left))
			}
		}
	}
	if len(starts) == 0 {
		return words
	}
	slices.Sort(starts)
	start := starts[len(starts)/2] - 0.02*width
	sorted := slices.Clone(words)
	slices.SortStableFunc(sorted, func(a, b word) int { return cmp.Compare(b.bottom+b.top, a.bottom+a.top) })
	out := make([]word, 0, len(words))
	var right []word
	for _, w := range sorted {
		switch {
		case w.left >= start:
			right = append(right, w)
			continue
		case w.right > start:
			out, right = append(out, right...), nil
		}
		out = append(out, w)
	}
	return append(out, right...)
}
