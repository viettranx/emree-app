package report

import (
	"math"
	"strings"
	"time"

	"localai/internal/lang"
)

// IsMoney says whether a unit is the đồng, however it is written.
func IsMoney(unit string) bool {
	switch strings.ToLower(strings.TrimSpace(unit)) {
	case "đ", "₫", "vnd", "vnđ", "đồng":
		return true
	}
	return false
}

// Plain writes a number the way of the language: 1.250.000 and 12,5, or 1,250,000 and 12.5. Money has no decimals, other numbers at most two.
func Plain(v float64, decimals int) string {
	s := lang.Rounded(v, decimals)
	if s == "-0" {
		return "0"
	}
	return s
}

// unitWord is a unit as it stands behind a number. Units are Vietnamese in the templates, whatever the language is.
func unitWord(v float64, unit string) string {
	if IsMoney(unit) {
		return "đ"
	}
	n := 2
	if math.Abs(v) == 1 {
		n = 1
	}
	return lang.Count(n, unit)
}

// Full writes a number with its unit and nothing left out: "1.250.000 đ", "12,5%", "48 đơn".
func Full(v float64, unit string) string {
	switch {
	case IsMoney(unit):
		return Plain(v, 0) + " đ"
	case unit == "%":
		return Plain(v, 1) + "%"
	case unit == "":
		return Plain(v, 2)
	}
	return Plain(v, 2) + " " + unitWord(v, unit)
}

// Short writes a large number the way it is said: "1,25 tỷ", "840 triệu", and in English "1.25B đ". Below a million it is Full.
func Short(v float64, unit string) string {
	return short(v, unit, lang.As("short", " tỷ"), lang.As("short", " triệu"))
}

// brief is Short for the narrow places of a chart.
func brief(v float64, unit string) string {
	if a := math.Abs(v); a < 1e6 {
		if IsMoney(unit) {
			return Plain(v, 0)
		}
		if unit == "%" {
			return Plain(v, 1) + "%"
		}
		return Plain(v, 2)
	}
	return short(v, "", lang.As("short", " tỷ"), lang.As("short", " tr"))
}

func short(v float64, unit, billion, million string) string {
	if unit == "%" {
		return Full(v, unit)
	}
	word, scaled := "", v
	for _, step := range []struct {
		size float64
		word string
	}{{1e9, billion}, {1e6, million}} {
		if x := three(v / step.size); math.Abs(x) >= 1 && (step.size == 1e9 || math.Abs(x) < 1000) {
			word, scaled = step.word, x
			break
		}
	}
	if word == "" {
		return Full(v, unit)
	}
	out := Plain(scaled, 2) + word
	if unit != "" && (!IsMoney(unit) || lang.IsEnglish()) { // "tỷ" says that it is money, "B" does not
		out += " " + unitWord(v, unit)
	}
	return out
}

// three keeps three figures that count: 1,25 · 12,5 · 125.
func three(v float64) float64 {
	a := math.Abs(v)
	switch {
	case a >= 100:
		return math.Round(v)
	case a >= 10:
		return math.Round(v*10) / 10
	}
	return math.Round(v*100) / 100
}

// Day writes "2026-12-24" as 24/12/2026 or 24 Dec 2026. Anything else comes back as it is.
func Day(s string) string {
	t, ok := dayOf(s)
	if !ok {
		return s
	}
	return lang.Day(t)
}

func dayOf(v any) (time.Time, bool) {
	s, ok := v.(string)
	if !ok {
		return time.Time{}, false
	}
	s = strings.TrimSpace(s)
	if t, err := time.Parse(time.DateOnly, s); err == nil {
		return t, true
	}
	if d, ok := parsersDay(s); ok {
		t, err := time.Parse(time.DateOnly, d)
		return t, err == nil
	}
	return time.Time{}, false
}

// signed puts a plus before what grew.
func signed(s string, v float64) string {
	if v > 0 {
		return "+" + s
	}
	return s
}
