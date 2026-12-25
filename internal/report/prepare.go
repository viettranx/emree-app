package report

import (
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"localai/internal/lang"
	"localai/internal/parsers"
)

// origin is where a role is read from.
type origin struct {
	role, kind string
	at         int // in the source
}

// prepare reads a source once and corrects what would make its numbers wrong. The source itself is not changed.
// Own are the columns the template reads by their own names.
func prepare(spec TableSpec, src Source, today time.Time, own []string) *sheet {
	s := &sheet{id: spec.ID, cols: map[string]int{}, names: map[string]string{}, kinds: map[string]string{}, from: map[string][]string{}, today: today,
		skip: map[string]bool{}, memory: newMemory(slices.Clone(src.Notices))}
	var cols []origin
	for _, r := range roles().Roles {
		if i := slices.Index(src.Columns, src.Roles[r.ID]); src.Roles[r.ID] != "" && i >= 0 {
			cols = append(cols, origin{r.ID, r.Kind, i})
		}
	}
	for _, c := range own {
		name := strings.TrimPrefix(c, "@")
		if i := slices.Index(src.Columns, name); i >= 0 && !s.has(c) {
			cols = append(cols, origin{c, look(src.Table, i).kind(), i})
		}
	}
	factor := map[int]float64{}
	for i, c := range cols {
		s.cols[c.role], s.names[c.role], s.kinds[c.role] = i, src.Columns[c.at], c.kind
		if c.kind == isMoney || strings.HasPrefix(c.role, "@") && c.kind == isNumber {
			if f, word, bare := headerUnit(src.Columns[c.at]); f != 1 {
				factor[i], s.names[c.role] = f, bare
				s.tell(Notice{Check: "header_unit", Outcome: Say, Role: c.role, Text: lang.T("Cột «%s» ghi theo %s, đã đổi ra đồng.", bare, lang.T(word))})
			}
		}
	}
	rows := s.dropTotals(src.Rows, cols, headed(spec, cols, len(src.Columns)))
	rows = s.oneCurrency(rows, cols, src.Columns)
	s.checkDayOrder(rows, cols)

	wide := len(cols) + len(derivedRoles())
	cells := make([]any, len(rows)*wide) // one piece of memory for all rows
	s.rows = make([][]any, len(rows))
	for n, r := range rows {
		row := cells[n*wide : (n+1)*wide : (n+1)*wide]
		for i, c := range cols {
			if c.at < len(r) {
				row[i] = read(r[c.at], c.kind, s.money != "")
			}
			if f, ok := factor[i]; ok {
				if v, isNumber := row[i].(float64); isNumber {
					row[i] = v * f
				}
			}
		}
		s.rows[n] = row
	}
	s.checkFractions(rows, cols)
	s.derive(len(cols), hoursOf(rows, cols))
	s.checkDiscount()
	s.checkOrderTotals()
	s.all = s.rows
	s.settle()
	return s
}

// kind is what a column without a role is read as.
func (l looks) kind() string {
	switch {
	case l.filled == 0:
		return isText
	case l.fits(isDate):
		return isDate
	case l.fits(isNumber):
		return isNumber
	}
	return isText
}

// headed says whether the table is about numbers. Only then a row with one text alone is the heading of a group and not a row of its own.
func headed(spec TableSpec, cols []origin, wide int) bool {
	if len(spec.Main) == 0 || wide < 3 {
		return false
	}
	return !slices.ContainsFunc(spec.Main, func(r string) bool { return !numeric(kindOf(r)) }) &&
		slices.ContainsFunc(cols, func(c origin) bool { return numeric(c.kind) })
}

// read brings a cell into the one form the sheet computes with.
func read(cell any, kind string, foreign bool) any {
	if vacant(cell) {
		return nil
	}
	if t, ok := cell.(string); ok {
		cell = strings.TrimSpace(t)
	}
	switch {
	case numeric(kind):
		if foreign && kind == isMoney {
			if v, ok := foreignMoney(cell); ok {
				return v
			}
		}
		if v, ok := number(cell); ok {
			return v
		}
		if _, broken := cell.(float64); broken { // not a number, or without end
			return nil
		}
	case kind == isDate:
		if t, ok := dayOf(cell); ok {
			return t
		}
	default:
		if v, ok := cell.(float64); ok { // an order number has no thousands
			return strconv.FormatFloat(v, 'f', -1, 64)
		}
	}
	return cell
}

// settle finds the last day and the length of the rows. It is done again for the rows of a period.
func (s *sheet) settle() {
	s.latest, s.days = time.Time{}, 0
	if first, last, ok := spanOf(s, s.rows, "day"); ok {
		s.latest, s.days = last, days(first, last)
	}
	if s.within != (span{}) {
		s.days = days(s.within.from, s.within.to)
	}
	if s.lines != nil {
		lines := *s
		lines.lines, lines.cols, lines.names = nil, s.lines.cols, s.lines.names
		s.lines = &lines
	}
}

func days(first, last time.Time) float64 { return math.Round(last.Sub(first).Hours()/24) + 1 }

// spanOf returns the first and the last day among rows.
func spanOf(s *sheet, rows [][]any, role string) (first, last time.Time, ok bool) {
	for _, r := range rows {
		d, dated := s.day(r, role)
		if !dated {
			continue
		}
		if !ok || d.Before(first) {
			first = d
		}
		if !ok || d.After(last) {
			last = d
		}
		ok = true
	}
	return first, last, ok
}

