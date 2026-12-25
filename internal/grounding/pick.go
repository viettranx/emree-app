package grounding

import (
	"cmp"
	"slices"
	"strings"
	"unicode/utf8"
)

// Line is a line that was picked, with its place in the text.
type Line struct {
	At   int
	Text string
}

var filler = map[string]bool{}

func init() {
	for _, w := range strings.Fields("là và của có không được cho các những một trong với này đó thì mà để hay hoặc khi nào gì nao ai đâu sao bao nhiêu như thế rồi tôi bạn em anh chị giúp xem hãy cần muốn biết về ra vào từ đến theo trên dưới tệp file the and for what which who how is are") {
		filler[w] = true
	}
}

// Pick returns the lines that speak about the question or hold a figure, in their order, until most bytes are used up. A line keeps at most
// longest letters. bare gives the words of a line that count; an empty answer leaves the line out.
func Pick(lines []string, question string, most, longest int, bare func(string) string) []Line {
	asked := map[string]bool{}
	for _, w := range Words(question) {
		if !filler[w] && utf8.RuneCountInString(w) > 1 {
			asked[w] = true
		}
	}
	type found struct{ at, worth int }
	var list []found
	for i, l := range lines {
		text := bare(l)
		worth, met := 0, map[string]bool{}
		for _, w := range Words(text) {
			if asked[w] && !met[w] {
				met[w] = true
				worth += 2
			}
		}
		if strings.ContainsAny(text, "0123456789") {
			worth++
		}
		if worth > 0 {
			list = append(list, found{i, worth})
		}
	}
	slices.SortStableFunc(list, func(a, b found) int { return cmp.Compare(b.worth, a.worth) })
	var out []Line
	for _, f := range list {
		text := lines[f.at]
		if r := []rune(text); len(r) > longest {
			text = string(r[:longest]) + "…"
		}
		if most -= len(text) + 1; most < 0 {
			break
		}
		out = append(out, Line{f.at, text})
	}
	slices.SortFunc(out, func(a, b Line) int { return cmp.Compare(a.At, b.At) })
	return out
}
