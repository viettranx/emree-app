package parsers

import (
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// How numbers are written in a file.
const (
	GuessStyle = "auto"
	CommaIsDot = "vi" // 1.234,5
	DotIsDot   = "en" // 1,234.5
)

var (
	viNumber = regexp.MustCompile(`^-?(\d{1,3}(\.\d{3})+|\d+)(,\d+)?$`)
	enNumber = regexp.MustCompile(`^-?(\d{1,3}(,\d{3})+|\d+)(\.\d+)?$`)
	spaced   = regexp.MustCompile(`^-?\d{1,3}( \d{3})+([.,]\d+)?$`)
	currency = regexp.MustCompile(`(?i)\s*(đ|₫|vnđ|vnd|đồng)$`)
	codeLike = regexp.MustCompile(`^(\+\d|0\d|\d{16})`) // digits that are a name: a phone number, a code
	dateLike = regexp.MustCompile(`^(\d{1,4})[-/.](\d{1,2})[-/.](\d{1,4})(?:[ T,]+\d{1,2}:\d{2}.*)?$`)
)

// Number reads a number as people write it, with a currency behind it or not.
func Number(s, style string) (float64, bool) {
	s = strings.TrimSpace(currency.ReplaceAllString(strings.ReplaceAll(s, "\u00a0", " "), ""))
	if spaced.MatchString(s) {
		s = strings.ReplaceAll(s, " ", "")
	}
	switch {
	case style == CommaIsDot && viNumber.MatchString(s):
		s = strings.ReplaceAll(strings.ReplaceAll(s, ".", ""), ",", ".")
	case style == DotIsDot && enNumber.MatchString(s):
		s = strings.ReplaceAll(s, ",", "")
	default:
		return 0, false
	}
	v, err := strconv.ParseFloat(s, 64)
	return v, err == nil && !math.IsInf(v, 0)
}

// Day reads a day as it is usually written. A time behind it is left out.
func Day(s string, monthFirst bool) (string, bool) {
	m := dateLike.FindStringSubmatch(strings.TrimSpace(s))
	if m == nil {
		return "", false
	}
	year, month, day := m[3], m[2], m[1]
	if len(m[1]) == 4 {
		year, day = m[1], m[3]
	} else if monthFirst {
		month, day = m[1], m[2]
	}
	if len(year) == 2 {
		year = "20" + year
	}
	t, err := time.Parse("2006-1-2", year+"-"+month+"-"+day)
	return t.Format(time.DateOnly), err == nil
}

// Kinds turns the texts of a column into numbers or dates when most of them are some. What does not fit stays a text, so that nothing gets lost.
func Kinds(rows [][]any, wide int, style string, monthFirst, datesOnly bool) {
	sign := func(column int) (vi, en int) {
		for _, r := range rows {
			if s, ok := r[column].(string); ok {
				_, a := Number(s, CommaIsDot)
				_, b := Number(s, DotIsDot)
				if a && !b {
					vi++
				} else if b && !a {
					en++
				}
			}
		}
		return vi, en
	}
	usual := style
	if style == GuessStyle {
		vi, en := 0, 0
		for i := range wide {
			a, b := sign(i)
			vi, en = vi+a, en+b
		}
		if usual = CommaIsDot; en > vi {
			usual = DotIsDot
		}
	}
	for i := range wide {
		own := usual
		if style == GuessStyle {
			if vi, en := sign(i); vi > en {
				own = CommaIsDot
			} else if en > vi {
				own = DotIsDot
			}
		}
		texts, dates, numbers, named := 0, 0, 0, false
		for _, r := range rows {
			s, ok := r[i].(string)
			if !ok || s == "" {
				continue
			}
			texts++
			if _, ok := Day(s, monthFirst); ok {
				dates++
			} else if _, ok := Number(s, own); ok {
				numbers++
			}
			named = named || codeLike.MatchString(s) && dateLike.FindString(s) == "" && !strings.ContainsAny(s, ".,")
		}
		for _, r := range rows {
			s, ok := r[i].(string)
			if !ok {
				continue
			}
			if d, ok := Day(s, monthFirst); ok && dates*2 > texts {
				r[i] = d
			} else if v, ok := Number(s, own); ok && !datesOnly && !named && numbers*2 > texts {
				r[i] = v
			}
		}
	}
}
