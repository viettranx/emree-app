// Package grounding compares the figures of a text with the material it was written from. It says what does not stand in the
// material, never what is right or wrong: a sum the writer worked out himself does not stand in it either.
package grounding

import (
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// Source knows the figures, days and words of the material.
type Source struct {
	amounts map[string]bool // false: a reading that is only possible, such as 45.000 as forty-five
	values  []float64       // the likely ones, for figures that were rounded
	bare    map[string]bool // written without a unit
	percent map[string]bool
	scales  map[float64]bool // units that stand in a heading: (triệu đồng)
	runs    map[string]bool  // rows of digits, without zeros in front
	codes   map[string]bool  // the digits of long numbers, whatever stands between them
	days    map[string]bool  // "3-12" and "2026-3-12"
	words   map[string]bool
	named   bool // some of its days have the name of their month
}

const (
	digitsIn = `\d[\d.,]*`
	unitIn   = `(?:nghìn|ngàn|triệu|tỷ|tỉ|tr|k|thousand|million|billion)`
)

var (
	figure  = regexp.MustCompile(`(?i)(` + digitsIn + `(?: \d{3})*)(?:\s*(%|phần trăm|percent)|\s*(` + unitIn + `)(?:$|[^\p{L}\d]))?`)
	heading = regexp.MustCompile(`(?i)(?:\(|đvt|đơn vị(?: tính)?)[^()\n\d]{0,20}?(nghìn|ngàn|triệu|tỷ|tỉ)|(?:\(|đvt:?|đơn vị(?: tính)?:?)\s*(1[.,]000(?:[.,]000)?)`)
	day     = regexp.MustCompile(`(?i)(\d{4})-(\d{1,2})-(\d{1,2})|(\d{1,2})[/.-](\d{1,2})[/.-](\d{4}|\d{2})|(\d{1,2})/(\d{1,2})|(\d{1,2})\s+tháng\s+(\d{1,2})(?:\s*(?:năm|/|,)?\s*(\d{4}))?`)
	run     = regexp.MustCompile(`\d+`)
	units   = map[string]float64{"": 1, "nghìn": 1e3, "ngàn": 1e3, "k": 1e3, "triệu": 1e6, "tr": 1e6, "tỷ": 1e9, "tỉ": 1e9, "thousand": 1e3, "million": 1e6, "billion": 1e9}
)

func key(v float64) string {
	if r := math.Round(math.Abs(v)*1e6) / 1e6; !math.IsInf(r, 0) {
		v = r
	}
	return strconv.FormatFloat(v, 'f', -1, 64)
}

func plain(digits string) string {
	if s := strings.TrimLeft(digits, "0"); s != "" {
		return s
	}
	return "0"
}

func onlyDigits(s string) string {
	return strings.Map(func(r rune) rune {
		if r < '0' || r > '9' {
			return -1
		}
		return r
	}, s)
}

// Words divides a text into its words, in small letters.
func Words(s string) []string {
	return strings.FieldsFunc(strings.ToLower(norm.NFC.String(s)), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
}

// readings gives the numbers that a figure may stand for: Vietnamese and English writing mix in one file.
func readings(s string) (likely, possible []float64) {
	s = strings.TrimRight(strings.ReplaceAll(s, " ", ""), ".,")
	points, commas := strings.Count(s, "."), strings.Count(s, ",")
	parse := func(thousands, decimal string) []float64 {
		v, err := strconv.ParseFloat(strings.Replace(strings.ReplaceAll(s, thousands, ""), decimal, ".", 1), 64)
		if err != nil {
			return nil
		}
		return []float64{v}
	}
	switch at := strings.LastIndexAny(s, ".,"); {
	case points+commas == 0:
		return parse(",", "."), nil
	case points > 0 && commas > 0 && s[at] == ',', points > 1:
		return parse(".", ","), nil
	case points > 0 && commas > 0, commas > 1:
		return parse(",", "."), nil
	case len(s)-at != 4 || s[0] == '0' || at > 3: // no group of three
		return parse(" ", string(s[at])), nil
	case s[at] == '.':
		return parse(".", ","), parse(",", ".")
	default:
		return append(parse(".", ","), parse(",", ".")...), nil
	}
}

// New reads the material. Everything the writer was given belongs to it: files, results, the question, today's date.
func New(texts ...string) *Source {
	s := &Source{map[string]bool{}, nil, map[string]bool{}, map[string]bool{}, map[float64]bool{}, map[string]bool{}, map[string]bool{}, map[string]bool{}, map[string]bool{}, false}
	for _, t := range texts {
		s.read(norm.NFC.String(t))
	}
	slices.Sort(s.values)
	s.values = slices.Compact(s.values)
	return s
}

func (s *Source) read(text string) {
	for _, m := range heading.FindAllStringSubmatch(text, -1) {
		if m[1] != "" {
			s.scales[units[strings.ToLower(m[1])]] = true
		} else {
			s.scales[math.Pow(10, float64(len(onlyDigits(m[2]))-1))] = true
		}
	}
	for _, f := range figures(text) {
		for i, part := range f.parts() {
			likely, possible := readings(part)
			for _, v := range likely {
				if f.percent {
					s.percent[key(v)] = true
				} else if f.unit == 1 {
					s.bare[key(v)] = true
				}
				s.add(v * f.unit)
				s.amounts[key(v)] = true
			}
			if i == 0 && f.sum != 0 {
				s.add(f.sum)
			}
			for _, v := range possible {
				for _, k := range []string{key(v), key(v * f.unit)} {
					s.amounts[k] = s.amounts[k]
				}
			}
			if d := onlyDigits(part); len(d) >= 7 {
				s.codes[d] = true
			}
		}
	}
	for _, r := range run.FindAllString(text, -1) {
		s.runs[plain(r)] = true
	}
	for _, m := range day.FindAllStringSubmatch(text, -1) {
		if y, mo, d, ok := parts(m); ok {
			s.days[mo+"-"+d] = true
			if y != "" {
				s.days[y+"-"+mo+"-"+d] = true
			}
		}
	}
	s.readEnglish(text)
	for _, w := range Words(text) {
		s.words[w] = true
	}
}

func (s *Source) add(v float64) {
	s.amounts[key(v)] = true
	s.values = append(s.values, math.Abs(v))
}

// Amount is true when the number stands in the material in any way of writing it.
func (s *Source) Amount(v float64) bool { _, ok := s.amounts[key(v)]; return ok }

// Word is true when the word, in small letters, stands in the material.
func (s *Source) Word(w string) bool { return s.words[w] }

// Day is true when the parts of the day stand in the material, the month also by its English name.
func (s *Source) Day(t time.Time) bool {
	name := strings.ToLower(t.Month().String())
	month := s.runs[strconv.Itoa(int(t.Month()))] || s.words[name] || s.words[name[:3]]
	return month && s.runs[strconv.Itoa(t.Day())] && (s.runs[strconv.Itoa(t.Year())] || s.runs[strconv.Itoa(t.Year()%100)])
}

func parts(m []string) (year, month, d string, ok bool) {
	pick := [][3]int{{1, 2, 3}, {6, 5, 4}, {0, 8, 7}, {11, 10, 9}}
	for i, p := range pick {
		if m[p[2]] == "" {
			continue
		}
		if i != 2 {
			year = m[p[0]]
		}
		if len(year) == 2 {
			year = "20" + year
		}
		month, d = plain(m[p[1]]), plain(m[p[2]])
		a, _ := strconv.Atoi(month)
		b, _ := strconv.Atoi(d)
		return year, month, d, a >= 1 && a <= 12 && b >= 1 && b <= 31
	}
	return "", "", "", false
}
