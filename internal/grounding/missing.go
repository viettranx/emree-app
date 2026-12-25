package grounding

import (
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"

	"localai/internal/lang"
)

// written is one figure as it stands in a text.
type written struct {
	from, to int
	digits   string
	percent  bool
	unit     float64
	sum      float64 // of "1 tỷ 200 triệu", on the first of the two
}

// parts divides "2026 120", which is no number written in groups of three.
func (w written) parts() []string {
	if head, _, spaced := strings.Cut(w.digits, " "); spaced && len(head) > 3 && head[0] != '0' {
		return strings.Fields(w.digits)
	}
	return []string{w.digits}
}

func figures(text string) (out []written) {
	find := figure
	if lang.IsEnglish() {
		find = figureEnglish
	}
	for _, m := range find.FindAllStringSubmatchIndex(text, -1) {
		w := written{from: m[2], digits: strings.TrimRight(text[m[2]:m[3]], ".,"), unit: 1}
		w.to = w.from + len(w.digits)
		if m[4] >= 0 {
			w.percent, w.to = true, m[5]
		} else if m[6] >= 0 && len(w.digits) == m[3]-m[2] {
			w.unit, w.to = units[strings.ToLower(text[m[6]:m[7]])], m[7]
		} else if len(m) > 8 && m[8] >= 0 && len(w.digits) == m[3]-m[2] {
			w.unit, w.to = letters[text[m[8]:m[9]]], m[9]
		}
		if n := len(out) - 1; n >= 0 && w.unit > 1 && w.unit < out[n].unit && strings.TrimSpace(text[out[n].to:w.from]) == "" {
			a, _ := readings(out[n].digits)
			b, _ := readings(w.digits)
			if len(a) > 0 && len(b) > 0 {
				out[n].sum = a[0]*out[n].unit + b[0]*w.unit
			}
		}
		out = append(out, w)
	}
	return out
}

var (
	number   = regexp.MustCompile(`(?m)^\s*(?:[-*#>]+\s*)?(?:\*\*)?\d{1,2}[.)]\s`) // of a list
	pointer  = regexp.MustCompile(`\[\d{1,3}(?:\s*[,;]\s*\d{1,3})*\]`)
	measure  = regexp.MustCompile(`(?i)^\s*(?:ngày|tuần|tháng|năm|giờ|phút|đồng|đ|vnđ|vnd|usd|kg|tấn|km|m2|m²|lần)(?:$|[^\p{L}])`)
	usual    = []string{"1/2", "1/3", "2/3", "1/4", "3/4", "24/7", "24/24", "50/50"}
	numerals = []string{"không", "một", "hai", "ba", "bốn", "năm", "sáu", "bảy", "tám", "chín", "mười"}
)

const small = 20 // whole numbers up to here are mostly counts of the writer's own points

// Missing gives the figures and days of a text that do not stand in the material, as they are written, each once.
// Numbers of a list, marks such as [2] and small counts are left alone.
func (s *Source) Missing(text string) []string {
	text = norm.NFC.String(text)
	blank := func(from, to int) { text = text[:from] + strings.Repeat(" ", to-from) + text[to:] }
	for _, p := range []*regexp.Regexp{number, pointer} {
		for _, at := range p.FindAllStringIndex(text, -1) {
			for i := at[0]; i < at[1]; i++ {
				if text[i] >= '0' && text[i] <= '9' {
					blank(i, i+1)
				}
			}
		}
	}
	type gap struct {
		at   int
		what string
	}
	var gaps []gap
	for _, at := range day.FindAllStringSubmatchIndex(text, -1) {
		if touches(text, at[0], at[1]) {
			continue
		}
		m := make([]string, len(at)/2)
		for i := range m {
			if at[2*i] >= 0 {
				m[i] = text[at[2*i]:at[2*i+1]]
			}
		}
		y, mo, d, ok := parts(m)
		if !ok {
			continue
		}
		if !slices.Contains(usual, m[0]) && !s.day(y, mo, d) {
			gaps = append(gaps, gap{at[0], strings.TrimSpace(m[0])})
		}
		blank(at[0], at[1])
	}
	for _, x := range namedDays(text) {
		if !touches(text, x.from, x.to) {
			if !s.day(x.year, x.month, x.day) {
				gaps = append(gaps, gap{x.from, text[x.from:x.to]})
			}
			blank(x.from, x.to)
		}
	}
	list := figures(text)
	for i := 0; i < len(list); i++ {
		w := list[i]
		if w.sum != 0 && s.near(w.sum, 2) {
			i++
			continue
		}
		if !s.stands(text, w) {
			gaps = append(gaps, gap{w.from, text[w.from:w.to]})
		}
	}
	slices.SortFunc(gaps, func(a, b gap) int { return a.at - b.at })
	var out []string
	for _, g := range gaps {
		if !slices.Contains(out, g.what) {
			out = append(out, g.what)
		}
	}
	return out
}

