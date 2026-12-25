package translate

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"localai/internal/parsers"
)

// brackets are the two ways to write a mark. The second is for text that itself contains something like "<1>".
type brackets struct{ left, right string }

var (
	usual   = brackets{"<", ">"}
	other   = brackets{"⟦", "⟧"}
	markers = map[brackets]*regexp.Regexp{
		usual: regexp.MustCompile(`<\s*(/?)\s*(\d+)\s*(/?)\s*>`),
		other: regexp.MustCompile(`⟦\s*(/?)\s*(\d+)\s*(/?)\s*⟧`),
	}
)

// pickBrackets returns false when both ways already occur in the text.
func pickBrackets(pieces []parsers.Piece) (brackets, bool) {
	text := parsers.Plain(pieces)
	for _, b := range []brackets{usual, other} {
		if !markers[b].MatchString(text) {
			return b, true
		}
	}
	return usual, false
}

func hasMarks(pieces []parsers.Piece) bool {
	for _, p := range pieces {
		if p.Mark != 0 {
			return true
		}
	}
	return false
}

func hasLink(pieces []parsers.Piece) bool {
	return slices.ContainsFunc(pieces, func(p parsers.Piece) bool { return p.Link })
}

// onlyLinks gives up the formatting of text, but not links and not things that are no text.
func onlyLinks(pieces []parsers.Piece) []parsers.Piece {
	var out []parsers.Piece
	for _, p := range pieces {
		if !p.Atom && !p.Link {
			p.Mark = 0
			if n := len(out); n > 0 && out[n-1].Mark == 0 {
				out[n-1].Text += p.Text
				continue
			}
		}
		out = append(out, p)
	}
	return out
}

// layout finds the tabs and line breaks again that stand in the text itself when there are no marks. It returns nil if they are not the same as in the original.
func layout(text string, original []parsers.Piece) []parsers.Piece {
	var out []parsers.Piece
	for _, p := range original {
		if !p.Atom || p.Text != "\t" && p.Text != "\n" {
			continue
		}
		before, after, ok := strings.Cut(text, p.Text)
		if !ok || strings.ContainsAny(before, "\t\n") || strings.TrimSpace(before) == "" {
			return nil
		}
		out = append(out, parsers.Piece{Text: strings.TrimSpace(before)}, p)
		text = after
	}
	if strings.ContainsAny(text, "\t\n") || strings.TrimSpace(text) == "" {
		return nil
	}
	return append(out, parsers.Piece{Text: strings.TrimSpace(text)})
}

// encode writes formatting as marks: "Pay <1>now</1><2/>".
func encode(pieces []parsers.Piece, b brackets) string {
	var out strings.Builder
	for _, p := range pieces {
		n := strconv.Itoa(p.Mark)
		switch {
		case p.Atom:
			out.WriteString(b.left + n + "/" + b.right)
		case p.Mark == 0:
			out.WriteString(p.Text)
		default:
			out.WriteString(b.left + n + b.right + p.Text + b.left + "/" + n + b.right)
		}
	}
	return out.String()
}

// decode reads the marks back. It returns false unless every mark of the original is there exactly once and closed.
func decode(s string, b brackets, original []parsers.Piece) ([]parsers.Piece, bool) {
	want := map[int]bool{} // true for an atom
	for _, p := range original {
		if p.Mark != 0 {
			want[p.Mark] = p.Atom
		}
	}
	seen := map[int]bool{}
	var out []parsers.Piece
	open, at := 0, 0
	filled := false
	text := func(t string) {
		if t != "" {
			out = append(out, parsers.Piece{Text: t, Mark: open})
			filled = filled || strings.TrimSpace(t) != ""
		}
	}
	for _, m := range markers[b].FindAllStringSubmatchIndex(s, -1) {
		text(s[at:m[0]])
		at = m[1]
		n, err := strconv.Atoi(s[m[4]:m[5]])
		atom, known := want[n]
		before, after := m[3] > m[2], m[7] > m[6]
		switch {
		case err != nil || !known || before && after:
			return nil, false
		case before: // </1>
			if open != n || !filled {
				return nil, false
			}
			open = 0
		case after != atom || seen[n]:
			return nil, false
		case atom:
			seen[n], filled = true, true
			out = append(out, parsers.Piece{Mark: n, Atom: true})
		case open != 0:
			return nil, false
		default:
			seen[n], open, filled = true, n, false
		}
	}
	text(s[at:])
	return out, open == 0 && len(seen) == len(want)
}

// split cuts a long paragraph at the end of sentences into parts of at most max bytes of text. Formatting that crosses a cut continues in the next part.
func split(pieces []parsers.Piece, max int) [][]parsers.Piece {
	var flat strings.Builder
	for _, p := range pieces {
		if !p.Atom {
			flat.WriteString(p.Text)
		}
	}
	var out [][]parsers.Piece
	add := func(part []parsers.Piece) {
		if t := trim(part); len(t) > 0 {
			out = append(out, t)
		}
	}
	for rest := flat.String(); len(rest) > max; {
		at := cut(rest, max)
		if at == 0 {
			at = force(rest, max)
		}
		rest = rest[at:]
		var part []parsers.Piece
		for len(pieces) > 0 && (pieces[0].Atom || len(pieces[0].Text) <= at) { // an atom right at the cut belongs to the sentence before
			if !pieces[0].Atom {
				at -= len(pieces[0].Text)
			}
			part, pieces = append(part, pieces[0]), pieces[1:]
		}
		if at > 0 {
			p := pieces[0]
			part = append(part, parsers.Piece{Text: p.Text[:at], Mark: p.Mark})
			p.Text = p.Text[at:]
			pieces = append([]parsers.Piece{p}, pieces[1:]...)
		}
		add(part)
	}
	add(pieces)
	return out
}

// cut returns the end of the last sentence within max bytes, or else of the last word, or 0.
func cut(s string, max int) int {
	sentence, word := 0, 0
	for i, r := range s {
		end := i + utf8.RuneLen(r)
		if end > max {
			break
		}
		next, _ := utf8.DecodeRuneInString(s[end:])
		switch {
		case strings.ContainsRune("。！？；", r), strings.ContainsRune(".!?;", r) && unicode.IsSpace(next):
			sentence = end
		case unicode.IsSpace(r):
			word = end
		}
	}
	if sentence > 0 {
		return sentence
	}
	return word
}

// force cuts text without spaces, but never inside a number.
func force(s string, max int) int {
	last := 0
	prev := ' '
	for i, r := range s {
		if i > max && last > 0 {
			break
		}
		if i > 0 && !(partOfNumber(prev) && partOfNumber(r)) {
			last = i
		}
		prev = r
	}
	if last == 0 {
		return len(s)
	}
	return last
}

func partOfNumber(r rune) bool { return unicode.IsDigit(r) || r == '.' || r == ',' }

func trim(pieces []parsers.Piece) []parsers.Piece {
	out := append([]parsers.Piece(nil), pieces...)
	for len(out) > 0 && !out[0].Atom {
		if out[0].Text = strings.TrimLeftFunc(out[0].Text, unicode.IsSpace); out[0].Text != "" {
			break
		}
		out = out[1:]
	}
	for len(out) > 0 && !out[len(out)-1].Atom {
		last := &out[len(out)-1]
		if last.Text = strings.TrimRightFunc(last.Text, unicode.IsSpace); last.Text != "" {
			break
		}
		out = out[:len(out)-1]
	}
	return out
}
