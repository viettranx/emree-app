package parsers

import (
	"context"
	"errors"
	"strings"
)

// Line is one line of a document as a model reads it. Block is the paragraph it stands for, or -1 for a row of a table.
type Line struct {
	Text  string `json:"text"`
	Block int    `json:"block"`
	Rich  bool   `json:"rich,omitempty"` // has a link, a footnote or words with another look, which new text would lose
}

// Plain returns the text of a file for a model to read. A row of a table stays on one line, headers and footers of pages are left out.
// Words in scanned pages and in pictures are read too, by the system or with See.
func (w *Worker) Plain(ctx context.Context, f Format, file []byte) (string, error) {
	q := request{Format: f, Limits: w.Limits, Plain: true, Cache: w.Cache}
	see := w.See != nil && !w.NoScan
	if f == Picture && see {
		return w.seen(ctx, q, file)
	}
	a, _, err := w.ask(ctx, q, file)
	if f == PDF && (a.Pictures > 0 || errors.Is(err, &Error{Code: CodeScanned}) || errors.Is(err, &Error{Code: CodeOldViet})) && !w.NoScan && (see || ReadsScans()) {
		// Reading pictures takes a while, so it is done only when needed and gets more time.
		q.Limits.Time = w.Limits.ScanTime
		if see {
			text, seeErr := w.seen(ctx, q, file)
			if errors.Is(seeErr, &Error{Code: CodeScanned}) { // nothing here can read them, so what there is counts
				return a.Text, err
			}
			return text, seeErr
		}
		q.Scan = true
		if with, _, scanErr := w.ask(ctx, q, file); scanErr == nil || err != nil {
			return with.Text, scanErr
		}
	}
	return a.Text, err
}

// Lines returns the text of a DOCX line by line, without footnotes, for a model that may change some of them.
func (w *Worker) Lines(ctx context.Context, file []byte) ([]Line, error) {
	a, _, err := w.ask(ctx, request{Format: DOCX, Limits: w.Limits, Lines: true}, file)
	return a.Lines, err
}

func (d *docxFile) plain() string {
	var b strings.Builder
	for _, l := range d.lines(mainPart + 2) {
		b.WriteString(l.Text + "\n")
	}
	return strings.TrimSpace(b.String())
}

// lines reads the parts whose place in docxTypes is before end. They come first, so leaving the others out does not move the numbers of the blocks.
func (d *docxFile) lines(end int) []Line {
	r := &lineReader{}
	for _, p := range d.parts {
		if p.kind < end {
			r.part = p
			r.read(p.root)
		}
	}
	return r.out
}

// lineReader walks like docxPart.each, so that it counts the blocks in the same way.
type lineReader struct {
	part  *docxPart
	block int
	out   []Line
}

func (r *lineReader) read(n *node) {
	switch n.name {
	case "w:del", "w:moveFrom":
		return
	case "w:tr":
		if row := r.cells(n, nil); strings.Join(row, "") != "" {
			r.out = append(r.out, Line{"| " + strings.Join(row, " | ") + " |", -1, false})
		}
		return
	}
	for _, k := range n.kids {
		r.read(k)
	}
	if n.name != "w:p" {
		return
	}
	if x := r.part.paragraph(n, false); x != nil {
		text := map[Kind]string{Heading: "# ", ListItem: "- "}[x.kind]
		for _, piece := range x.block {
			text += piece.Text
		}
		r.out = append(r.out, Line{text, r.block, len(x.marks) > 0})
		r.block++
	}
}

func (r *lineReader) cells(n *node, out []string) []string {
	for _, k := range n.kids {
		if k.name == "w:tc" {
			outer := r.out
			r.out = nil
			r.read(k)
			var words []string
			for _, l := range r.out {
				words = append(words, strings.Fields(l.Text)...)
			}
			r.out = outer
			out = append(out, strings.Join(words, " "))
		} else if k.name != "w:del" && k.name != "w:moveFrom" {
			out = r.cells(k, out)
		}
	}
	return out
}
