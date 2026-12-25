package translate

import (
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"

	"localai/internal/llm"
	"localai/internal/parsers"
)

// Why a translation was not accepted.
const (
	ProblemMarks    = "marks"    // formatting marks are missing, doubled or not closed
	ProblemNumber   = "number"   // a number is missing, changed or new
	ProblemTerm     = "term"     // a glossary term was not used
	ProblemLength   = "length"   // much too short or too long, empty, or several paragraphs
	ProblemLanguage = "language" // not the target language
	ProblemLink     = "link"     // a web address is missing or new
	ProblemTooLong  = "too_long" // the paragraph does not fit in the model's window
	ProblemWrite    = "code"     // code or other fixed text in a paragraph was changed
)

type problems struct {
	codes   []string
	missing []string // numbers
}

func (p *problems) add(code string) {
	if !slices.Contains(p.codes, code) {
		p.codes = append(p.codes, code)
	}
}

var webAddress = regexp.MustCompile(`(?i)(?:https?://|www\.)[^\s<>()\[\]"'“”，。、）]+`)

var mailAddress = regexp.MustCompile(`[\w.+-]+@[\w-]+(?:\.[\w-]+)+`)

func addresses(s string) []string {
	out := webAddress.FindAllString(s, -1)
	for i := range out {
		out[i] = strings.TrimRight(out[i], ".,;:!?")
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// check reads the answer and compares it with the original. Nothing the model says is trusted before this.
func check(answer llm.Answer, original []parsers.Piece, a ask, source string) ([]parsers.Piece, problems) {
	var p problems
	text := strings.TrimSpace(answer.Text)
	if text == "" || answer.Stop == llm.StopLength {
		p.add(ProblemLength)
	}
	breaks := 0 // line breaks inside the original, which the model saw as they are
	if a.marks == nil {
		for _, x := range original {
			if x.Atom && x.Text == "\n" {
				breaks++
			}
		}
	}
	shape := layout(text, original)
	var paragraphs []string
	for _, l := range strings.Split(text, "\n") {
		if l = strings.TrimSpace(l); l != "" {
			paragraphs = append(paragraphs, l)
		}
	}
	if len(paragraphs) > 1+breaks { // the original is one paragraph, so the rest is an explanation or an answer to something in the text
		p.add(ProblemLength)
	}
	text = strings.Join(paragraphs, " ")

	pieces := []parsers.Piece{{Text: strings.Join(strings.Fields(text), " ")}}
	if a.marks != nil {
		var ok bool
		if pieces, ok = decode(text, *a.marks, original); !ok {
			p.add(ProblemMarks)
			pieces = []parsers.Piece{{Text: markers[*a.marks].ReplaceAllString(text, "")}} // the other checks still tell something
		}
	} else {
		if shape != nil {
			pieces = shape
		}
		for _, x := range original { // without marks, code must have come through as it was
			if x.Atom && strings.TrimSpace(x.Text) != "" && !strings.Contains(text, x.Text) {
				p.add(ProblemWrite)
			}
		}
	}
	// With marks, atoms are not part of what the model could change. Without them it saw how they look.
	before, after := plainText(original, a.marks == nil), plainText(pieces, false)

	missing, added := checkNumbers(before, after, source, a.target)
	if len(missing) > 0 || added {
		if again := rewritten(pieces, before, source, a.target); again != nil {
			text := plainText(again, false)
			if m, more := checkNumbers(before, text, source, a.target); len(m) == 0 && !more {
				pieces, after, missing, added = again, text, nil, false
			}
		}
	}
	if p.missing = missing; len(missing) > 0 || added {
		p.add(ProblemNumber)
	}
	folded := fold(after)
	for _, t := range a.terms {
		if !strings.Contains(folded, fold(t.Target)) {
			p.add(ProblemTerm)
		}
	}
	if !slices.Equal(addresses(before), addresses(after)) {
		p.add(ProblemLink)
	}
	if !lengthFits(before, after) {
		p.add(ProblemLength)
	}
	if wrongLanguage(mailAddress.ReplaceAllString(webAddress.ReplaceAllString(after, ""), ""), a.target) {
		p.add(ProblemLanguage)
	}
	return pieces, p
}

func plainText(pieces []parsers.Piece, atoms bool) string {
	var b strings.Builder
	for _, p := range pieces {
		if p.Atom && !atoms {
			b.WriteByte(' ')
			continue
		}
		b.WriteString(p.Text)
	}
	return b.String()
}

func fold(s string) string { return strings.ToLower(norm.NFC.String(s)) }

// lengthFits compares lengths, with one Chinese, Japanese or Korean sign counted as three letters. Short texts vary a lot, so they get room.
func lengthFits(before, after string) bool {
	size := func(s string) int {
		n := utf8.RuneCountInString(s)
		for _, r := range s {
			if unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul) {
				n += 2
			}
		}
		return n
	}
	b, a := size(before), size(after)
	return a <= 3*b+40 && (b < 40 || a*4 >= b)
}
