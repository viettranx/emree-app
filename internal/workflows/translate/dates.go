package translate

import (
	"math/big"
	"regexp"
	"strconv"
	"strings"
)

// date has 0 for what is not said. either means that day and month may be the other way round, as in the English "05/03/2025".
type date struct {
	day, month, year int
	either           bool
	named            bool   // the month is a name
	rest             []fact // after a match: what only this side said
}

func small(n int) fact {
	return fact{text: strconv.Itoa(n), digits: strconv.Itoa(n), value: new(big.Rat).SetInt64(int64(n)), small: n}
}

func (d *date) parts() []fact {
	var out []fact
	if d.day > 0 {
		out = append(out, small(d.day))
	}
	if d.month > 0 {
		m := small(d.month)
		m.roles, m.shared = month, true
		if d.named { // "March" is only a month, never a 3
			m.digits, m.value = "", nil
		}
		out = append(out, m)
	}
	return append(out, d.years()...)
}

func (d *date) years() []fact {
	if d.year == 0 {
		return nil
	}
	y := small(d.year)
	y.shared = true
	return []fact{y}
}

func (d *date) same(x *date) bool {
	year := d.year == 0 || x.year == 0 || d.year == x.year || (d.year < 100 || x.year < 100) && d.year%100 == x.year%100
	if !year || (d.day == 0) != (x.day == 0) {
		return false
	}
	return d.day == x.day && d.month == x.month || (d.either || x.either) && d.day == x.month && d.month == x.day
}

const monthName = `(Jan(?:uary)?|Feb(?:ruary)?|Mar(?:ch)?|Apr(?:il)?|May|June?|July?|Aug(?:ust)?|Sept?(?:ember)?|Oct(?:ober)?|Nov(?:ember)?|Dec(?:ember)?)\.?`

func monthOf(name string) int {
	return strings.Index("janfebmaraprmayjunjulaugsepoctnovdec", strings.ToLower(name[:3]))/3 + 1
}

// datePattern says which group holds day, month and year; 0 means that it is not said. langs is empty for all languages.
type datePattern struct {
	re               *regexp.Regexp
	langs            string
	day, month, year int
}

// Longer forms come first. A sign that was read once is not read again.
var datePatterns = []datePattern{
	{regexp.MustCompile(`(?i)(?:ngày\s+)?(\d{1,2})\s+tháng\s+(\d{1,2})\s*(?:,?\s*năm\s+|/)(\d{4})`), "vi", 1, 2, 3},
	{regexp.MustCompile(`(?i)(?:ngày|mùng|mồng)\s+(\d{1,2})\s+tháng\s+(\d{1,2})`), "vi", 1, 2, 0},
	{regexp.MustCompile(`(?i)tháng\s+(\d{1,2})\s*(?:/|-|,?\s*năm\s+)\s*(\d{4})`), "vi", 0, 1, 2},
	{regexp.MustCompile(`(\d{4})\s?[年년]\s?(\d{1,2})\s?[月월]\s?(\d{1,2})\s?[日일号號]`), "zh ja ko", 3, 2, 1},
	{regexp.MustCompile(`(\d{4})\s?[年년]\s?(\d{1,2})\s?[月월]`), "zh ja ko", 0, 2, 1},
	{regexp.MustCompile(`(\d{1,2})\s?[月월]\s?(\d{1,2})\s?[日일号號]`), "zh ja ko", 2, 1, 0},
	{regexp.MustCompile(monthName + `\s+(\d{1,2})(?:st|nd|rd|th)?,?\s+(\d{4})`), "en", 2, 1, 3},
	{regexp.MustCompile(`(\d{1,2})(?:st|nd|rd|th)?\s+(?:day\s+)?(?:of\s+)?` + monthName + `,?\s+(\d{4})`), "en", 1, 2, 3},
	{regexp.MustCompile(monthName + `,?\s+(\d{4})`), "en", 0, 1, 2},
	{regexp.MustCompile(monthName + `\s+(\d{1,2})(?:st|nd|rd|th)?`), "en", 2, 1, 0},
	{regexp.MustCompile(`(\d{1,2})(?:st|nd|rd|th)?\s+(?:day\s+)?(?:of\s+)?` + monthName), "en", 1, 2, 0},
	{regexp.MustCompile(`(\d{4})[-/.](\d{1,2})[-/.](\d{1,2})`), "", 3, 2, 1},
	{regexp.MustCompile(`(\d{1,2})\s?/\s?(\d{1,2})\s?/\s?(\d{4}|\d{2})`), "", 1, 2, 3},
	{regexp.MustCompile(`(\d{1,2})-(\d{1,2})-(\d{4})`), "", 1, 2, 3},
	{regexp.MustCompile(`(\d{1,2})\.(\d{1,2})\.(\d{4})`), "", 1, 2, 3},
	{regexp.MustCompile(`(?i)ngày\s+(\d{1,2})[/-](\d{1,2})`), "vi", 1, 2, 0},
}