// touches is true when a day is only a part of something longer, such as a contract number.
func touches(text string, from, to int) bool {
	a, _ := utf8.DecodeLastRuneInString(text[:from])
	b, _ := utf8.DecodeRuneInString(text[to:])
	part := func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '/' || r == '-' }
	return part(a) || part(b)
}

func (s *Source) day(year, month, d string) bool {
	if year == "" {
		return s.days[month+"-"+d] || s.runs[d] && s.english(month)
	}
	// A letter names the year once and then only says "12/3".
	return s.days[year+"-"+month+"-"+d] || s.runs[year] && (s.days[month+"-"+d] && !s.otherYear(year, month, d) || s.runs[d] && s.english(month))
}

func (s *Source) otherYear(year, month, d string) bool {
	for k := range s.days {
		if strings.Count(k, "-") == 2 && strings.HasSuffix(k, "-"+month+"-"+d) && !strings.HasPrefix(k, year+"-") {
			return true
		}
	}
	return false
}

func (s *Source) english(month string) bool {
	if s.named { // its days were read
		return false
	}
	n, _ := strconv.Atoi(month)
	names := []string{"january", "february", "march", "april", "may", "june", "july", "august", "september", "october", "november", "december"}
	return n >= 1 && n <= 12 && (s.words[names[n-1]] || s.words[names[n-1][:3]])
}

func (s *Source) stands(text string, w written) bool {
	for _, part := range w.parts() {
		if !s.one(text, w, part) {
			return false
		}
	}
	return true
}

func (s *Source) one(text string, w written, digits string) bool {
	all := onlyDigits(digits)
	if len(all) >= 7 && s.codes[all] {
		return true
	}
	if w.unit > 1 && lang.IsEnglish() && s.words[strings.ToLower(text[w.from:w.to])] { // "5B" may be a class
		return true
	}
	likely, _ := readings(digits)
	whole := !strings.ContainsAny(digits, "., ")
	if whole && !w.percent && w.unit == 1 {
		n, err := strconv.Atoi(digits)
		if s.runs[plain(all)] && len(all) < 5 && !s.onlyInside(likely) {
			return true
		}
		if err == nil && n <= small {
			if !measure.MatchString(text[w.to:]) && !measureEnglish(text[w.to:]) {
				return true
			}
			return s.runs[plain(all)] || n < len(numerals) && s.words[numerals[n]] || lang.IsEnglish() && n < len(numeralsEnglish) && s.words[numeralsEnglish[n]]
		}
	}
	for _, v := range likely {
		switch {
		case w.percent:
			if s.percent[key(v)] || s.bare[key(v)] || s.bare[key(v/100)] || s.rounded(s.percent, v, decimals(digits)) {
				return true
			}
		case s.amounts[key(v*w.unit)], w.unit > 1 && s.scales[w.unit] && s.bare[key(v)]:
			return true
		case w.unit > 1 || !whole || v >= 10_000:
			if s.near(v*w.unit, 2) {
				return true
			}
		}
	}
	return false
}

// onlyInside is true when a row of digits stands in the material but only as a part of larger figures: 45 in 45.000.
func (s *Source) onlyInside(likely []float64) bool {
	for _, v := range likely {
		if s.amounts[key(v)] {
			return false
		}
	}
	for d := range s.days {
		for _, part := range strings.Split(d, "-") {
			if len(likely) > 0 && part == key(likely[0]) {
				return false
			}
		}
	}
	return true
}

func decimals(digits string) int {
	if at := strings.LastIndexAny(digits, ".,"); at >= 0 {
		return len(digits) - at - 1
	}
	return 0
}

// rounded is true when a figure of the material gives this one at so many places behind the comma.
func (s *Source) rounded(in map[string]bool, v float64, places int) bool {
	step := math.Pow(10, -float64(places))
	for k := range in {
		if x, err := strconv.ParseFloat(k, 64); err == nil && shortens(x, v, step) {
			return true
		}
	}
	return false
}

// near is true when a figure of the material stands behind v, which has at least so many digits that count.
func (s *Source) near(v float64, least int) bool {
	if s.amounts[key(v)] {
		return true
	}
	if v <= 0 {
		return false
	}
	counted := strings.TrimRight(onlyDigits(key(v)), "0")
	if strings.HasPrefix(key(v), "0.") {
		counted = strings.TrimLeft(counted, "0")
	}
	if len(counted) < least {
		return false
	}
	step := math.Pow(10, math.Floor(math.Log10(v))-float64(len(counted)-1))
	from, _ := slices.BinarySearch(s.values, v-step)
	for _, x := range s.values[from:] {
		if x > v+step {
			break
		}
		if shortens(x, v, step) {
			return true
		}
	}
	return false
}

func shortens(x, v, step float64) bool {
	n := math.Round(v / step)
	return math.Round(x/step) == n || math.Floor(x/step+1e-9) == n
}