func derivedRoles() (out []Role) {
	for _, r := range roles().Roles {
		if len(r.From) > 0 {
			out = append(out, r)
		}
	}
	return out
}

// derive works out the roles that have a rule and no column, in the order of the dictionary: amount comes before what is left of it.
// Hours are the times that stood behind the days, or nothing when the table has none.
func (s *sheet) derive(at int, hours []any) {
	s.checkCostPerLine()
	for _, r := range derivedRoles() {
		rule, ok := ruleFor(r.ID, func(id string) bool { return s.has(id) })
		if !ok || s.has(r.ID) {
			continue
		}
		a, b := rule.A, strings.TrimSuffix(rule.B, "?")
		if !s.has(a) || rule.Op == "hour" && hours == nil { // it would come from a rule that could not be used
			continue
		}
		s.cols[r.ID], s.names[r.ID], s.kinds[r.ID], s.from[r.ID] = at, NameOf(r.ID), r.Kind, []string{a}
		if b != "" && s.has(b) {
			s.from[r.ID] = append(s.from[r.ID], b)
		}
		for i, row := range s.rows {
			if row[at] = s.work(rule.Op, row, a, b); rule.Op == "hour" {
				row[at] = hours[i]
			}
		}
		at++
		if rule.Op == "times" {
			s.tell(Notice{Check: "worked_out", Outcome: Say, Role: r.ID, Text: lang.T("Bảng không có cột «%s» nên lấy «%s» nhân «%s».", NameOf(r.ID), s.names[a], s.names[b])})
		}
	}
}

var timeOfDay = regexp.MustCompile(`[ T,](\d{1,2}):\d{2}`)

// hoursOf reads the hour of each row. A day in a sheet keeps no time, so this is done on the cells as they came.
func hoursOf(rows [][]any, cols []origin) (out []any) {
	i := slices.IndexFunc(cols, func(c origin) bool { return c.role == "day" })
	if i < 0 {
		return nil
	}
	for n, r := range rows {
		if cols[i].at >= len(r) {
			continue
		}
		t, _ := r[cols[i].at].(string)
		if m := timeOfDay.FindStringSubmatch(t); m != nil {
			if h, err := strconv.Atoi(m[1]); err == nil && h < 24 {
				if out == nil {
					out = make([]any, len(rows))
				}
				out[n] = float64(h)
			}
		}
	}
	return out
}

func (s *sheet) work(op string, row []any, a, b string) any {
	x, y := s.cell(row, a), s.cell(row, b)
	switch op {
	case "same":
		return x
	case "weekday":
		if d, ok := x.(time.Time); ok {
			return lang.T(weekdays[(int(d.Weekday())+6)%7])
		}
		return nil
	case "days":
		from, okA := x.(time.Time)
		to, okB := y.(time.Time)
		if okA && okB {
			return math.Round(to.Sub(from).Hours() / 24)
		}
		return nil
	}
	for role, c := range map[string]any{a: x, b: y} {
		if _, isNumber := c.(float64); c != nil && !isNumber {
			if u, ok := c.(unreadable); ok {
				return u
			}
			return unreadable{s.names[role]}
		}
	}
	p, okP := x.(float64)
	q, okQ := y.(float64)
	if op == "times" {
		if okP && okQ {
			return p * q
		}
		return nil
	}
	if okP || okQ {
		return p - q
	}
	return nil
}

// The units people write into a header, in the form of parsers.Fold. The word is looked up where it is written.
var headerUnits = []struct {
	factor float64
	word   string
	find   *regexp.Regexp
}{
	{1e9, "tỷ đồng", regexp.MustCompile(`\bty (dong|vnd)\b|\(\s*ty\s*(d|vnd)?\s*\)|1[.,]?000[.,]?000[.,]?000 ?(d|vnd|dong)\b|` + inEnglish("billions?|bn"))},
	{1e6, "triệu đồng", regexp.MustCompile(`\btrieu (dong|vnd)\b|\(\s*(trieu|tr)\s*\.?\s*(d|vnd)?\s*\)|\btrd\b|\b1[.,]?000[.,]?000 ?(d|vnd|dong)\b|` + inEnglish("millions?|mn|mln"))},
	{1e3, "nghìn đồng", regexp.MustCompile(`\b(nghin|ngan) (dong|vnd)\b|\(\s*(nghin|ngan|k)\s*(d|vnd)?\s*\)|\b1[.,]?000 ?(d|vnd|dong)\b|` + inEnglish("thousands?|'000s?"))},
}

// inEnglish is a pattern for "million VND", "VND million", "(million)" and "(in millions)". Another currency keeps its unit.
func inEnglish(word string) string {
	return `\b(` + word + `) (of )?(dong|vnd|d)\b|\b(vnd|dong) (` + word + `)|\(\s*(in )?(` + word + `)( of)?( ?(d|dong|vnd))?\s*\)`
}

var inBrackets = regexp.MustCompile(`\s*[(\[][^)\]]*[)\]]\s*$`)

// headerUnit reads "Doanh thu (nghìn đồng)": the factor, the unit in words, and the name without it.
func headerUnit(header string) (float64, string, string) {
	f := strings.ReplaceAll(strings.ReplaceAll(parsers.Fold(header), "₫", "d"), "[", "(")
	f = strings.ReplaceAll(f, "]", ")")
	for _, u := range headerUnits {
		if u.find.MatchString(f) {
			bare := strings.TrimSpace(inBrackets.ReplaceAllString(header, ""))
			if bare == "" {
				bare = header
			}
			return u.factor, u.word, bare
		}
	}
	return 1, "", header
}
