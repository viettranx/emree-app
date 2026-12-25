package grounding

import (
	"regexp"
	"strings"
	"unicode"

	"localai/internal/lang"
)

// Keep leaves out the sentences with a figure or day that stands nowhere in the material, and names those figures. The other sentences stay
// in their lines. A sentence keeps at most longest letters; 0 means all.
func (s *Source) Keep(text string, longest int) (kept string, missing []string) {
	var lines []string
	for l := range strings.Lines(text) {
		var keep []string
		for _, sentence := range sentences(strings.TrimSpace(l)) {
			if r := []rune(sentence); longest > 0 && len(r) > longest {
				sentence = string(r[:longest]) + "…"
			}
			sentence = s.tidy(sentence)
			if wrong := s.Missing(sentence); len(wrong) > 0 {
				missing = append(missing, wrong...)
			} else if sentence != "" {
				keep = append(keep, sentence)
			}
		}
		if len(keep) > 0 {
			lines = append(lines, strings.Join(keep, " "))
		}
	}
	return strings.Join(lines, "\n"), missing
}

// mixed is a whole number whose groups of three are divided by points and commas at once, which is no way of writing a number.
var mixed = regexp.MustCompile(`\d{1,3}(?:[.,]\d{3}){2,}`)

// tidy writes such a number the way of the language when it stands in the material: 63,750.000 is 63.750.000.
func (s *Source) tidy(text string) string {
	return mixed.ReplaceAllStringFunc(text, func(n string) string {
		if !strings.Contains(n, ".") || !strings.Contains(n, ",") || !s.codes[onlyDigits(n)] {
			return n
		}
		if lang.IsEnglish() {
			return strings.ReplaceAll(n, ".", ",")
		}
		return strings.ReplaceAll(n, ",", ".")
	})
}

// sentences cuts behind a full stop with a space after it, so that no number is cut. The "1." of a list stays with its words.
func sentences(s string) (out []string) {
	from := 0
	for i := 0; i+1 < len(s); i++ {
		if strings.ContainsRune(".!?", rune(s[i])) && s[i+1] == ' ' && strings.ContainsFunc(s[from:i], unicode.IsLetter) && !shortened(s[from:i+1]) {
			out = append(out, strings.TrimSpace(s[from:i+1]))
			from = i + 1
		}
	}
	return append(out, strings.TrimSpace(s[from:]))
}
