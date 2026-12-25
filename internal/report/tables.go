package report

import (
	"cmp"
	"slices"
	"strings"
	"time"

	"localai/internal/lang"
)

var columnKinds = map[string]string{isMoney: ColMoney, isNumber: ColNumber, isPercent: ColPercent, isDate: ColDay, isStatus: ColStatus}

func (b *builder) groupTable(s *sheet, step Step, by string, rows [][]any) (Block, bool) {
	var cols []formula
	for _, m := range step.Columns {
		if f := metrics().formula(m); s.ready(f) && !f.two() {
			cols = append(cols, f)
		}
	}
	if len(cols) == 0 {
		return Block{}, false
	}
	b.shown = append(b.shown, cols...)
	groups := s.byText(rows, by)
	var classes map[string]class
	if step.Classes && cols[0].adds() {
		classes = s.classes(groups, cols[0])
	}
	groups = s.ranked(groups, cols[0], step.Top)
	out := Block{Columns: []Column{{Title: s.names[by]}}, Count: len(groups), Role: by}
	for _, f := range cols {
		out.Columns = append(out.Columns, s.column(f.Label, f.column()))
	}
	whole, _ := s.value(rows, cols[0])
	share := step.Share && whole > 0 && cols[0].adds()
	if share {
		out.Columns = append(out.Columns, Column{Title: lang.T("Tỷ trọng"), Kind: ColPercent})
	}
	if classes != nil {
		out.Columns = append(out.Columns, Column{Title: lang.T("Cộng dồn"), Kind: ColPercent}, Column{Title: lang.As("class", "Nhóm"), Kind: ColClass})
		out.Note = lang.T("Nhóm A là những mục làm ra 80%% %s, nhóm B thêm 15%%, nhóm C là phần còn lại.", small(cols[0].Label))
	}
	line := func(label string, rows [][]any) []any {
		cells := []any{label}
		for _, f := range cols {
			if f.Op == "latest_day" {
				cells = append(cells, s.latestDay(rows, f))
			} else if v, ok := s.value(rows, f); ok {
				cells = append(cells, v)
			} else {
				cells = append(cells, nil)
			}
		}
		if share {
			v, _ := cells[1].(float64)
			cells = append(cells, v/whole*100)
		}
		if classes != nil {
			if c, ok := classes[label]; ok {
				cells = append(cells, c.sofar, c.name)
			} else {
				cells = append(cells, nil, nil)
			}
		}
		return cells
	}
	for _, g := range groups {
		out.Rows = append(out.Rows, line(g.label, g.rows))
	}
	out.Totals = line(own("Tổng cộng"), rows)
	if step.Trend {
		s.rowTrends(&out, by, cols[0])
	}
	return out, true
}

func (b *builder) rowTable(s *sheet, step Step, rows [][]any) (Block, bool) {
	var cols []formula
	for _, m := range step.Columns {
		f := metrics().formula(m)
		if m.Calc != "" && s.has("due") || m.Role != "" && s.has(m.Role) || (f.id != "" || len(m.Of) > 0) && s.ready(f) && !f.two() {
			cols = append(cols, f)
		}
	}
	if len(cols) < 2 {
		return Block{}, false
	}
	if role, desc := strings.CutPrefix(step.Sort, "-"); s.has(role) {
		rows = slices.Clone(rows)
		slices.SortStableFunc(rows, func(x, y []any) int {
			a, b := s.cell(x, role), s.cell(y, role)
			if a == nil || b == nil { // rows without a value come last either way
				return cmp.Compare(btoi(a == nil), btoi(b == nil))
			}
			c := 0
			switch v := a.(type) {
			case float64:
				n, _ := b.(float64)
				c = cmp.Compare(v, n)
			case time.Time:
				d, isDay := b.(time.Time)
				if !isDay { // words come behind the days
					d = v.AddDate(1000, 0, 0)
				}
				c = v.Compare(d)
			default:
				if _, isDay := b.(time.Time); isDay {
					c = 1
				} else {
					c = cmp.Compare(s.text(x, role), s.text(y, role))
				}
			}
			if desc {
				c = -c
			}
			return c
		})
	}
	out := Block{Count: len(rows), Key: s.standouts(step.Where, rows)}
	sums := make([]float64, len(cols))
	for i, m := range cols {
		s.use(m.Role)
		kind := cmp.Or(m.Kind, columnKinds[s.kinds[m.Role]])
		switch {
		case m.Calc != "":
			kind = ColStatus
		case m.Role == "":
			kind = m.column()
		}
		out.Columns = append(out.Columns, s.column(cmp.Or(m.Label, s.names[m.Role]), kind))
		if m.Sum && s.kinds[m.Role] != isPercent {
			sum := m
			if m.Role != "" {
				sum = formula{Measure: Measure{Of: []string{m.Role}}}
			}
			sums[i], _ = s.value(rows, sum)
		}
	}
	shown, _ := cut(rows, cmp.Or(step.Limit, b.in.Rows))
	for _, r := range shown {
		cells := make([]any, len(cols))
		for i, m := range cols {
			switch {
			case m.Calc == "due_state":
				cells[i] = s.dueState(r)
			case m.Calc == "task_state":
				cells[i] = s.taskState(r)
			case m.Role != "":
				cells[i] = s.shown(r, m.Role)
			case m.Op == "" || m.Op == "sum":
				if v, ok := s.measure(r, m.Of, nil); ok {
					cells[i] = v
				}
			default:
				if v, ok := s.value([][]any{r}, m); ok {
					cells[i] = v
				}
			}
		}
		out.Rows = append(out.Rows, cells)
	}
	if len(rows) > 0 {
		for i, m := range cols {
			if m.Sum {
				if out.Totals == nil {
					out.Totals = make([]any, len(cols))
				}
				out.Totals[i] = sums[i]
			}
		}
	}
	sorted := strings.TrimPrefix(step.Sort, "-")
	return out.alike(func(i int) bool { return cols[i].Calc != "" || cols[i].Role != "" && cols[i].Role == sorted }), true
}

