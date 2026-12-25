package translate

import (
	"math/big"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"

	"localai/internal/parsers"
)

// The rule for numbers. Every number of the original must be in the translation, as often as in the original, and the translation may have no other.
//
// Two numbers are the same when they have the same value, each read the way its language writes numbers: "1.500.000" is "1,500,000",
// "3 tỷ 500 triệu" is "3.5 billion". If one of them cannot be read in one single way ("1.5" in Vietnamese text), they must be written the same,
// apart from point and comma changing places everywhere.
//
// Dates and times of day are compared as a whole, so "15 tháng 3 năm 2025" is "March 15, 2025" and "14h30" is "2:30 PM".
//
// A number in words may stand for the same number in digits on the other side, but nobody checks numbers that are in words on both sides.

// role is another way to read a small number.
type role uint8

const (
	month   role = 1 << iota
	weekday      // 1 is Sunday, 2 is Monday, as in "thứ 2"
	hour
)

// fact is one number of a text, or a date or time.
type fact struct {
	text   string
	from   int // place in the text
	to     int
	digits string   // as written, empty for a number in words
	zeros  int      // from the word after it, as in "3 triệu"
	value  *big.Rat // nil: not clear
	roles  role
	small  int  // the value for the roles
	free   bool // may be missing on the other side
	any    bool // a word such as "half": some number, but not clear which
	// six months, which can also be called half a year
	halfYear bool
	shared   bool // month or year of a date, which may be said once for two dates
	day      *date
	clock    *clock
	matched  bool
}

var numberToken = regexp.MustCompile(`\d+(?:[.,\x{00A0}\x{202F}]\d+)*`)

type scale struct {
	word  *regexp.Regexp
	not   *regexp.Regexp
	zeros int
}

// What can follow a number and multiply it. Some words begin like one but mean something else: "tỷ lệ" is a ratio, "3千米" is three kilometres.
var scales = []scale{
	{regexp.MustCompile(`(?i)^[ \x{00A0}]?(?:nghìn|ngàn) t[ỷỉ]`), nil, 12},
	{regexp.MustCompile(`(?i)^[ \x{00A0}]?trăm triệu`), nil, 8},
	{regexp.MustCompile(`(?i)^[ \x{00A0}]?trăm (?:nghìn|ngàn)`), nil, 5},
	{regexp.MustCompile(`(?i)^(?:[ \x{00A0}]?(?:nghìn|ngàn|thousand)|k)(?:\PL|$)`), nil, 3},
	{regexp.MustCompile(`(?i)^(?:[ \x{00A0}]?(?:triệu|million|mn)|tr)(?:\PL|$)`), nil, 6},
	{regexp.MustCompile(`(?i)^[ \x{00A0}]?(?:t[ỷỉ]|billion|bn)(?:\PL|$)`), regexp.MustCompile(`(?i)^.?t[ỷỉ] (?:lệ|số|giá|trọng|suất|phú)`), 9},
	{regexp.MustCompile(`(?i)^[ \x{00A0}]?trillion(?:\PL|$)`), nil, 12},
	{regexp.MustCompile(`^[千천][万萬만]`), nil, 7},
	{regexp.MustCompile(`^[百백][万萬만]`), nil, 6},
	{regexp.MustCompile(`^十[万萬]`), nil, 5},
	{regexp.MustCompile(`^[万萬만]`), nil, 4},
	{regexp.MustCompile(`^[億亿억]`), nil, 8},
	{regexp.MustCompile(`^[千천]`), regexp.MustCompile(`^千[米克瓦卡焦赫葉叶]`), 3},
}

var (
	// "m2" is a square metre, and its 2 is not a number.
	squareUnit = regexp.MustCompile(`(^|[^\pL])([cdkmCDKM]?[mM])[23²³]($|[^\pL\pN])`)
	months     = regexp.MustCompile(`(?i)^[ -]?(?:tháng|months?|个月|個月|か月|ヶ月|カ月|개월)`)
	eachWord   = regexp.MustCompile(`(?i)(?:^|\PL)(?:mỗi|each|per|every)(?:\PL|$)|每|毎|あたり|당`)
	halfMore   = regexp.MustCompile(`(?i)^ rưỡi`)
	// A point or comma right behind letters is part of a name: "v2.500". Money is the exception: "USD2.500".
	currency = regexp.MustCompile(`(?:USD|VND|VNĐ|EUR|JPY|CNY|RMB|KRW|GBP|SGD|THB|US|Rp)$`)
)

