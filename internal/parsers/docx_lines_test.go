package parsers

import (
	"strings"
	"testing"
)

func TestSingleLinesOfWord(t *testing.T) {
	p := func(props, text string) string {
		return `<w:p>` + props + `<w:r><w:rPr><w:b/></w:rPr><w:t>` + text + `</w:t></w:r></w:p>`
	}
	const list = `<w:pPr><w:numPr><w:ilvl w:val="0"/><w:numId w:val="3"/></w:numPr></w:pPr>`
	file := docx(t, p("", "Mở")+`<w:p/>`+`<w:tbl><w:tr><w:tc>`+p("", "A")+`</w:tc><w:tc>`+p("", "B")+`</w:tc></w:tr></w:tbl>`+p(list, "Một")+p(list, "Hai")+p("", "Hết"), nil)
	w := worker("worker")
	show := func(file []byte) string {
		lines, err := w.Lines(t.Context(), file)
		if err != nil {
			t.Fatal(err)
		}
		plain, err := w.Plain(t.Context(), DOCX, file)
		var all []string
		for _, l := range lines {
			all = append(all, l.Text)
		}
		if err != nil || plain != strings.Join(all, "\n") {
			t.Fatal(plain, all, err)
		}
		return strings.Join(all, "/")
	}
	lines, err := w.Lines(t.Context(), file)
	if err != nil || show(file) != "Mở/| A | B |/- Một/- Hai/Hết" || lines[1].Block != -1 || lines[3].Block != 4 {
		t.Fatal(lines, err)
	}
	out, err := w.Write(t.Context(), DOCX, file, Edited, []Change{
		{Block: 0, Before: []string{"Đầu"}},
		{Block: 3, Pieces: []Piece{{Text: "Một <mới>"}}, After: []string{"Rưỡi", "Gần hai"}},
		{Block: 4, Drop: true},
	}, "")
	if err != nil || show(out) != "Đầu/Mở/| A | B |/- Một <mới>/- Rưỡi/- Gần hai/Hết" {
		t.Fatal(err, show(out))
	}
	if x := part(t, out, "word/document.xml"); strings.Count(x, "<w:b/>") != strings.Count(part(t, file, "word/document.xml"), "<w:b/>")+2 {
		t.Fatal("the look got lost", x)
	}
}

func TestAddingBesideHeadingsAndFootnotes(t *testing.T) {
	w := worker("worker")
	file := docx(t, sample, notes())
	lines, err := w.Lines(t.Context(), file)
	if err != nil || lines[0].Text != "# Contract" || !lines[1].Rich || lines[0].Rich || strings.Contains(lines[len(lines)-1].Text, "Taxes") {
		t.Fatal(lines, err)
	}
	out, err := w.Write(t.Context(), DOCX, file, Edited, []Change{{Block: 0, After: []string{"Plain"}}, {Block: lines[len(lines)-1].Block, After: []string{"End"}}}, "")
	if err != nil {
		t.Fatal(err)
	}
	after, err := w.Lines(t.Context(), out)
	if err != nil || after[1].Text != "Plain" || after[len(after)-1].Text != "End" || strings.Contains(part(t, out, "word/footnotes.xml"), "End") {
		t.Fatal(after, err)
	}
}
