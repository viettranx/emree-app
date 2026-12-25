package report

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"localai/internal/lang"
	"localai/internal/parsers"
)

var (
	dollars = regexp.MustCompile(`(?i)\$|\busd\b|\bdollar`)
	euros   = regexp.MustCompile(`(?i)€|\beur\b|\beuro\b`)
	dongs   = regexp.MustCompile(`(?i)₫|vnd|vnđ|đồng|\bđ\b|^đ$|\dđ`)
	foreign = regexp.MustCompile(`(?i)[$€]|usd|eur|us`)
)

const dong = "VND"

func currencyOf(text string) string {
	switch {
	case dollars.MatchString(text):
		return "USD"
	case euros.MatchString(text):
		return "EUR"
	case dongs.MatchString(text):
		return dong
	}
	return ""
}

// foreignMoney reads "$1,200.50", where the comma is no decimal sign.
func foreignMoney(cell any) (float64, bool) {
	t, ok := cell.(string)
	if !ok {
		return 0, false
	}
	return parsers.Number(strings.TrimSpace(foreign.ReplaceAllString(t, "")), parsers.DotIsDot)
}

// oneCurrency keeps the rows of one currency, the đồng when there is one, because amounts in several cannot be added up.
func (s *sheet) oneCurrency(rows [][]any, cols []origin, headers []string) [][]any {
	at := -1
	var money []int
	usual := ""
	for _, c := range cols {
		if c.role == "currency" {
			at = c.at
		} else if c.kind == isMoney {
			money = append(money, c.at)
			if x := currencyOf(headers[c.at]); x != "" && x != dong {
				usual = x
			}
		}
	}
	codes, seen := make([]string, len(rows)), map[string]int{}
	for i, r := range rows {
		if at >= 0 && at < len(r) {
			if t, ok := r[at].(string); ok && !vacant(t) {
				if codes[i] = currencyOf(t); codes[i] == "" {
					codes[i] = line(strings.ToUpper(t), 10)
				}
			}
		}
		for _, m := range money {
			if codes[i] != "" || m >= len(r) {
				break
			}
			if t, ok := r[m].(string); ok {
				codes[i] = currencyOf(t)
			}
		}
		seen[codes[i]]++
	}
	if blank := seen[""]; blank > 0 { // a cell that does not say it is in the usual currency of the table
		if usual == "" && at < 0 {
			usual = dong
		} else if usual == "" {
			usual = most(seen)
		}
		delete(seen, "")
		seen[usual] += blank
	}
	if len(seen) == 0 {
		return rows
	}
	main := dong
	if seen[dong] == 0 {
		main = most(seen)
	}
	if main != dong {
		s.money = main
		s.tell(Notice{Check: "foreign_currency", Outcome: Say, Text: lang.T("Số tiền trong bảng là %s nên được giữ nguyên %[1]s, không đổi ra đồng.", main)})
	}
	if len(seen) < 2 {
		return rows
	}
	in := func(code string) string { // "12 dòng USD"
		return fmt.Sprintf(lang.As("currency", "%s %s"), countOf(seen[code], "dòng"), code)
	}
	names, others := []string{main}, []string{}
	for _, c := range byCount(seen) {
		if c != main {
			names, others = append(names, c), append(others, in(c))
		}
	}
	s.tell(Notice{Check: "mixed_currency", Outcome: Hide, Text: lang.T("Bảng có %s: số liệu chỉ tính %s, chưa tính %s.", joined(names), in(main), joined(others))})
	out := make([][]any, 0, seen[main])
	for i, r := range rows {
		if codes[i] == main || codes[i] == "" && main == usual {
			out = append(out, r)
		}
	}
	return out
}

func byCount(seen map[string]int) []string {
	var list []string
	for c := range seen {
		if c != "" {
			list = append(list, c)
		}
	}
	slices.SortFunc(list, func(a, b string) int {
		if seen[a] != seen[b] {
			return seen[b] - seen[a]
		}
		return strings.Compare(a, b)
	})
	return list
}

func most(seen map[string]int) string {
	if list := byCount(seen); len(list) > 0 {
		return list[0]
	}
	return dong
}
