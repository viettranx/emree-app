package lang

import (
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Number writes a number for people, with all its decimals: 1.234.567,5 or 1,234,567.5.
func Number(f float64) string { return figure(strconv.FormatFloat(f, 'f', -1, 64)) }

// Rounded is Number with at most so many decimals, and no zeros at the end.
func Rounded(f float64, decimals int) string {
	s := strconv.FormatFloat(f, 'f', decimals, 64)
	if strings.Contains(s, ".") {
		s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	}
	return figure(s)
}

// Fixed is Number with exactly so many decimals: 1,50 or 1.50.
func Fixed(f float64, decimals int) string {
	return figure(strconv.FormatFloat(f, 'f', decimals, 64))
}

func figure(s string) string {
	thousand, point := ".", ","
	if IsEnglish() {
		thousand, point = ",", "."
	}
	whole, rest, _ := strings.Cut(s, ".")
	sign := ""
	if strings.HasPrefix(whole, "-") {
		sign, whole = "-", whole[1:]
	}
	for i := len(whole) - 3; i > 0; i -= 3 {
		whole = whole[:i] + thousand + whole[i:]
	}
	if rest != "" {
		rest = point + rest
	}
	return sign + whole + rest
}

// Day writes a day: 24/12/2026 or 24 Dec 2026.
func Day(t time.Time) string {
	if IsEnglish() {
		return t.Format("2 Jan 2006")
	}
	return t.Format("02/01/2006")
}

var weekdays = [...]string{"Chủ nhật", "thứ Hai", "thứ Ba", "thứ Tư", "thứ Năm", "thứ Sáu", "thứ Bảy"}

// Weekday names the day of the week inside a sentence.
func Weekday(t time.Time) string { return T(weekdays[t.Weekday()]) }

// ShortDay is a day without its year: 24/12 or 24 Dec.
func ShortDay(t time.Time) string {
	if IsEnglish() {
		return t.Format("2 Jan")
	}
	return t.Format("02/01")
}

// Month writes a month: 12/2026 or Dec 2026.
func Month(t time.Time) string {
	if IsEnglish() {
		return t.Format("Jan 2006")
	}
	return t.Format("01/2006")
}

// As is T for a word that English has several words for. Sense names the one that is meant; its key in the files is "sense#word".
func As(sense, word string) string {
	if IsEnglish() {
		if en, ok := texts()[sense+"#"+word]; ok {
			return en
		}
	}
	return T(word)
}

// ToEnglish is what As gives when English was chosen, whatever the language is now. It is for finding names that stand in files of the person in either language.
func ToEnglish(sense, word string) string {
	if en, ok := texts()[sense+"#"+word]; ok {
		return en
	}
	if en, ok := texts()[word]; ok {
		return en
	}
	return word
}

var hole = regexp.MustCompile(`%[sd]`)

// Same says whether a and b are one name the app gave, each in the language it had at that time. A workflow keeps such names, and has to find them later too.
// formats are the texts with one %s or %d that names were made with.
func Same(a, b string, formats ...string) bool { return inEnglish(a, formats) == inEnglish(b, formats) }

func inEnglish(name string, formats []string) string {
	if en, ok := texts()[name]; ok {
		return en
	}
	for _, f := range formats {
		before, after, _ := strings.Cut(hole.ReplaceAllLiteralString(f, "\x00"), "\x00")
		if len(name) <= len(before)+len(after) || !strings.HasPrefix(name, before) || !strings.HasSuffix(name, after) {
			continue
		}
		if en, ok := texts()[f]; ok {
			return hole.ReplaceAllLiteralString(en, name[len(before):len(name)-len(after)])
		}
	}
	return name
}
