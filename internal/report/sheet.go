package report

import (
	"cmp"
	"maps"
	"slices"
	"strings"
	"time"

	"localai/internal/lang"
)

// Table is rows under named columns, as the app reads them from a spreadsheet: a cell is a text, a number, a bool or nil, and a day is "2026-12-31".
type Table struct {
	Columns []string `json:"columns"`
	Rows    [][]any  `json:"rows"`
}

// Source is a table with the meaning of its columns: role to column name, as TableSpec.Assign gives it. A role without a column switches off what needs it.
type Source struct {
	Table
	Roles   map[string]string
	Notices []Notice // what was not certain when the roles were given
}

// sheet is a table under its roles. Every cell was read once, by prepare: a number is a float64, a day a time.Time, what is empty nil,
// and what could not be read is still its text. Everything on the page is computed from these cells, so a correction made there holds everywhere.
type sheet struct {
	id    string
	cols  map[string]int
	names map[string]string // role to the name of its column
	kinds map[string]string
	from  map[string][]string // of a role that was worked out: the roles it comes from
	rows  [][]any
	all   [][]any // also the rows outside the period
	today time.Time
	money string          // the currency when it is not the đồng
	skip  map[string]bool // roles that must not be taken away once more
	lines *sheet          // the same rows with the amount of each line, when the amount is the total of an order that stands on every line

	within span      // the period, when the rows were cut to one
	latest time.Time // the last day among the rows
	days   float64   // how many days the rows are about
	peers  map[string]*sheet

	*memory
}

// memory is what a sheet and its variant by lines remember together.
type memory struct {
	unread  map[gap]int // by what is wrong, the most rows any one pass could not read
	notices []Notice    // waiting for the first block that uses what they are about
	used    map[string]bool
	checked map[string]bool // checks that ran, and whether they hide the metric
	states  map[string]string
}

// gap is a column with cells that could not be read, and what they were needed for.
type gap struct{ column, need string }

const (
	needNumber = "number"
	needStock  = "stock" // the day of a stock
	needTime   = "time"  // a day of a chart over time
)

func newMemory(waiting []Notice) *memory {
	return &memory{unread: map[gap]int{}, notices: waiting, used: map[string]bool{}, checked: map[string]bool{}, states: map[string]string{}}
}

// unknown is what the extraction node writes for a text it did not find, in either language.
func unknown(s string) bool {
	low := strings.ToLower(s)
	return low == "chưa rõ" || low == "not stated"
}

// vacant says whether a cell holds nothing.
func vacant(v any) bool {
	s, isText := v.(string)
	if isText {
		s = strings.TrimSpace(s)
	}
	return v == nil || isText && (s == "" || unknown(s))
}

func (s *sheet) has(roles ...string) bool {
	for _, r := range roles {
		if _, ok := s.cols[r]; !ok {
			return false
		}
	}
	return true
}

// first returns the first role of a list that has a column.
func (s *sheet) first(of List) (string, bool) {
	for _, r := range of {
		if s.has(r) {
			return r, true
		}
	}
	return "", false
}

func (s *sheet) cell(row []any, role string) any {
	if i, ok := s.cols[role]; ok {
		return row[i]
	}
	return nil
}

func (s *sheet) text(row []any, role string) string { return textOf(s.cell(row, role)) }

func textOf(cell any) string {
	switch x := cell.(type) {
	case string:
		return x
	case float64:
		return Plain(x, 2)
	case time.Time:
		return lang.Day(x)
	case bool:
		if x {
			return lang.As("cell", "Có")
		}
		return lang.As("cell", "Không")
	}
	return ""
}

func (s *sheet) day(row []any, role string) (time.Time, bool) {
	t, ok := s.cell(row, role).(time.Time)
	return t, ok
}

// term splits "-paid?" into its role, its sign and whether the role may be missing.
func term(t string) (role string, sign float64, optional bool) {
	role, optional = strings.CutSuffix(t, "?")
	if rest, minus := strings.CutPrefix(role, "-"); minus {
		return rest, -1, optional
	}
	return role, 1, optional
}

