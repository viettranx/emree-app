package grounding

import (
	"regexp"
	"slices"
	"strconv"
	"strings"

	"localai/internal/lang"
)

// What English pages write and Vietnamese ones do not: 1.25B, 840M, 24 Dec 2026, (in millions). It is read only while the app speaks
// English, because in a Vietnamese text "5B" is a class and "5M" may be anything.

const monthIn = `(Jan(?:uary)?|Feb(?:ruary)?|Mar(?:ch)?|Apr(?:il)?|May|June?|July?|Aug(?:ust)?|Sep(?:t(?:ember)?)?|Oct(?:ober)?|Nov(?:ember)?|Dec(?:ember)?)`

var (
	figureEnglish  = regexp.MustCompile(`(?i)(` + digitsIn + `(?: \d{3})*)(?:\s*(%|phần trăm|percent)|\s*(` + unitIn + `)(?:$|[^\p{L}\d])|((?-i:[BM]))(?:$|[^\p{L}\d]))?`)
	letters        = map[string]float64{"B": 1e9, "M": 1e6}
	headingEnglish = regexp.MustCompile(`(?i)\([^()\n\d]{0,20}?\b(thousand|million|billion)s?\b`)
	// Small letters are left out, because "may" and "mar" are words too.
	namedDay       = regexp.MustCompile(`(?:\b(\d{1,2})\s?[–-]\s?)?\b(\d{1,2})(?:st|nd|rd|th)?\s+` + monthIn + `\b(?:,?\s+(\d{4})\b)?|\b` + monthIn + `\s+(\d{1,2})(?:st|nd|rd|th)?\b(?:,?\s+(\d{4})\b)?`)
	measuresInText = regexp.MustCompile(`(?i)^\s*(?:days?|weeks?|months?|years?|hours?|minutes?|times|tons?|dong)\b`)
	abbreviations  = []string{"vs.", "mr.", "ms.", "mrs.", "dr.", "no.", "approx.", "e.g.", "i.e.", "st."}

	numeralsEnglish = []string{"zero", "one", "two", "three", "four", "five", "six", "seven", "eight", "nine", "ten"}
	monthsEnglish   = []string{"Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"}
)

func measureEnglish(after string) bool { return lang.IsEnglish() && measuresInText.MatchString(after) }

// shortened says whether a text ends with a short word that has a full stop of its own.
func shortened(s string) bool {
	if !lang.IsEnglish() {
		return false
	}
	word := strings.ToLower(strings.TrimLeft(s[strings.LastIndex(s, " ")+1:], "(“\""))
	return slices.Contains(abbreviations, word)
}

// dayNamed is a day whose month has its name. First is where a span such as "5–11 Oct" begins, or empty.
type dayNamed struct {
	from, to                int
	year, month, day, first string
}

func namedDays(text string) (out []dayNamed) {
	if !lang.IsEnglish() {
		return nil
	}
	for _, at := range namedDay.FindAllStringSubmatchIndex(text, -1) {
		m := func(i int) string {
			if at[2*i] < 0 {
				return ""
			}
			return text[at[2*i]:at[2*i+1]]
		}
		x := dayNamed{from: at[0], to: at[1], first: m(1), day: m(2), month: m(3), year: m(4)}
		if x.day == "" {
			x.month, x.day, x.year = m(5), m(6), m(7)
		}
		if n, _ := strconv.Atoi(x.day); n < 1 || n > 31 {
			continue
		}
		x.day, x.month = plain(x.day), strconv.Itoa(slices.Index(monthsEnglish, x.month[:3])+1)
		if x.first != "" {
			x.first = plain(x.first)
		}
		out = append(out, x)
	}
	return out
}

func (s *Source) readEnglish(text string) {
	if !lang.IsEnglish() {
		return
	}
	for _, m := range headingEnglish.FindAllStringSubmatch(text, -1) {
		s.scales[units[strings.ToLower(m[1])]] = true
	}
	for _, x := range namedDays(text) {
		s.named = true
		for _, d := range []string{x.first, x.day} {
			if d == "" {
				continue
			}
			s.days[x.month+"-"+d] = true
			if x.year != "" {
				s.days[x.year+"-"+x.month+"-"+d] = true
			}
		}
	}
}
