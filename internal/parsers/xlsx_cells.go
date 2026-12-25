package parsers

import (
	"context"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/xuri/excelize/v2"
)

// Sheet is a sheet of an Excel file with its cells as values, for calculating.
type Sheet struct {
	Name string     `json:"name"`
	Rows []SheetRow `json:"rows"` // only those that have something in them
}

// SheetRow is a row with its number in Excel. A cell is a string, a float64, a bool or nil. A date is a string like "2026-12-31".
type SheetRow struct {
	Number int   `json:"number"`
	Cells  []any `json:"cells"`
}

// Sheets returns the sheets of an XLSX. As in Plain, a merged cell has its value in every row.
func (w *Worker) Sheets(ctx context.Context, file []byte) ([]Sheet, error) {
	a, _, err := w.ask(ctx, request{Format: XLSX, Limits: w.Limits, Sheets: true}, file)
	return a.Sheets, err
}

func readSheets(file []byte, l Limits) ([]Sheet, error) {
	f, err := openXLSX(file, l)
	if err != nil {
		return nil, err
	}
	props, err := f.GetWorkbookProps()
	since1904 := err == nil && props.Date1904 != nil && *props.Date1904
	var out []Sheet
	left := l.Text
	for _, name := range f.GetSheetList() {
		rows, err := sheetRows(f, name, left)
		if err != nil {
			return nil, err
		}
		if len(rows) == 0 {
			continue
		}
		s := Sheet{Name: oneLine(name)}
		typed := make([][]any, len(rows))
		for i, r := range rows {
			typed[i] = make([]any, len(r.cells))
			for j, c := range r.cells {
				typed[i][j] = cell(r, j, since1904)
				left -= int64(len(c)) + 3
			}
		}
		if len(file) <= mergeSize {
			typed = fillTyped(f, name, rows, typed)
		}
		for i, r := range rows {
			s.Rows = append(s.Rows, SheetRow{r.number, typed[i]})
		}
		out = append(out, s)
	}
	return out, nil
}

var looksLikeDate = regexp.MustCompile(`(?i)^\d{1,4}[-/.](\d{1,2}|[a-z]{3,9})[-/.]\d{1,4}\b`)

// cell gives a cell the kind it has in Excel. Digits that are a name, such as a phone number or a code with zeros in front, stay text.
func cell(r sheetRow, column int, since1904 bool) any {
	shown := r.cells[column]
	switch shown {
	case "":
		return nil
	case "TRUE":
		return true
	case "FALSE":
		return false
	}
	v, ok := number(r.raw, column)
	if !ok {
		return shown
	}
	raw := strings.TrimSpace(r.raw[column])
	if raw == shown && !IsAmount(raw) || strings.Contains(shown, ":") && !looksLikeDate.MatchString(shown) {
		return shown
	}
	if looksLikeDate.MatchString(shown) && v >= 1 {
		if at, err := excelize.ExcelDateToTime(v, since1904); err == nil {
			return at.Format(time.DateOnly)
		}
	}
	return v
}

var amount = regexp.MustCompile(`^-?(0|[1-9]\d*)(\.\d+)?$`)

// IsAmount says whether a text is a number and not a name made of digits.
func IsAmount(s string) bool {
	_, err := strconv.ParseFloat(s, 64)
	return err == nil && amount.MatchString(s) && len(strings.Trim(s, "-.")) <= 16 // more digits do not fit in a number
}

func fillTyped(f *excelize.File, name string, rows []sheetRow, typed [][]any) [][]any {
	eachMerged(f, name, rows, func(from, to, column int) {
		for len(typed[to]) < column {
			typed[to] = append(typed[to], nil)
		}
		if column <= len(typed[from]) {
			typed[to][column-1] = typed[from][column-1]
		}
	})
	return typed
}
