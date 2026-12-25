package parsers

import (
	"slices"
	"strings"
	"unicode"
)

// wrap is something around a stretch of a paragraph, such as a link.
type wrap struct {
	open, close string
	once        bool // has an id that must not appear twice in a file
	link        bool
}

// item is a stretch of text or an atom, with all that is needed to write it again.
type item struct {
	text  string
	atom  string // as it is written in the file; empty for text
	look  string // what an atom looks like as text
	wraps []int  // outermost first
	style string // items with the same style and wraps look the same
	run   string // DOCX: start of the run with its formatting
	end   string // DOCX: end of the run
	once  bool
	field byte // DOCX: b, s, e for begin, separator, end of a field; i for its instruction
	instr string
}

// para is a block with the way back into the file.
type para struct {
	kind  Kind
	lead  []item // kept in front, never shown to the model
	tail  []item
	base  item   // formatting of mark 0
	marks []item // marks[n-1] is what mark n stands for
	wraps []wrap
	block []Piece
}

func sameLook(a, b item) bool { return a.style == b.style && slices.Equal(a.wraps, b.wraps) }

// newPara numbers the formatting of a paragraph. It returns nil if there is no text.
func newPara(kind Kind, items []item, wraps []wrap) *para {
	var all []item
	for _, it := range items {
		if it.atom == "" && it.text == "" {
			continue
		}
		if n := len(all) - 1; n >= 0 && it.atom == "" && all[n].atom == "" && (sameLook(all[n], it) || strings.TrimSpace(it.text) == "") {
			all[n].text += it.text // a space has no look of its own worth a mark
			continue
		}
		all = append(all, it)
	}
	blank := func(it item) bool { return it.atom != "" || strings.TrimSpace(it.text) == "" }
	a, b := 0, len(all)
	// A sign or number typed by hand before a tab is a list mark, which is not for the model either.
	typed := func(i int) bool {
		return i+1 < b && all[i+1].look == "\t" && !strings.ContainsFunc(all[i].text, unicode.IsLetter)
	}
	for a < b && (blank(all[a]) || typed(a)) {
		a++
	}
	for b > a && blank(all[b-1]) {
		b--
	}
	if a == b {
		return nil
	}
	p := &para{kind: kind, wraps: wraps, lead: slices.Clone(all[:a]), tail: slices.Clone(all[b:])}
	mid := slices.Clone(all[a:b])
	if s := strings.TrimLeftFunc(mid[0].text, unicode.IsSpace); s != mid[0].text {
		space := mid[0]
		space.text = strings.TrimSuffix(space.text, s)
		p.lead, mid[0].text = append(p.lead, space), s
	}
	last := len(mid) - 1
	if s := strings.TrimRightFunc(mid[last].text, unicode.IsSpace); s != mid[last].text {
		space := mid[last]
		space.text = strings.TrimPrefix(space.text, s)
		p.tail, mid[last].text = slices.Insert(p.tail, 0, space), s
	}
	most := -1
	for i, it := range mid {
		n := 0
		for _, other := range mid[i:] {
			if it.atom == "" && other.atom == "" && sameLook(it, other) {
				n += len(other.text)
			}
		}
		if n > most {
			most, p.base = n, it
		}
		if i > 200 { // enough to know what is usual, and keeps a strange file from taking for ever
			break
		}
	}
	for _, it := range mid {
		if it.atom == "" && sameLook(it, p.base) {
			p.block = append(p.block, Piece{Text: it.text})
			continue
		}
		p.marks = append(p.marks, it)
		if it.atom != "" {
			p.block = append(p.block, Piece{Text: it.look, Mark: len(p.marks), Atom: true})
		} else {
			link := slices.ContainsFunc(it.wraps, func(w int) bool { return wraps[w].link })
			p.block = append(p.block, Piece{Text: it.text, Mark: len(p.marks), Link: link})
		}
	}
	return p
}

// items turns new pieces into something that can be written. Atoms that got lost and have no text of their own are put at the end, so that no footnote or picture disappears.
func (p *para) items(pieces []Piece) ([]item, error) {
	var out []item
	seen := make([]bool, len(p.marks))
	for _, x := range pieces {
		if x.Mark == 0 && !x.Atom {
			it := p.base
			it.text = x.Text
			out = append(out, it)
			continue
		}
		if x.Mark < 1 || x.Mark > len(p.marks) || (p.marks[x.Mark-1].atom != "") != x.Atom {
			return nil, &Error{Code: CodeWriteBack}
		}
		it := p.marks[x.Mark-1]
		seen[x.Mark-1] = true
		if !x.Atom {
			it.text = x.Text
		}
		out = append(out, it)
	}
	for i, it := range p.marks {
		if it.atom != "" && !seen[i] && it.look == "" {
			out = append(out, it)
		}
	}
	return out, nil
}

// withoutOnce drops what may exist only one time in a file. It is for the copy under the original.
func (p *para) withoutOnce(items []item) []item {
	var out []item
	for _, it := range items {
		if it.once {
			continue
		}
		it.wraps = slices.DeleteFunc(slices.Clone(it.wraps), func(w int) bool { return p.wraps[w].once })
		out = append(out, it)
	}
	return out
}

// render writes items one after the other and opens and closes what is around them. Neighbours share it.
// When the model moved something in between, what may exist once is only written around the first part.
func render(items []item, wraps []wrap, text func(item) string) string {
	var b strings.Builder
	var open []int
	done := map[int]bool{}
	closeTo := func(n int) {
		for len(open) > n {
			b.WriteString(wraps[open[len(open)-1]].close)
			done[open[len(open)-1]] = true
			open = open[:len(open)-1]
		}
	}
	for _, it := range items {
		it.wraps = slices.DeleteFunc(slices.Clone(it.wraps), func(w int) bool { return wraps[w].once && done[w] })
		n := 0
		for n < len(open) && n < len(it.wraps) && open[n] == it.wraps[n] {
			n++
		}
		closeTo(n)
		for _, w := range it.wraps[n:] {
			b.WriteString(wraps[w].open)
			open = append(open, w)
		}
		if it.atom != "" {
			b.WriteString(it.atom)
		} else {
			b.WriteString(text(it))
		}
	}
	closeTo(0)
	return b.String()
}
