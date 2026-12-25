package report

import "localai/internal/lang"

// checkDiscount: when quantity times price less the discount is the amount, the discount is already taken off and must not be taken away again.
func (s *sheet) checkDiscount() {
	if !s.has("quantity", "price", "discount", "amount") || len(s.from["amount"]) > 0 {
		return
	}
	rows, off := 0, 0
	for _, r := range s.rows {
		q, okQ := s.cell(r, "quantity").(float64)
		p, okP := s.cell(r, "price").(float64)
		d, okD := s.cell(r, "discount").(float64)
		a, okA := s.cell(r, "amount").(float64)
		if okQ && okP && okD && okA && d != 0 {
			if rows++; near(q*p-d, a) {
				off++
			}
		}
	}
	if off > 0 && off*10 >= rows*9 {
		s.skip["discount"] = true
		s.tell(Notice{Check: "discount_taken", Outcome: Say, Role: "discount", Text: lang.T("Cột «%s» đã trừ giảm giá nên không trừ thêm lần nữa.", s.names["amount"])})
	}
}

// perOrder are the amounts an export may repeat on every line of an order.
var perOrder = []string{"amount", "discount", "tax", "shipping", "fee", "paid", "returned", "remaining"}

// checkOrderTotals finds the total of an order repeated on each of its lines, and counts it once.
func (s *sheet) checkOrderTotals() {
	if !s.has("order", "amount") || len(s.from["amount"]) > 0 {
		return
	}
	line := func([]any) (float64, bool) { return 0, false }
	switch {
	case s.has("line_amount"):
		line = func(r []any) (float64, bool) { v, ok := s.cell(r, "line_amount").(float64); return v, ok }
	case s.has("quantity", "price"):
		line = func(r []any) (float64, bool) {
			q, okQ := s.cell(r, "quantity").(float64)
			p, okP := s.cell(r, "price").(float64)
			return q * p, okQ && okP
		}
	}
	first, size := map[string][]any{}, map[string]int{}
	same := map[string]bool{}
	for _, r := range perOrder {
		same[r] = s.has(r) && len(s.from[r]) == 0
	}
	for _, r := range s.rows {
		o := s.text(r, "order")
		if o == "" {
			continue
		}
		f, seen := first[o]
		if size[o]++; !seen {
			first[o] = r
			continue
		}
		for role, still := range same {
			if still && s.cell(f, role) != s.cell(r, role) {
				same[role] = false
			}
		}
	}
	if !same["amount"] {
		return
	}
	repeated, amounts, differs, known := 0, map[any]bool{}, 0, 0
	for _, r := range s.rows {
		if o := s.text(r, "order"); size[o] > 1 {
			if &first[o][0] == &r[0] {
				repeated++
				amounts[s.cell(r, "amount")] = true
			}
			if v, ok := line(r); ok {
				known++
				if a, _ := s.cell(r, "amount").(float64); !near(v, a) {
					differs++
				}
			}
		}
	}
	if repeated == 0 {
		return
	}
	if known == 0 { // nothing to compare it with: it is said, not decided
		if repeated >= 3 && len(amounts) >= 2 {
			s.tell(Notice{Check: "order_total_unsure", Outcome: Say, Role: "amount", Text: lang.T("Các dòng cùng một đơn đều ghi cùng một số tiền, và đang được cộng hết. Nếu đó là tổng của cả đơn thì doanh thu bị tính nhiều lần.")})
		}
		return
	}
	if differs*2 < known {
		return
	}
	s.keepLines()
	for _, r := range s.rows {
		if f := first[s.text(r, "order")]; f != nil && &f[0] != &r[0] {
			for role, constant := range same {
				if constant {
					r[s.cols[role]] = nil
				}
			}
		}
	}
	s.tell(Notice{Check: "order_total", Outcome: Say, Role: "amount", Text: lang.T("Tổng tiền của mỗi đơn lặp lại trên từng dòng hàng nên chỉ tính một lần cho mỗi đơn.")})
}

// keepLines makes the variant of the sheet that reads the amount of each line. The last cell of the rows is free for it: the amount was not worked out.
func (s *sheet) keepLines() {
	at, ok := s.cols["line_amount"]
	name := s.names["line_amount"]
	if !ok {
		at, name = len(s.rows[0])-1, s.names["quantity"]+" × "+s.names["price"]
		for _, r := range s.rows {
			r[at] = s.work("times", r, "quantity", "price")
		}
	}
	lines := *s
	lines.cols, lines.names = cloned(s.cols), cloned(s.names)
	lines.cols["amount"], lines.names["amount"] = at, name
	s.lines = &lines
}

func cloned[V any](m map[string]V) map[string]V {
	out := make(map[string]V, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}
