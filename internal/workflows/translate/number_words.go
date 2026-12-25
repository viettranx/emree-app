package translate

import (
	"math/big"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// numeral is a word that is part of a number. Units are added, tens and hundreds multiply what is before them, and thousands close a group.
type numeral struct {
	add   int64
	times int64
	group int64
}

var numerals = map[string]map[string]numeral{
	"en": withUnits("one two three four five six seven eight nine ten eleven twelve thirteen fourteen fifteen sixteen seventeen eighteen nineteen", map[string]numeral{
		"twenty": {add: 20}, "thirty": {add: 30}, "forty": {add: 40}, "fifty": {add: 50}, "sixty": {add: 60}, "seventy": {add: 70}, "eighty": {add: 80}, "ninety": {add: 90},
		"hundred": {times: 100}, "thousand": {group: 1e3}, "million": {group: 1e6}, "billion": {group: 1e9},
		"first": {add: 1}, "second": {add: 2}, "third": {add: 3}, "fourth": {add: 4}, "fifth": {add: 5}, "sixth": {add: 6}, "seventh": {add: 7}, "eighth": {add: 8}, "ninth": {add: 9}, "tenth": {add: 10},
		"once": {add: 1}, "twice": {add: 2}, "single": {add: 1}, "double": {add: 2}, "thirds": {add: 3}, "quarterly": {add: 3},
	}),
	"vi": withUnits("một hai ba bốn năm sáu bảy tám chín", map[string]numeral{
		"mốt": {add: 1}, "tư": {add: 4}, "lăm": {add: 5}, "nhăm": {add: 5}, "bẩy": {add: 7}, "nhất": {add: 1}, "nhì": {add: 2}, "giêng": {add: 1}, "chạp": {add: 12},
		"mười": {add: 10}, "mươi": {times: 10}, "trăm": {times: 100}, "nghìn": {group: 1e3}, "ngàn": {group: 1e3}, "triệu": {group: 1e6}, "tỷ": {group: 1e9}, "tỉ": {group: 1e9},
	}),
	"zh": asian, "ja": asian, "ko": {
		"하나": {add: 1}, "한": {add: 1}, "둘": {add: 2}, "두": {add: 2}, "셋": {add: 3}, "세": {add: 3}, "넷": {add: 4}, "네": {add: 4}, "다섯": {add: 5}, "여섯": {add: 6}, "일곱": {add: 7}, "여덟": {add: 8}, "아홉": {add: 9}, "열": {add: 10}, "첫": {add: 1},
	},
}

var asian = func() map[string]numeral {
	m := map[string]numeral{"十": {times: 10}, "百": {times: 100}, "千": {times: 1000}, "万": {group: 1e4}, "萬": {group: 1e4}, "億": {group: 1e8}, "亿": {group: 1e8}, "两": {add: 2}, "兩": {add: 2}}
	for i, r := range []rune("一二三四五六七八九") {
		m[string(r)] = numeral{add: int64(i + 1)}
	}
	return m
}()

func withUnits(list string, m map[string]numeral) map[string]numeral {
	for i, w := range strings.Fields(list) {
		m[w] = numeral{add: int64(i + 1)}
	}
	return m
}

var (
	// "năm" is usually "year". It is five beside another numeral, in brackets, or before something that is counted.
	fiveAfter  = regexp.MustCompile(`^\s+(?:mươi|trăm|nghìn|ngàn|triệu|tỷ|tỉ|chục|ngày|tháng|tuần|giờ|phút|người|bên|bản|phần|lần|cái|chiếc|đợt|điều|khoản|điểm|thành viên|năm|đồng)(?:\PL|$)|^\s*\)`)
	fiveBefore = regexp.MustCompile(`(?:trăm|linh|lẻ|tháng|thứ|\()\s*$`)
	// These are numerals only in a few places: "đầu tư" is to invest, "tốt nhất" is best.
	needsOrder = regexp.MustCompile(`(?:thứ|tháng|quý|mươi|lần|hạng)\s+$`)

	vaguePart = regexp.MustCompile(`(?i)(?:^|\PL)(half|halves|dozens?|biannual\w*|semi\w*|nửa|rưỡi|chục|tá|半|半年|반)(?:\PL|$)|半`)
	// One letter alone is a number only behind such a word: "Quý I", but not "I agree".
	roman      = regexp.MustCompile(`(?:^|[^\pL\pN])(?:(?i:quý|điều|chương|phần|mục|khoản|kỳ|đợt|giai đoạn|phụ lục|quarter|part|phase|chapter|section|article|annex|appendix)\s+([IVX])|([IVX]{2,5}))(?:[^\pL\pN]|$)`)
	englishDay = regexp.MustCompile(`\b(Sun|Mon|Tues|Wednes|Thurs|Fri|Satur)days?\b`)
	vietDay    = regexp.MustCompile(`(?i)(chủ nhật|thứ hai|thứ ba|thứ tư|thứ năm|thứ sáu|thứ bảy)(?:\PL|$)`)
	asianDay   = regexp.MustCompile(`(?:星期|周|週)([日天一二三四五六])|([日月火水木金土])曜|([일월화수목금토])요일`)
	freeMonth  = regexp.MustCompile(`\b` + monthName + `(?:\W|$)`)
	vietMonth  = regexp.MustCompile(`(?i)tháng\s+(giêng|mười một|mười hai|một|hai|ba|tư|năm|sáu|bảy|tám|chín|mười|chạp)(?:\PL|$)`)
	fixedTime  = regexp.MustCompile(`(?i)\b(noon|midnight)\b`)
)

var vietMonths = map[string]int{"giêng": 1, "một": 1, "hai": 2, "ba": 3, "tư": 4, "năm": 5, "sáu": 6, "bảy": 7, "tám": 8, "chín": 9, "mười": 10, "mười một": 11, "mười hai": 12, "chạp": 12}

// words lists the numbers that are written in words. They are free: a translation may use other words for them.
func words(s, lang string) []fact {
	var out []fact
	role := func(at []int, n int, r role) {
		out = append(out, fact{text: s[at[0]:at[1]], from: at[0], to: at[1], small: n, roles: r, free: true})
	}
	switch lang {
	case "":
		return nil
	case "en":
		for _, m := range englishDay.FindAllStringSubmatchIndex(s, -1) {
			role(m, strings.Index("sunmontuewedthufrisat", strings.ToLower(s[m[2]:m[2]+3]))/3+1, weekday)
		}
		for _, m := range freeMonth.FindAllStringSubmatchIndex(s, -1) {
			role(m, monthOf(s[m[2]:m[3]]), month)
		}
		for _, m := range fixedTime.FindAllStringIndex(s, -1) {
			role(m, 12, hour)
		}
	case "vi":
		s = strings.NewReplacer("phần trăm", "%", "Phần trăm", "%").Replace(s)
		for _, m := range vietDay.FindAllStringSubmatchIndex(s, -1) {
			days := []string{"chủ nhật", "thứ hai", "thứ ba", "thứ tư", "thứ năm", "thứ sáu", "thứ bảy"}
			for i, d := range days {
				if strings.EqualFold(d, s[m[2]:m[3]]) {
					role(m, i+1, weekday)
				}
			}
		}
		for _, m := range vietMonth.FindAllStringSubmatchIndex(s, -1) {
			role(m, vietMonths[strings.ToLower(s[m[2]:m[3]])], month)
		}
	default:
		for _, m := range asianDay.FindAllStringSubmatchIndex(s, -1) {
			for i, days := range []string{"日一二三四五六", "日月火水木金土", "일월화수목금토"} {
				if g := 2 * (i + 1); m[g] >= 0 {
					day := strings.Replace(s[m[g]:m[g+1]], "天", "日", 1)
					role(m, strings.Index(days, day)/3+1, weekday)
				}
			}
		}
	}
	for _, m := range roman.FindAllStringSubmatchIndex(s, -1) {
		if m[2] < 0 {
			m[2], m[3] = m[4], m[5]
		}
		out = append(out, spelled(s[m[2]:m[3]], int64(romanValue(s[m[2]:m[3]]))))
	}
	for range vaguePart.FindAllStringIndex(s, -1) {
		out = append(out, fact{free: true, any: true})
	}
	return append(out, phrases(strings.ToLower(s), numerals[lang], lang)...)
}

func spelled(text string, n int64) fact {
	return fact{text: text, value: new(big.Rat).SetInt64(n), free: true}
}

func romanValue(s string) int {
	n, last := 0, 0
	for i := len(s) - 1; i >= 0; i-- {
		v := map[byte]int{'I': 1, 'V': 5, 'X': 10}[s[i]]
		if v < last {
			n -= v
		} else {
			n, last = n+v, v
		}
	}
	return n
}

// phrases reads numerals that follow each other as one number: "một tỷ hai trăm năm mươi triệu".
func phrases(s string, list map[string]numeral, lang string) []fact {
	var out []fact
	var total, group int64
	start, end := -1, 0
	flush := func() {
		if start >= 0 && total+group > 0 {
			out = append(out, spelled(s[start:end], total+group))
		}
		total, group, start = 0, 0, -1
	}
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		if !unicode.IsLetter(r) {
			if start >= 0 && !(r == ' ' || r == '-') {
				flush()
			}
			i += size
			continue
		}
		to := i + size
		if lang != "zh" && lang != "ja" { // those have no spaces, so each sign is looked at alone
			for to < len(s) {
				r, n := utf8.DecodeRuneInString(s[to:])
				if !unicode.IsLetter(r) {
					break
				}
				to += n
			}
		}
		w := s[i:to]
		n, ok := list[w]
		if lang == "vi" {
			switch w {
			case "năm":
				ok = fiveAfter.MatchString(s[to:]) || fiveBefore.MatchString(s[:i])
			case "tư", "nhất", "nhì", "giêng", "chạp":
				ok = needsOrder.MatchString(s[:i])
			case "linh", "lẻ":
				if start >= 0 {
					i = to
					continue
				}
			}
		}
		if lang == "en" && w == "and" && start >= 0 && (group >= 100 || total > 0) {
			i = to
			continue
		}
		if !ok || total+group > 1e15 { // more than any amount that is written out
			flush()
			i = to
			continue
		}
		if start < 0 {
			start = i
		}
		end = to
		switch {
		case n.add > 0:
			if group%10 != 0 || group%100 != 0 && n.add >= 10 { // "hai ba ngày": two numbers beside each other
				flush()
				start, end = i, to
			}
			group += n.add
		case n.times > 0:
			unit := max(group%n.times, 1)
			group = group - group%n.times + unit*n.times
		default:
			total += max(group, 1) * n.group
			group = 0
		}
		i = to
	}
	flush()
	return out
}