// alike leaves out the columns that say the same in every row, or nothing at all. Amounts stay, and so do the first column and the one the rows are in order by.
func (b Block) alike(keep func(i int) bool) Block {
	if len(b.Rows) < 3 {
		return b
	}
	var stay []int
	for i := range b.Columns {
		same := !slices.ContainsFunc(b.Rows, func(r []any) bool { return r[i] != b.Rows[0][i] })
		if i == 0 || !same || keep(i) || b.Columns[i].Kind == ColMoney && b.Rows[0][i] != nil || b.Totals != nil && b.Totals[i] != nil {
			stay = append(stay, i)
		}
	}
	if len(stay) < 2 {
		return b
	}
	pick := func(r []any) []any {
		out := make([]any, len(stay))
		for n, i := range stay {
			out[n] = r[i]
		}
		return out
	}
	out := b
	out.Columns, out.Rows = nil, nil
	for _, i := range stay {
		out.Columns = append(out.Columns, b.Columns[i])
	}
	for _, r := range b.Rows {
		out.Rows = append(out.Rows, pick(r))
	}
	if b.Totals != nil {
		out.Totals = pick(b.Totals)
	}
	return out
}

func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}

// shown returns a cell in the form its column is drawn from. What could not be read stays as it was written.
func (s *sheet) shown(row []any, role string) any {
	switch c := s.cell(row, role).(type) {
	case nil, float64:
		return c
	case time.Time:
		return c.Format(time.DateOnly)
	}
	return s.text(row, role)
}

func (s *sheet) dueState(row []any) string {
	days, ok := s.overdue(row)
	switch {
	case !ok:
		return lang.T("Không rõ hạn")
	case days > 0:
		return lang.T("Quá hạn %d %s", days, lang.Count(days, "ngày"))
	case days == 0:
		return lang.T("Đến hạn hôm nay")
	}
	return lang.T("Còn %d %s", -days, lang.Count(-days, "ngày"))
}

func (s *sheet) taskState(row []any) string {
	if s.can("done") && s.done(row) {
		return lang.As("state", "Xong")
	}
	if days, ok := s.overdue(row); ok && days > 0 {
		return lang.T("Trễ %d %s", days, lang.Count(days, "ngày"))
	}
	return cmp.Or(s.text(row, "status"), lang.As("state", "Đang làm"))
}

const usualItems = 30

// items makes tasks or the points of a timeline from rows. The role in By holds the words.
func (b *builder) items(s *sheet, step Step, by string, rows [][]any) (Block, bool) {
	if by == "" {
		return Block{}, false
	}
	if step.Kind == KindTimeline {
		rows = slices.Clone(rows)
		slices.SortStableFunc(rows, func(x, y []any) int {
			a, _ := s.day(x, "day")
			b, _ := s.day(y, "day")
			return a.Compare(b)
		})
	}
	out := Block{Count: len(rows)}
	if step.Kind == KindTasks {
		out.Key = s.standouts(step.Where, rows)
	}
	shown, more := cut(rows, cmp.Or(step.Limit, usualItems))
	for _, r := range shown {
		i := Item{Text: s.text(r, by), Who: s.text(r, "staff"), Detail: s.text(r, "note")}
		if step.Kind == KindTimeline {
			i.When, _ = s.shown(r, "day").(string)
			i.Tone = toneOf(s.text(r, "status"), nil)
			i.Who = s.text(r, "status")
		} else {
			i.Due, _ = s.shown(r, "due").(string)
			i.Done = s.can("done") && s.done(r)
		}
		out.Items = append(out.Items, i)
	}
	if more > 0 {
		out.Note = left(more, "mục")
	}
	return out, true
}
