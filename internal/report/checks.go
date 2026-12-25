package report

import (
	"cmp"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"localai/internal/lang"
)

// The checks of a metric, by the names metrics.json uses. A check that says something runs when the metric is computed; one that hides decides
// before that. The checks of a whole table are in correct.go and always run.
var says = map[string]func(*sheet) string{
	"cancelled_orders":  cancelledOrders,
	"cost_missing":      costMissing,
	"walk_in_customers": walkInCustomers,
	"snapshot":          oneSnapshot,
	"negative_stock":    negativeStock,
}

var hides = map[string]func(*sheet) string{
	"target_repeated": targetRepeated,
	"short_history":   shortHistory,
}

// hidden runs the checks that leave a metric out. Each runs once for the rows of a sheet.
func (s *sheet) hidden(names []string) bool {
	out := false
	for _, c := range names {
		if hides[c] == nil {
			continue
		}
		hide, ran := s.checked[c]
		if !ran {
			text := hides[c](s)
			hide = text != ""
			s.checked[c] = hide
			s.tell(Notice{Check: c, Outcome: Hide, Text: text})
		}
		out = out || hide
	}
	return out
}

func (s *sheet) check(names []string) {
	for _, c := range names {
		if _, ran := s.checked[c]; says[c] != nil && !ran {
			s.checked[c] = true
			s.tell(Notice{Check: c, Outcome: Say, Text: says[c](s)})
		}
	}
}

func count(n int) string { return Plain(float64(n), 0) }

// countOf writes so many things: "12 dòng", "12 rows".
func countOf(n int, word string) string { return count(n) + " " + lang.Count(n, word) }

// cancelledOrders: orders that were cancelled or returned still stand in an export with their full amount.
func cancelledOrders(s *sheet) string {
	if !s.has("status") {
		return ""
	}
	orders := map[string]map[string]bool{"cancelled": {}, "returned": {}}
	rows := map[string]int{}
	left := 0.0
	for _, r := range s.rows {
		state := s.orderState(r)
		if state == "" {
			continue
		}
		if o := s.text(r, "order"); o != "" {
			orders[state][o] = true
		} else {
			rows[state]++
		}
		v, _ := s.measure(r, []string{"amount"}, nil)
		left += v
	}
	var parts []string
	for _, w := range [][2]string{{"cancelled", "đơn đã hủy"}, {"returned", "đơn trả hàng"}} {
		if n := len(orders[w[0]]) + rows[w[0]]; n > 0 {
			parts = append(parts, countOf(n, w[1]))
		}
	}
	if len(parts) == 0 {
		return ""
	}
	if left != 0 {
		return lang.T("Không tính %s (%s).", joined(parts), Full(left, cmp.Or(s.money, "đ")))
	}
	return lang.T("Không tính %s.", joined(parts))
}

func costMissing(s *sheet) string {
	n := 0
	for _, r := range s.filter(s.rows, "sold") {
		if s.cell(r, "cost") == nil && s.cell(r, "amount") != nil {
			n++
		}
	}
	if n == 0 {
		return ""
	}
	return lang.T("%s chưa có giá vốn nên đang tính giá vốn bằng 0, lãi gộp thật có thể thấp hơn.", countOf(n, "dòng"))
}

var walkIns = []string{"khach le", "khach vang lai", "walk in", "walkin", "guest customer", "retail customer"}

func walkInCustomers(s *sheet) string {
	for _, r := range s.rows {
		if name := plainName(s.text(r, "customer")); slices.ContainsFunc(walkIns, func(w string) bool { return strings.HasPrefix(name, w) }) {
			return lang.T("«%s» được tính là một khách, nên số khách thật có thể nhiều hơn.", s.text(r, "customer"))
		}
	}
	return ""
}

// oneSnapshot: a stock written down on several days is the same stock each time.
func oneSnapshot(s *sheet) string {
	first, last, ok := spanOf(s, s.rows, "day")
	if !ok || first.Equal(last) {
		return ""
	}
	return lang.T("Lấy số tồn của ngày %s.", lang.Day(last))
}

func negativeStock(s *sheet) string {
	n := 0
	for _, r := range s.ofLatest(s.rows) {
		if v, ok := s.cell(r, "on_hand").(float64); ok && v < 0 {
			n++
		}
	}
	if n == 0 {
		return ""
	}
	return lang.T("%s có số tồn âm, làm tổng tồn kho thấp hơn thật.", countOf(n, "mặt hàng"))
}

// targetRepeated: the plan of a person or a branch written on each of its rows would be added up as often as there are rows.
func targetRepeated(s *sheet) string {
	for _, role := range []string{"", "staff", "branch", "product", "channel"} {
		if role != "" && !s.has(role) {
			continue
		}
		plan, rows, same := map[string]float64{}, 0, true
		for _, r := range s.rows {
			v, ok := s.cell(r, "target").(float64)
			if !ok {
				continue
			}
			rows++
			who := s.text(r, role)
			if before, seen := plan[who]; seen && before != v {
				same = false
				break
			}
			plan[who] = v
		}
		if same && rows >= 3 && rows >= 2*len(plan) {
			return lang.T("Cột «%s» lặp lại cùng một số ở nhiều dòng nên không cộng được. Báo cáo bỏ qua phần so với kế hoạch.", s.names["target"])
		}
	}
	return ""
}

// shortHistory: a file that begins with the period makes every customer a new one. It has to reach back for as long as the period is.
func shortHistory(s *sheet) string {
	first, _, ok := spanOf(s, s.all, "day")
	from, until, some := spanOf(s, s.rows, "day")
	if !ok || !some {
		return ""
	}
	if s.within != (span{}) {
		from, until = s.within.from, s.within.to
	}
	if from.Sub(first) >= until.Sub(from) && from.After(first) {
		return ""
	}
	return lang.T("Dữ liệu chỉ bắt đầu từ ngày %s, chưa đủ để biết khách nào là khách mới.", lang.Day(first))
}

// ofLatest keeps the rows of the last day the sheet has. Rows without a day are left out and counted.
func (s *sheet) ofLatest(rows [][]any) [][]any {
	if s.latest.IsZero() {
		return rows
	}
	var out [][]any
	undated := 0
	for _, r := range rows {
		if d, ok := s.day(r, "day"); !ok {
			undated++
		} else if d.Equal(s.latest) {
			out = append(out, r)
		}
	}
	s.missed(gap{s.names["day"], needStock}, undated)
	return out
}

func near(a, b float64) bool { return math.Abs(a-b) <= max(0.5, math.Abs(b)*1e-9) }

func joined(list []string) string {
	if len(list) < 2 {
		return strings.Join(list, "")
	}
	return strings.Join(list[:len(list)-1], ", ") + lang.T(" và ") + list[len(list)-1]
}

// missingPeriods: a month without rows is not a month without sales.
func (s *sheet) missingPeriods(names []string) {
	if len(names) == 0 {
		return
	}
	shown := names
	if len(names) > 3 {
		shown = append(slices.Clone(names[:3]), lang.T("%d kỳ khác", len(names)-3))
	}
	text := lang.T("Không có dữ liệu %s.", joined(shown))
	if !s.checked[text] { // two charts over the same months say it once
		s.checked[text] = true
		s.tell(Notice{Check: "missing_periods", Outcome: Say, Text: text})
	}
}

func monthName(t time.Time) string {
	if lang.IsEnglish() {
		return lang.Month(t)
	}
	return "tháng " + strconv.Itoa(int(t.Month())) + "/" + strconv.Itoa(t.Year())
}
