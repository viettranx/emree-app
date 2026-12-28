package parsers

import (
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"localai/internal/lang"
)

const (
	mostCSV     = 20 << 20 // bytes
	mostCSVRows = 500_000
	wholeRows   = 300 // a table up to here is given with all its rows
	wholeText   = 16 << 10
	sampleRows  = 20 // of a longer one
	mostTold    = 60 // columns that are described
	mostChoices = 8  // a column with so few different values is told with all of them
)

// CSV reads the rows that have something in them, and finds out what stands between the cells. Nothing is unpacked, so it needs no process of its own.
func CSV(b []byte, most int) (Sheet, error) {
	var s Sheet
	if len(b) > mostCSV {
		return s, &Error{Code: CodeTooBig, Value: mostCSV}
	}
	text, _, err := decode(b)
	if err != nil {
		return s, err
	}
	r := csv.NewReader(strings.NewReader(text))
	r.Comma, r.FieldsPerRecord, r.LazyQuotes = separator(text), -1, true
	for {
		record, err := r.Read()
		if errors.Is(err, io.EOF) {
			return s, nil
		}
		if err != nil {
			return s, &Error{Code: CodeDamaged}
		}
		cells, some := make([]any, len(record)), false
		for i, x := range record {
			if x = strings.TrimSpace(x); x != "" {
				cells[i], some = x, true
			}
		}
		if !some {
			continue
		}
		if len(s.Rows) == most {
			return s, &Error{Code: CodeBlocks, Value: int64(most)}
		}
		line, _ := r.FieldPos(0)
		s.Rows = append(s.Rows, SheetRow{Number: line, Cells: cells})
	}
}

func separator(text string) rune {
	head := text[:min(len(text), 4000)]
	if i := strings.LastIndexByte(head, '\n'); i > 0 {
		head = head[:i]
	}
	first, _, _ := strings.Cut(head, "\n")
	best, most := ',', 0
	for _, r := range []rune{';', '\t', ',', '|'} {
		if n := strings.Count(first, string(r)); n > most {
			best, most = r, n
		}
	}
	return best
}

// CSVOverview tells a model what is in a table without giving it the table: the columns with their kinds, their values and sums, worked out over all rows.
func CSVOverview(b []byte) (string, error) {
	s, err := CSV(b, mostCSVRows)
	if err != nil || len(s.Rows) == 0 {
		return "", err
	}
	text, _, _ := overview(s)
	return text, nil
}

// readCSV adds the rows themselves: all of a short table, the first ones of a long one.
func readCSV(file []byte) (string, error) {
	s, err := CSV(file, mostCSVRows)
	if err != nil || len(s.Rows) == 0 {
		return "", err
	}
	text, names, rows := overview(s)
	var b strings.Builder
	size, shown := 0, len(rows)
	for _, r := range rows {
		for _, c := range r.Cells {
			size += len(shortCell(c)) + 3
		}
	}
	if len(rows) > wholeRows || size > wholeText {
		shown = min(sampleRows, len(rows))
	}
	b.WriteString(text + "\n\n")
	if shown < len(rows) {
		b.WriteString(lang.T("Dưới đây CHỈ là %d hàng đầu làm mẫu, còn %d hàng không đưa vào. Đừng kết luận về cả bảng từ các hàng mẫu, chỉ dùng số liệu máy đã tính ở trên. Cần lọc hay gom nhóm trên cả bảng thì khuyên người dùng làm bằng quy trình bảng tính.", shown, len(rows)-shown) + "\n")
	} else {
		b.WriteString(lang.T("Toàn bộ các hàng:") + "\n")
	}
	b.WriteString(lang.As("table", "dòng") + " | " + strings.Join(names, " | ") + "\n")
	for _, r := range rows[:shown] {
		fmt.Fprintf(&b, "%d", r.Number)
		for i := range min(len(r.Cells), maxColumn) {
			b.WriteString(" | " + shortCell(r.Cells[i]))
		}
		b.WriteString("\n")
	}
	return strings.TrimSpace(b.String()), nil
}

func shortCell(v any) string {
	s, _ := v.(string)
	return shorten(oneLine(s), 200)
}

func shorten(s string, most int) string {
	if utf8.RuneCountInString(s) <= most {
		return s
	}
	return string([]rune(s)[:most]) + "…"
}

