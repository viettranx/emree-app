package speak

import (
	"regexp"
	"strings"
	"unicode"

	"localai/internal/parsers"
)

// figures are words that stand for numbers and signs. A text may have them as signs and the listener as words, or the other way round.
var figures = func() map[string]bool {
	out := map[string]bool{}
	for _, w := range strings.Fields("khong mot hai ba bon tu nam lam sau bay tam chin muoi tram nghin ngan trieu ty ti phay cham linh le ruoi phan dong gio phut giay ngay thang quy so h d vnd g") {
		out[w] = true
	}
	return out
}()

var thousands = regexp.MustCompile(`(\d)[.,](\d{3})\b`)

// differs says whether what was heard is too far from what was written. Accents and the way numbers are written do not count, because both change with the voice and the listener.
func differs(written, heard string) bool {
	a, x := tell(written)
	b, y := tell(heard)
	if n := distance(a, b); n >= 2 && float64(n) > 0.34*float64(max(len(a), 1)) {
		return true
	}
	return len(x) > 0 && len(x) == len(y) && strings.Join(x, " ") != strings.Join(y, " ")
}

// tell returns the words without figures, and the figures.
func tell(s string) (words, numbers []string) {
	for thousands.MatchString(s) {
		s = thousands.ReplaceAllString(s, "$1$2")
	}
	last := rune(0)
	s = strings.Map(func(r rune) rune {
		switch {
		case unicode.IsLetter(r), unicode.IsDigit(r):
			return r
		}
		return ' '
	}, parsers.Fold(s))
	var b strings.Builder
	for _, r := range s { // "17h30" is three things
		if last != 0 && last != ' ' && r != ' ' && unicode.IsDigit(last) != unicode.IsDigit(r) {
			b.WriteByte(' ')
		}
		b.WriteRune(r)
		last = r
	}
	for _, w := range strings.Fields(b.String()) {
		switch {
		case unicode.IsDigit(rune(w[0])):
			numbers = append(numbers, strings.TrimLeft(w, "0"))
		case !figures[w]:
			words = append(words, w)
		}
	}
	return words, numbers
}

// distance counts the words to change, add or leave out.
func distance(a, b []string) int {
	row := make([]int, len(b)+1)
	for j := range row {
		row[j] = j
	}
	for i := range a {
		before := row[0]
		row[0] = i + 1
		for j := range b {
			cost := before
			if a[i] != b[j] {
				cost++
			}
			before = row[j+1]
			row[j+1] = min(cost, row[j]+1, row[j+1]+1)
		}
	}
	return row[len(b)]
}