// clean gives digits and units one form.
func clean(s string) string {
	s = strings.Map(func(r rune) rune {
		switch {
		case r >= '０' && r <= '９':
			return r - '０' + '0'
		case r >= '₀' && r <= '₉': // CO₂
			return r - '₀' + '0'
		}
		return r
	}, norm.NFC.String(s))
	for range 2 { // twice, because two units can share the sign between them: "m2/m3"
		s = squareUnit.ReplaceAllString(s, "$1$2$3")
	}
	return s
}

// blank takes a stretch out of a text without moving the rest.
func blank(s string, from, to int) string {
	return s[:from] + strings.Repeat("\x00", to-from) + s[to:]
}

// facts lists the numbers of a text. An unknown language ("") gives only what is the same everywhere.
func facts(s, lang string) []fact {
	s = clean(s)
	out, s := dates(s, lang)
	times, s := clocks(s, lang)
	out = append(out, times...)
	var plain []fact
	for _, at := range numberToken.FindAllStringIndex(s, -1) {
		f := fact{digits: s[at[0]:at[1]], from: at[0], to: at[1]}
		rest := s[f.to:]
		for _, x := range scales {
			if m := x.word.FindString(rest); m != "" && (x.not == nil || !x.not.MatchString(rest)) {
				f.zeros = x.zeros
				f.to += len(strings.TrimRightFunc(m, func(r rune) bool { return !unicode.IsLetter(r) }))
				break
			}
		}
		f.text = s[f.from:f.to]
		if !strings.ContainsAny(f.digits, ".,") || !isName(s[:f.from]) {
			f.value = value(f.digits, f.zeros, lang)
		}
		if f.zeros > 0 && f.value != nil && halfMore.MatchString(s[f.to:]) { // "2 triệu rưỡi"
			f.value = new(big.Rat).Add(f.value, power(5, f.zeros-1))
			f.to += len(" rưỡi")
			f.text, f.digits = s[f.from:f.to], ""
		}
		if n := len(plain); n > 0 && lang != "" && partOfAmount(plain[n-1], f, s) { // "3 tỷ 500 triệu"
			last := &plain[n-1]
			last.value, last.zeros = new(big.Rat).Add(last.value, f.value), f.zeros
			last.to, last.digits, last.text = f.to, "", s[last.from:f.to]
			continue
		}
		f.small, f.roles = roles(s, f, lang)
		f.halfYear = f.digits == "6" && months.MatchString(s[f.to:])
		plain = append(plain, f)
	}
	for _, f := range plain {
		s = blank(s, f.from, f.to)
	}
	return append(append(out, plain...), words(s, lang)...)
}

func isName(before string) bool {
	r, _ := utf8.DecodeLastRuneInString(before)
	return (r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z') && !currency.MatchString(before)
}

// partOfAmount is true when b goes on where the amount a stopped.
func partOfAmount(a, b fact, s string) bool {
	if a.zeros == 0 || a.zeros <= b.zeros || a.value == nil || b.value == nil || b.value.Cmp(power(1, a.zeros)) >= 0 {
		return false
	}
	between := s[a.to:b.from]
	return b.zeros > 0 && strings.TrimSpace(between) == "" || between == "" // "3万5000"
}

func power(n int64, zeros int) *big.Rat {
	return new(big.Rat).SetInt(new(big.Int).Mul(big.NewInt(n), new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(zeros)), nil)))
}

var grouped = map[bool]*regexp.Regexp{
	true:  regexp.MustCompile(`^[1-9]\d{0,2}(?:\.\d{3})+(?:,\d+)?$`),
	false: regexp.MustCompile(`^[1-9]\d{0,2}(?:,\d{3})+(?:\.\d+)?$`),
}

// value reads a number the way a language writes it: Vietnamese has a comma before the decimals, our other languages a point.
// It returns nil when that does not work, as for phone numbers and codes.
func value(s string, zeros int, lang string) *big.Rat {
	if lang == "" || strings.ContainsAny(s, "\u00A0\u202F") {
		return nil
	}
	decimal, group := ".", ","
	if lang == "vi" {
		decimal, group = ",", "."
	}
	if grouped[lang == "vi"].MatchString(s) {
		s = strings.ReplaceAll(s, group, "")
	}
	if strings.Contains(s, group) || strings.Count(s, decimal) > 1 {
		return nil
	}
	if len(s) > 2 && s[0] == '0' && !strings.Contains(s, decimal) { // a code such as 007, not an amount
		return nil
	}
	v, ok := new(big.Rat).SetString(strings.Replace(s, decimal, ".", 1))
	if !ok {
		return nil
	}
	return v.Mul(v, power(1, zeros))
}