// overview also returns the names of the columns and the rows below them.
func overview(s Sheet) (string, []string, []SheetRow) {
	wide := 0
	for _, r := range s.Rows {
		wide = max(wide, len(r.Cells))
	}
	wide = min(wide, maxColumn)
	rows, names := s.Rows[1:], make([]string, wide)
	for i := range names {
		if i < len(s.Rows[0].Cells) {
			names[i] = shorten(shortCell(s.Rows[0].Cells[i]), 80)
		}
		if _, ok := Number(names[i], CommaIsDot); ok { // a table without a head
			rows = s.Rows
		}
	}
	for i := range names {
		if names[i] == "" || len(rows) == len(s.Rows) {
			names[i] = lang.T("Cột %d", i+1)
		}
	}
	typed := make([][]any, len(rows)) // the rows themselves stay as they are written in the file
	for i, r := range rows {
		typed[i] = make([]any, wide)
		copy(typed[i], r.Cells)
	}
	Kinds(typed, wide, GuessStyle, false, false)
	totals := make([]bool, len(rows))
	for i, r := range rows {
		cells := make([]string, len(r.Cells))
		for j, c := range r.Cells {
			cells[j], _ = c.(string)
		}
		totals[i] = sheetRow{cells: cells}.isTotal()
	}
	var b strings.Builder
	b.WriteString(lang.T("Bảng có %s hàng dữ liệu và %d cột. Máy đã đọc hết các hàng và tính đúng:", figure(float64(len(rows))), wide) + "\n")
	for i, name := range names[:min(wide, mostTold)] {
		b.WriteString("- “" + name + "”: " + describe(typed, totals, i) + "\n")
	}
	if wide > mostTold {
		b.WriteString(lang.T("- và %d cột nữa", wide-mostTold) + "\n")
	}
	if slices.Contains(totals, true) {
		b.WriteString(lang.T("Các tổng ở trên không tính những hàng đã ghi sẵn là tổng cộng.") + "\n")
	}
	return strings.TrimSpace(b.String()), names, rows
}

func describe(rows [][]any, totals []bool, column int) string {
	var numbers []float64
	var days []string
	values := map[string]int{}
	var order []string
	filled := 0
	for i, r := range rows {
		if r[column] == nil || totals[i] {
			continue
		}
		filled++
		switch v := r[column].(type) {
		case float64:
			numbers = append(numbers, v)
		case string:
			if _, err := time.Parse(time.DateOnly, v); err == nil {
				days = append(days, v)
			}
			if v = shorten(oneLine(v), 60); values[v] == 0 && len(order) < 1000 {
				order = append(order, v)
			}
			if len(order) < 1000 || values[v] > 0 {
				values[v]++
			}
		}
	}
	empty := ""
	if n := len(rows) - filled - marked(totals); n > 0 {
		empty = lang.T(", %s ô trống", figure(float64(n)))
	}
	switch {
	case filled == 0:
		return lang.T("trống")
	case len(numbers) == filled:
		out := lang.T("số, nhỏ nhất %s, lớn nhất %s", figure(slices.Min(numbers)), figure(slices.Max(numbers)))
		if !counts(numbers) {
			total := 0.0
			for _, v := range numbers {
				total += v
			}
			out += lang.T(", tổng %s, trung bình %s", figure(total), figure(total/float64(filled)))
		}
		return out + empty
	case len(days) == filled:
		return lang.T("ngày, từ %s đến %s", dayOf(slices.Min(days)), dayOf(slices.Max(days))) + empty
	case len(numbers) > 0:
		return lang.T("lẫn lộn: %s ô là số, %s ô là chữ, ví dụ %s", figure(float64(len(numbers))), figure(float64(filled-len(numbers))), strings.Join(order[:min(3, len(order))], "; ")) + empty
	case len(order) <= mostChoices && filled > len(order):
		slices.SortStableFunc(order, func(a, b string) int { return values[b] - values[a] })
		var parts []string
		for _, v := range order {
			parts = append(parts, lang.T("%s (%s hàng)", v, figure(float64(values[v]))))
		}
		return lang.T("chữ, gồm %s", strings.Join(parts, ", ")) + empty
	}
	many := figure(float64(len(order)))
	if len(order) == 1000 {
		many = lang.T("hơn %s", figure(1000))
	}
	return lang.T("chữ, %s giá trị khác nhau, ví dụ %s", many, strings.Join(order[:min(3, len(order))], "; ")) + empty
}

func marked(list []bool) (n int) {
	for _, x := range list {
		if x {
			n++
		}
	}
	return n
}

func dayOf(s string) string {
	t, _ := time.Parse(time.DateOnly, s)
	return lang.Day(t)
}

// Harmless keeps Excel from running a text of a stranger as a formula. A phone number such as +84 90 stays as it is.
func Harmless(s string) string {
	if s == "" || !strings.ContainsRune("=@+-\t\r", rune(s[0])) || strings.ContainsRune("+-", rune(s[0])) && strings.Trim(s[1:], "0123456789 .,") == "" {
		return s
	}
	return "'" + s
}