// alone makes sure that a match is not the middle of a longer number, code or word.
func alone(s string, from, to int) bool {
	before, after := byte(' '), byte(' ')
	if from > 0 {
		before = s[from-1]
	}
	if to < len(s) {
		after = s[to]
	}
	letter := func(b byte) bool { return b >= '0' && b <= '9' || b|32 >= 'a' && b|32 <= 'z' }
	signs := "/.,:"
	if m := s[from:to]; strings.Contains(m, "-") && !strings.Contains(m, "/") {
		signs += "-" // elsewhere it stands between two dates
	}
	next := to+1 < len(s) && s[to+1] >= '0' && s[to+1] <= '9' // "3.5" behind "ngày 1"
	first, last := s[from], s[to-1]
	return !(letter(first) && (letter(before) || before < 0x80 && strings.IndexByte(signs, before) >= 0)) && !(letter(last) && letter(after)) && !(strings.IndexByte(signs, after) >= 0 && next)
}

func dates(s, lang string) ([]fact, string) {
	var out []fact
	for _, p := range datePatterns {
		if p.langs != "" && (lang == "" || !strings.Contains(p.langs, lang)) {
			continue
		}
		for _, m := range p.re.FindAllStringSubmatchIndex(s, -1) {
			group := func(i int) string {
				if i == 0 {
					return ""
				}
				return s[m[2*i]:m[2*i+1]]
			}
			d := &date{}
			d.day, _ = strconv.Atoi(group(p.day))
			d.year, _ = strconv.Atoi(group(p.year))
			if name := group(p.month); name[0] > '9' {
				d.month, d.named = monthOf(name), true
			} else {
				d.month, _ = strconv.Atoi(name)
			}
			if p.langs == "" && p.day == 1 && lang != "vi" { // English writes both orders
				if d.month > 12 {
					d.day, d.month = d.month, d.day
				}
				d.either = d.day <= 12
			}
			if d.month < 1 || d.month > 12 || p.day > 0 && (d.day < 1 || d.day > 31) || !alone(s, m[0], m[1]) {
				continue
			}
			out = append(out, fact{text: s[m[0]:m[1]], from: m[0], to: m[1], day: d})
		}
		for _, f := range out {
			s = blank(s, f.from, f.to)
		}
	}
	return out, s
}

// clock is a time of day in minutes. loose means that morning or afternoon is not said: "2:30".
type clock struct {
	minutes int
	loose   bool
	written [2]int // hour and minutes as they stand there
}

func (c *clock) parts() []fact {
	h := small(c.written[0])
	h.roles = hour
	if c.written[1] == 0 {
		return []fact{h}
	}
	return []fact{h, small(c.written[1])}
}

const half = `(?i:(a\.?m\b\.?|sáng)|(p\.?m\b\.?|trưa|chiều|tối|đêm))`

var (
	clockFull = regexp.MustCompile(`(?i:lúc\s+)?(\d{1,2})\s?(?:h|H|:|giờ|時|时|시|点|點)\s?(\d{2})(?:\s?(?:phút|p\b|分|분))?(?:\s?` + half + `)?`)
	clockHour = regexp.MustCompile(`(\d{1,2})\s?(?:h|giờ|o'clock)?\s?` + half)
	clockAsia = regexp.MustCompile(`(?:(午前|上午|早上|오전)|(午後|下午|晚上|오후))\s?(\d{1,2})\s?[時时시点點](?:\s?(\d{1,2})\s?[分분]|(半|\s?반))?`)
	afternoon = regexp.MustCompile(`(?i)chiều|tối|trưa|afternoon|evening|p\.?m\b|午後|下午|晚上|오후`)
)