// rewritten gives the numbers that were copied as they stand the point and comma of the other language: "1,250" is "1.250" in Vietnamese,
// where "1,250" is a little more than one. A model often copies them, also when it is asked again. It returns nil when there is no such number.
func rewritten(pieces []parsers.Piece, original, from, to string) []parsers.Piece {
	copied := numberToken.FindAllString(clean(original), -1)
	var out []parsers.Piece
	for i, p := range pieces {
		if p.Atom {
			continue
		}
		text := numberToken.ReplaceAllStringFunc(p.Text, func(s string) string {
			other := strings.NewReplacer(".", ",", ",", ".").Replace(s)
			want, got := value(s, 0, from), value(other, 0, to)
			if other == s || !slices.Contains(copied, s) || want == nil || got == nil || want.Cmp(got) != 0 {
				return s
			}
			return other
		})
		if text != p.Text {
			if out == nil {
				out = slices.Clone(pieces)
			}
			out[i].Text = text
		}
	}
	return out
}

// sameShape is true when two numbers are written the same, or only point and comma changed places everywhere.
func sameShape(a, b string) bool {
	x, y := []rune(a), []rune(b)
	if len(x) != len(y) {
		return false
	}
	to, from := map[rune]rune{}, map[rune]rune{}
	for i := range x {
		if x[i] >= '0' && x[i] <= '9' || y[i] >= '0' && y[i] <= '9' {
			if x[i] != y[i] {
				return false
			}
			continue
		}
		if m, ok := to[x[i]]; ok && m != y[i] {
			return false
		}
		if m, ok := from[y[i]]; ok && m != x[i] {
			return false
		}
		to[x[i]], from[y[i]] = y[i], x[i]
	}
	return true
}

// same compares two numbers.
func same(w, h fact) bool {
	if w.roles&h.roles != 0 && w.small == h.small {
		return true
	}
	if w.value != nil && h.value != nil {
		return w.value.Cmp(h.value) == 0
	}
	return w.digits != "" && h.digits != "" && w.zeros == h.zeros && sameShape(w.digits, h.digits)
}

// checkNumbers returns the numbers of the original that the translation does not have, and whether it has others.
func checkNumbers(original, translation, from, to string) (missing []string, added bool) {
	if from == "" { // without the language nothing can be read, only compared as it is written
		to = ""
	}
	want, have := facts(original, from), facts(translation, to)
	if missing = matchTimes(want, have, clean(translation)); len(missing) > 0 {
		return missing, false
	}
	// Months and years that were said once may count for several dates: "từ ngày 15/3 đến ngày 20/3" and "March 15 to 20".
	shared := [2][]fact{}
	for i, list := range [][]fact{want, have} {
		for _, f := range list {
			if f.day != nil {
				shared[i] = append(shared[i], f.day.parts()...)
			}
		}
	}
	want, have = open(want), open(have)
	pair := func(ok func(w, h fact) bool) {
		for i := range want {
			for j := range have {
				if !want[i].matched && !have[j].matched && ok(want[i], have[j]) {
					want[i].matched, have[j].matched = true, true
				}
			}
		}
	}
	pair(func(w, h fact) bool {
		return w.digits != "" && w.digits == h.digits && w.zeros == h.zeros && same(w, h)
	}) // the closest first
	pair(func(w, h fact) bool { return !w.free && !h.free && same(w, h) })
	pair(func(w, h fact) bool { return w.free != h.free && same(w, h) })
	pair(func(w, h fact) bool { return w.any && h.value != nil && h.value.Cmp(power(1, 2)) <= 0 })
	// "6 tháng đầu năm" is the first half of the year, and "1個あたり" is "mỗi cái".
	pair(func(w, h fact) bool { return w.halfYear && h.any })
	each := eachWord.MatchString(translation)
	said := func(f fact, elsewhere []fact) bool {
		return f.shared && slices.ContainsFunc(elsewhere, func(x fact) bool { return x.shared && same(f, x) })
	}
	for _, w := range want {
		if !w.matched && !w.free && !said(w, shared[1]) && !(each && w.digits == "1" && w.zeros == 0) {
			missing = append(missing, w.text)
		}
	}
	for _, h := range have {
		if !h.matched && !h.free && !said(h, shared[0]) {
			added = true
		}
	}
	return missing, added
}

// open replaces the dates and times that are left by the numbers in them.
func open(list []fact) []fact {
	var out []fact
	for _, f := range list {
		switch {
		case f.matched && f.day == nil:
		case f.day != nil:
			parts := f.day.parts()
			if f.matched { // only a year that the other side did not say is still open
				parts = f.day.rest
			}
			out = append(out, parts...)
		case f.clock != nil:
			out = append(out, f.clock.parts()...)
		default:
			out = append(out, f)
		}
	}
	return out
}
