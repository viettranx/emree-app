package report

import (
	"math"
	"regexp"
	"slices"
	"strings"

	"golang.org/x/text/unicode/norm"

	"localai/internal/lang"
)

// The checks of a whole table. They run while it is read, because they change the cells every number is computed from.

var (
	totalNames    = []string{"tong cong", "tong", "tong so", "tong tien", "tong doanh thu", "total", "totals", "grand total", "subtotal", "sub total", "net total", "overall total"}
	totalPrefixes = regexp.MustCompile(`^(tong|cong) (nhom|theo|phat sinh|thang|ngay|trang|quy|nam|don|cong)\b|^(sub ?)?total (for|of|by)\b`)
)

// isTotal says whether the first text of a row is the name of a total. "Công ty Minh" and "Tổng công ty" are none: only the accents tell them apart.
func isTotal(text string) bool {
	plain := plainName(text)
	if low := strings.ToLower(strings.TrimSpace(text)); strings.HasPrefix(plain, "cong") && !plainLetters(low) && !strings.HasPrefix(norm.NFC.String(low), "cộng") {
		return false
	}
	return plain == "cong" || slices.Contains(totalNames, plain) || totalPrefixes.MatchString(plain) && !strings.HasPrefix(plain, "tong cong ty")
}

// dropTotals leaves out rows an export adds to its data: totals by their name or because they repeat the sum of the rows above, and the headings of groups.
func (s *sheet) dropTotals(rows [][]any, cols []origin, headings bool) [][]any {
	var money, words []int
	for _, c := range cols {
		if c.kind == isMoney {
			money = append(money, c.at)
		} else if !numeric(c.kind) {
			words = append(words, c.at)
		}
	}
	all, part := make([]float64, len(money)), make([]float64, len(money)) // since the start, and since the last total
	above, abovePart := 0, 0
	totals, heads := 0, 0
	out := make([][]any, 0, len(rows))
	for _, r := range rows {
		filled, first := 0, -1
		for i, c := range r {
			if !vacant(c) {
				if filled++; first < 0 {
					first = i
				}
			}
		}
		if filled == 0 {
			continue
		}
		name, named := r[first].(string)
		switch {
		case named && isTotal(name), s.repeatsSum(r, money, words, all, above), s.repeatsSum(r, money, words, part, abovePart):
			totals++
			clear(part)
			abovePart = 0
			continue
		case headings && filled == 1 && named && !slices.ContainsFunc(cols, func(c origin) bool { return c.at == first && numeric(c.kind) }):
			if _, isNumber := number(name); !isNumber {
				heads++
				clear(part)
				abovePart = 0
				continue
			}
		}
		for i, at := range money {
			if at < len(r) {
				v, _ := number(r[at])
				all[i], part[i] = all[i]+v, part[i]+v
			}
		}
		above, abovePart = above+1, abovePart+1
		out = append(out, r)
	}
	var what []string
	if totals > 0 {
		what = append(what, countOf(totals, "dòng tổng"))
	}
	if heads > 0 {
		what = append(what, countOf(heads, "dòng tên nhóm"))
	}
	if len(what) > 0 {
		s.tell(Notice{Check: "total_rows", Outcome: Say, Text: lang.T("Đã bỏ %s trong bảng.", joined(what))})
	}
	return out
}

// repeatsSum says whether a row without any words has in every amount the sum of the rows above it.
func (s *sheet) repeatsSum(row []any, money, words []int, sums []float64, above int) bool {
	if above < 2 || len(words) == 0 || slices.ContainsFunc(words, func(at int) bool { return at < len(row) && !vacant(row[at]) }) {
		return false
	}
	some := false
	for i, at := range money {
		if at >= len(row) || vacant(row[at]) {
			continue
		}
		v, ok := number(row[at])
		if !ok || v == 0 || !near(v, sums[i]) {
			return false
		}
		some = true
	}
	return some
}

var twoNumbers = regexp.MustCompile(`^\s*(\d{1,2})[-/.](\d{1,2})[-/.]\d{2,4}`)

// checkDayOrder looks for days that may have been read the wrong way round. In a real column a day after the 12th soon turns up.
func (s *sheet) checkDayOrder(rows [][]any, cols []origin) {
	for _, c := range cols {
		if c.kind != isDate {
			continue
		}
		written, late, days, months := false, false, map[int]bool{}, map[int]bool{}
		for _, r := range rows {
			if c.at >= len(r) {
				continue
			}
			t, _ := r[c.at].(string)
			d, ok := dayOf(r[c.at])
			if !ok {
				continue
			}
			if m := twoNumbers.FindStringSubmatch(t); m != nil {
				written = true
			}
			if late = d.Day() > 12; late {
				break
			}
			days[d.Day()], months[int(d.Month())] = true, true
		}
		if late || len(days) < 2 || len(months) < 2 {
			continue
		}
		text := lang.T("Cột «%s» chỉ có ngày từ 12 trở xuống, đang đọc theo kiểu ngày trước, tháng sau (03/04 là ngày 3 tháng 4).", s.names[c.role])
		if !written { // the file was read before, and what stood in it can no longer be seen; only many such days are odd
			if len(days) < 6 || len(months) < 3 {
				continue
			}
			text = lang.T("Cột «%s» chỉ có ngày từ 12 trở xuống. Nếu tệp ghi tháng trước ngày sau thì ngày và tháng đã bị đổi chỗ.", s.names[c.role])
		}
		s.tell(Notice{Check: "day_order", Outcome: Say, Role: c.role, Text: text})
	}
}

// checkFractions turns 0,12 into 12%, when no value of the column is above one.
func (s *sheet) checkFractions(rows [][]any, cols []origin) {
	for i, c := range cols {
		if c.kind != isPercent {
			continue
		}
		most, sign := 0.0, false
		for n, r := range s.rows {
			if v, ok := r[i].(float64); ok {
				most = max(most, math.Abs(v))
			}
			if t, ok := rows[n][min(c.at, len(rows[n])-1)].(string); ok {
				sign = sign || strings.Contains(t, "%")
			}
		}
		if sign || most == 0 || most > 1 {
			continue
		}
		for _, r := range s.rows {
			if v, ok := r[i].(float64); ok {
				r[i] = v * 100
			}
		}
		s.tell(Notice{Check: "percent_fraction", Outcome: Say, Role: c.role, Text: lang.T("Cột «%s» ghi 1 cho 100%%, đã đổi ra phần trăm.", s.names[c.role])})
	}
}

// checkCostPerLine: a column "Giá vốn" holds the cost of one piece in one export and of the whole line in another. It is the second
// when the first would make the goods cost more than they were sold for.
func (s *sheet) checkCostPerLine() {
	if !s.has("quantity", "unit_cost", "amount") || s.has("cost") {
		return
	}
	each, whole, sold := 0.0, 0.0, 0.0
	for _, r := range s.rows {
		q, okQ := s.cell(r, "quantity").(float64)
		c, okC := s.cell(r, "unit_cost").(float64)
		a, okA := s.cell(r, "amount").(float64)
		if okQ && okC && okA {
			each, whole, sold = each+q*c, whole+c, sold+a
		}
	}
	if each <= sold || whole > sold {
		return
	}
	s.cols["cost"], s.names["cost"], s.kinds["cost"] = s.cols["unit_cost"], s.names["unit_cost"], isMoney
	delete(s.cols, "unit_cost")
	s.tell(Notice{Check: "cost_per_line", Outcome: Say, Role: "cost", Text: lang.T("Cột «%s» được hiểu là giá vốn của cả dòng, không phải của một sản phẩm.", s.names["cost"])})
}