func clocks(s, lang string) ([]fact, string) {
	if lang == "" {
		return nil, s
	}
	var out []fact
	read := func(re *regexp.Regexp, hourAt, minuteAt, am, pm int) {
		for _, m := range re.FindAllStringSubmatchIndex(s, -1) {
			has := func(i int) bool { return i > 0 && m[2*i] >= 0 }
			num := func(i int) int {
				if !has(i) {
					return 0
				}
				n, _ := strconv.Atoi(s[m[2*i]:m[2*i+1]])
				return n
			}
			h, minutes := num(hourAt), num(minuteAt)
			if re == clockAsia && has(5) {
				minutes = 30
			}
			if h > 24 || minutes > 59 || !alone(s, m[0], m[1]) {
				continue
			}
			c := &clock{written: [2]int{h, minutes}}
			// "08:30" with a zero is the 24-hour way.
			c.loose = !has(am) && !has(pm) && h >= 1 && h <= 12 && s[m[2*hourAt]] != '0'
			night := has(pm) && strings.EqualFold(s[m[2*pm]:m[2*pm+1]], "đêm")
			switch {
			case has(am) && h == 12, night && h == 12:
				h = 0
			case has(pm) && h < 12 && !(night && h < 6) && !(h == 11 && strings.EqualFold(s[m[2*pm]:m[2*pm+1]], "trưa")):
				h += 12
			}
			c.minutes = h*60 + minutes
			out = append(out, fact{text: s[m[0]:m[1]], from: m[0], to: m[1], clock: c})
		}
		for _, f := range out {
			s = blank(s, f.from, f.to)
		}
	}
	read(clockAsia, 3, 4, 1, 2)
	read(clockFull, 1, 2, 3, 4)
	read(clockHour, 1, 0, 2, 3)
	return out, s
}

// matchTimes pairs dates with dates and times with times. When both sides have one left, they contradict each other.
func matchTimes(want, have []fact, translation string) (missing []string) {
	for i := range want {
		w := &want[i]
		for j := range have {
			h := &have[j]
			if w.matched || h.matched {
				continue
			}
			switch {
			case w.day != nil && h.day != nil && w.day.same(h.day):
				if w.day.year == 0 {
					h.day.rest = h.day.years()
				} else if h.day.year == 0 {
					w.day.rest = w.day.years()
				}
				w.matched, h.matched = true, true
			case w.clock != nil && h.clock != nil:
				far := (w.clock.minutes - h.clock.minutes) % 720
				loose := w.clock.loose || h.clock.loose && afternoon.MatchString(translation)
				if w.clock.minutes == h.clock.minutes || far == 0 && loose {
					w.matched, h.matched = true, true
				}
			case w.clock != nil && sameHour(w.clock, *h), h.clock != nil && sameHour(h.clock, *w):
				w.matched, h.matched = true, true
			}
		}
	}
	left := func(list []fact, ok func(fact) bool) (out []string) {
		for _, f := range list {
			if !f.matched && ok(f) {
				out = append(out, f.text)
			}
		}
		return out
	}
	for _, ok := range []func(fact) bool{
		func(f fact) bool { return f.day != nil && f.day.day > 0 },
		func(f fact) bool { return f.day != nil && f.day.day == 0 },
		func(f fact) bool { return f.clock != nil },
	} {
		if a, b := left(want, ok), left(have, ok); len(a) > 0 && len(b) > 0 {
			missing = append(missing, a...)
		}
	}
	return missing
}

// sameHour compares "8:00" with "8h", which is not read as a time because it can also mean eight hours.
func sameHour(c *clock, f fact) bool {
	if f.roles&hour == 0 || c.minutes%60 != 0 || f.day != nil {
		return false
	}
	return c.minutes == f.small*60 || f.small <= 12 && (c.minutes-f.small*60)%720 == 0
}

var (
	hourSign     = regexp.MustCompile(`(?i)^\s?(?:h|giờ|o'clock|時|时|시|点|點)`)
	someMonth    = regexp.MustCompile(`(?i)tháng\s+\d|\d\s?[月월]`)
	someWeekday  = regexp.MustCompile(`(?i)thứ\s+[2-7]`)
	monthOfYear  = regexp.MustCompile(`^/\d{4}(?:\D|$)`)
	dayAndMonth  = regexp.MustCompile(`^/\d{1,2}(?:\D|$)`)
	behindOfDate = regexp.MustCompile(`(?:^|\D)\d{1,2}/$`)
)

// roles says what else a small number can be, from the words around it. In "tháng 3, 4 và 5" all three are months.
func roles(s string, f fact, lang string) (int, role) {
	n, err := strconv.Atoi(f.digits)
	if err != nil || n > 31 || f.zeros > 0 {
		return 0, 0
	}
	var r role
	before, after := s[:f.from], s[f.to:]
	if n >= 1 && n <= 12 && (someMonth.MatchString(s) || monthOfYear.MatchString(after) || dayAndMonth.MatchString(after) || behindOfDate.MatchString(before)) {
		r |= month
	}
	if lang == "vi" && n >= 2 && n <= 7 && someWeekday.MatchString(s) {
		r |= weekday
	}
	if n <= 24 && hourSign.MatchString(after) {
		r |= hour
	}
	return n, r
}
