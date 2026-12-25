package parsers

import (
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/xuri/excelize/v2"

	"localai/internal/lang"
)

// NewSheet is a sheet to write. Head is its first row; the cells are like those of a SheetRow.
type NewSheet struct {
	Name string
	Head []string
	Rows [][]any
}

// SheetStyle says how a new Excel file looks.
type SheetStyle struct {
	Lines bool // lines around the cells, and the first row stays in sight
	Money bool // large numbers have a sign between the thousands
}

const (
	maxSheets    = 50
	maxCells     = 1_000_000 // all of them are in memory
	maxCellText  = excelize.TotalCellChars
	maxSheetName = 31
)

// NewXLSX makes an Excel file. A text is always written as a text, so that nothing in it becomes a formula.
func NewXLSX(list []NewSheet, style SheetStyle) ([]byte, error) {
	cells := 0
	for _, s := range list {
		cells += len(s.Head) * (len(s.Rows) + 1)
	}
	if len(list) == 0 || len(list) > maxSheets || cells > maxCells {
		return nil, &Error{Code: CodeBlocks, Value: maxCells}
	}
	f := excelize.NewFile()
	defer f.Close()
	names := map[string]bool{}
	for i, s := range list {
		name := sheetName(s.Name, i, names)
		var err error
		if i == 0 {
			err = f.SetSheetName("Sheet1", name)
		} else {
			_, err = f.NewSheet(name)
		}
		if err == nil {
			err = writeSheet(f, name, s, style)
		}
		if err != nil {
			return nil, err
		}
	}
	b, err := f.WriteToBuffer()
	if err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

// sheetName makes a name that Excel accepts and that is not there yet. Excel does not care about upper and lower case.
func sheetName(name string, i int, used map[string]bool) string {
	name = strings.Map(func(r rune) rune {
		if r < ' ' || r > 0xFFFF || strings.ContainsRune(`:\/?*[]`, r) {
			return '-'
		}
		return r
	}, name)
	name = strings.TrimSpace(strings.Trim(strings.TrimSpace(name), "'"))
	if name == "" || strings.EqualFold(name, "History") { // a name of Excel's own
		name = lang.As("sheet", "Trang") + " " + strconv.Itoa(i+1)
	}
	for n := 1; ; n++ {
		tail := ""
		if n > 1 {
			tail = " " + strconv.Itoa(n)
		}
		r := []rune(name)
		out := strings.TrimSpace(string(r[:min(len(r), maxSheetName-len(tail))])) + tail
		if key := strings.ToLower(out); !used[key] {
			used[key] = true
			return out
		}
	}
}

func writeSheet(f *excelize.File, sheet string, s NewSheet, style SheetStyle) error {
	look := func(format string, bold bool) (int, error) {
		x := &excelize.Style{}
		if format != "" {
			x.CustomNumFmt = &format
		}
		if bold {
			x.Font = &excelize.Font{Bold: true}
		}
		if style.Lines {
			for _, side := range []string{"left", "top", "right", "bottom"} {
				x.Border = append(x.Border, excelize.Border{Type: side, Color: "BFBFBF", Style: 1})
			}
		}
		return f.NewStyle(x)
	}
	set := func(column, row int, v any, id int) error {
		at, err := excelize.CoordinatesToCellName(column, row)
		if err != nil {
			return err
		}
		if t, ok := v.(string); ok {
			err = f.SetCellStr(sheet, at, clipCell(t))
		} else if v != nil {
			err = f.SetCellValue(sheet, at, v)
		}
		if err == nil {
			err = f.SetCellStyle(sheet, at, at, id)
		}
		return err
	}
	var ids [4]int
	for i, x := range []struct {
		format string
		bold   bool
	}{{"", false}, {"", true}, {"dd/mm/yyyy", false}, {"#,##0.##", false}} {
		var err error
		if ids[i], err = look(x.format, x.bold); err != nil {
			return err
		}
	}
	whole, err := look("#,##0", false)
	if err != nil {
		return err
	}
	for i, h := range s.Head {
		if err := set(i+1, 1, h, ids[1]); err != nil {
			return err
		}
		money := style.Money && IsMoney(s.Rows, i)
		width := utf8.RuneCountInString(h)
		for n, r := range s.Rows {
			if i >= len(r) {
				continue
			}
			v, id := r[i], ids[0]
			if t, ok := v.(string); ok {
				width = max(width, utf8.RuneCountInString(t))
				if day, err := time.Parse(time.DateOnly, t); err == nil && day.Year() >= 1900 {
					v, id = day, ids[2]
				}
			} else if x, ok := v.(float64); ok {
				width = max(width, 12)
				if money {
					if id = ids[3]; x == float64(int64(x)) {
						id = whole
					}
				}
			}
			if err := set(i+1, n+2, v, id); err != nil {
				return err
			}
		}
		letter, err := excelize.ColumnNumberToName(i + 1)
		if err != nil {
			return err
		}
		if err := f.SetColWidth(sheet, letter, letter, float64(min(max(width+2, 8), 50))); err != nil {
			return err
		}
	}
	if style.Lines {
		return f.SetPanes(sheet, &excelize.Panes{Freeze: true, YSplit: 1, TopLeftCell: "A2", ActivePane: "bottomLeft"})
	}
	return nil
}

func clipCell(s string) string {
	if utf8.RuneCountInString(s) <= maxCellText {
		return s
	}
	return string([]rune(s)[:maxCellText])
}

// IsMoney says whether a column holds amounts for which a sign between the thousands helps. Years and small counts need none.
func IsMoney(rows [][]any, column int) bool {
	large := false
	for _, r := range rows {
		if column >= len(r) || r[column] == nil {
			continue
		}
		v, ok := r[column].(float64)
		if !ok {
			if s, text := r[column].(string); text && s == "" {
				continue
			}
			return false
		}
		large = large || v >= 10_000 || v <= -10_000
	}
	return large
}