func (s *sheet) usable(terms []string) bool {
	for _, t := range terms {
		if role, _, optional := term(t); !optional && !s.has(role) {
			return false
		}
	}
	return len(terms) > 0
}

// unreadable stands in a cell that was to be worked out from one that is no number.
type unreadable struct{ column string }

// measure adds up the terms of one row. An empty cell is nothing; a cell that is no number makes the row unreadable, and it is counted in miss.
func (s *sheet) measure(row []any, terms []string, miss map[string]int) (v float64, ok bool) {
	for _, t := range terms {
		role, sign, _ := term(t)
		if sign < 0 && s.skip[role] {
			continue
		}
		switch c := s.cell(row, role).(type) {
		case nil:
		case float64:
			v, ok = v+sign*c, true
		case unreadable:
			if miss != nil {
				miss[c.column]++
			}
			return 0, false
		default:
			if miss != nil {
				miss[s.names[role]]++
			}
			return 0, false
		}
	}
	return v, ok
}

// use marks roles as read, so that what is known about their columns is told under the block.
func (s *sheet) use(roles ...string) {
	for _, r := range roles {
		if !s.used[r] {
			s.used[r] = true
			s.use(s.from[r]...)
		}
	}
}

// missed remembers rows that could not be read. Several blocks read the same rows, so the largest count stands.
func (s *sheet) missed(what gap, rows int) {
	if rows > 0 {
		s.unread[what] = max(s.unread[what], rows)
	}
}

// tell keeps a notice for the next block.
func (s *sheet) tell(n Notice) {
	if n.Text != "" {
		s.notices = append(s.notices, n)
	}
}

// said is the sentence about rows that could not be read. Before says that they are rows of the period before.
func (g gap) said(rows int, before bool) string {
	switch {
	case before && g.need == needTime:
		return lang.T("%d dòng của kỳ trước có ô «%s» không đọc được ngày nên không có trong biểu đồ theo thời gian.", rows, g.column)
	case g.need == needTime:
		return lang.T("%d dòng có ô «%s» không đọc được ngày nên không có trong biểu đồ theo thời gian.", rows, g.column)
	case before && g.need == needStock:
		return lang.T("%d dòng của kỳ trước có ô «%s» trống hoặc không đọc được ngày nên chưa được tính vào tồn kho.", rows, g.column)
	case before:
		return lang.T("%d dòng của kỳ trước có ô «%s» không phải là số nên chưa được tính.", rows, g.column)
	case g.need == needStock:
		return lang.T("%d dòng có ô «%s» trống hoặc không đọc được ngày nên chưa được tính vào tồn kho.", rows, g.column)
	}
	return lang.T("%d dòng có ô «%s» không phải là số nên chưa được tính.", rows, g.column)
}

// told gives out what has to be said by now: rows that could not be read, and the notices about what was used.
func (s *sheet) told(before bool) (out []Notice) {
	gaps := slices.SortedFunc(maps.Keys(s.unread), func(a, b gap) int { return cmp.Compare(a.said(0, false), b.said(0, false)) })
	for _, g := range gaps {
		out = append(out, Notice{Check: "unreadable_cells", Outcome: Say, Table: s.id, Text: g.said(s.unread[g], before)})
	}
	clear(s.unread)
	var waiting []Notice
	for _, n := range s.notices {
		if n.Table = s.id; n.Role != "" && !s.used[n.Role] {
			waiting = append(waiting, n)
			continue
		}
		out = append(out, n)
	}
	s.notices = waiting
	return out
}

// by returns the sheet for groups or conditions that read a role. A line of an order has a product of its own, so its groups need the amounts of the lines.
func (s *sheet) by(role string) *sheet {
	if s.lines == nil || role != "product" && role != "sku" && role != "category" {
		return s
	}
	s.use("line_amount")
	if !s.checked["line_amounts"] {
		s.checked["line_amounts"] = true
		s.tell(Notice{Check: "line_amounts", Outcome: Say, Text: lang.T("Phần chia theo «%s» cộng tiền của từng dòng hàng, nên có thể khác tổng tiền của các đơn.", s.names[role])})
	}
	return s.lines
}
