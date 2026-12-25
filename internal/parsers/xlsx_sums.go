package parsers

import (
	"slices"
	"strconv"
	"strings"

	"github.com/xuri/excelize/v2"
	"golang.org/x/text/unicode/norm"

	"localai/internal/lang"
)

// sums adds up the columns of numbers, because small models are bad at it. Rows that hold a total already are left out.
// It returns one line, or nothing when there is no such column.
func sums(rows []sheetRow) string {
	var parts []string
	for column := range maxColumn {
		values, first, last, texts, left := []float64{}, 0, 0, 0, false
		for _, r := range rows {
			if column >= len(r.cells) || r.cells[column] == "" {
				continue
			}
			v, ok := number(r.raw, column)
			switch {
			case !ok:
				texts++
			case r.isTotal():
				left = true
			default:
				if len(values) == 0 {
					first = r.number
				}
				last = r.number
				values = append(values, v)
			}
		}
		if len(values) < 3 || texts > len(values)/2 || counts(values) {
			continue
		}
		total := 0.0
		for _, v := range values {
			total += v
		}
		letter, _ := excelize.ColumnNumberToName(column + 1)
		part := lang.T("cột %s dòng %d đến %d có %d số, tổng %s, nhỏ nhất %s, lớn nhất %s", letter, first, last, len(values), figure(total), figure(slices.Min(values)), figure(slices.Max(values)))
		if left {
			part += lang.T(" (không tính dòng tổng có sẵn)")
		}
		parts = append(parts, part)
	}
	if len(parts) == 0 {
		return ""
	}
	return lang.T("Máy đã tính đúng: %s.", strings.Join(parts, "; "))
}

func number(raw []string, column int) (float64, bool) {
	if column >= len(raw) {
		return 0, false
	}
	v, err := strconv.ParseFloat(strings.TrimSpace(raw[column]), 64)
	return v, err == nil && v-v == 0
}

// counts is true for 1, 2, 3 and so on, also for years: they number the rows.
func counts(values []float64) bool {
	for i := 1; i < len(values); i++ {
		if values[i] != values[i-1]+1 {
			return false
		}
	}
	return true
}

func figure(v float64) string { return lang.Rounded(v, 2) }

func (r sheetRow) isTotal() bool {
	for _, c := range r.cells {
		c = strings.ToLower(norm.NFC.String(c))
		for _, w := range []string{"tổng", "cộng", "total", "sum"} {
			if strings.HasPrefix(c, w) {
				return true
			}
		}
	}
	return false
}
