package parsers

import (
	"archive/zip"
	"bytes"
	"fmt"
	"regexp"
	"strings"

	"github.com/xuri/excelize/v2"

	"localai/internal/lang"
)

const (
	mergeSize = 5 << 20 // bytes of a file whose merged cells are still looked up; that needs the whole sheet in memory
	maxColumn = 200
)

// readXLSX returns every sheet as rows like "5 | Ghế | 50", with the numbers and letters of Excel, so that a cell can be named.
// The values are those that Excel stored and shows. Formulas are not calculated again.
func readXLSX(file []byte, l Limits) (string, error) {
	f, err := openXLSX(file, l)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	found := false
	for _, name := range f.GetSheetList() {
		rows, err := sheetRows(f, name, l.Text-int64(b.Len()))
		if err != nil {
			return "", err
		}
		if len(rows) == 0 {
			continue
		}
		added := sums(rows)
		if len(file) <= mergeSize {
			fillMerged(f, name, rows)
		}
		found = true
		hidden := ""
		if seen, err := f.GetSheetVisible(name); err == nil && !seen {
			hidden = lang.T(" (đang ẩn)")
		}
		b.WriteString(lang.T("# Trang tính “%s”%s", oneLine(name), hidden) + "\n")
		if added != "" { // in front, where also the first part of a long sheet has it
			b.WriteString(added + "\n")
		}
		wide := 0
		for _, r := range rows {
			wide = max(wide, len(r.cells))
		}
		b.WriteString(lang.As("table", "dòng"))
		for i := range wide {
			letter, _ := excelize.ColumnNumberToName(i + 1)
			b.WriteString(" | " + letter)
		}
		b.WriteString("\n")
		for _, r := range rows {
			fmt.Fprintf(&b, "%d | %s\n", r.number, strings.Join(r.cells, " | "))
		}
		if int64(b.Len()) > l.Text {
			return "", &Error{Code: CodeBlocks, Value: l.Text}
		}
	}
	if !found {
		return "", nil
	}
	return strings.TrimSpace(b.String()), nil
}

func openXLSX(file []byte, l Limits) (*excelize.File, error) {
	if bytes.HasPrefix(file, []byte{0xD0, 0xCF, 0x11, 0xE0}) {
		return nil, &Error{Code: CodeLocked}
	}
	z, err := zip.NewReader(bytes.NewReader(file), int64(len(file)))
	if err != nil {
		return nil, &Error{Code: CodeDamaged}
	}
	if len(z.File) > l.Entries {
		return nil, &Error{Code: CodeEntries, Value: int64(l.Entries)}
	}
	f, err := excelize.OpenReader(bytes.NewReader(file), excelize.Options{
		UnzipSizeLimit: l.Expanded, UnzipXMLSizeLimit: l.Expanded, // the same, so that nothing is put into temporary files
		ShortDatePattern: "dd/mm/yyyy", LongDatePattern: "dd/mm/yyyy",
	})
	if err != nil {
		return nil, &Error{Code: CodeDamaged}
	}
	return f, nil
}

type sheetRow struct {
	number int
	cells  []string // as Excel shows them
	raw    []string // as they are stored
}

// sheetRows reads the rows that have something in them.
func sheetRows(f *excelize.File, name string, left int64) ([]sheetRow, error) {
	rows, err := f.Rows(name)
	if err != nil {
		return nil, nil // a sheet that is only a chart
	}
	defer rows.Close()
	stored, err := f.Rows(name)
	if err != nil {
		return nil, nil
	}
	defer stored.Close()
	var out []sheetRow
	for n := 1; rows.Next(); n++ {
		cells, err := rows.Columns()
		if err != nil {
			return nil, &Error{Code: CodeDamaged}
		}
		var raw []string
		if stored.Next() {
			raw, _ = stored.Columns(excelize.Options{RawCellValue: true})
		}
		cells = cells[:min(len(cells), maxColumn)]
		last := 0
		for i, c := range cells {
			if cells[i] = oneLine(c); cells[i] != "" {
				last = i + 1
			}
			left -= int64(len(cells[i])) + 3
		}
		if left < 0 {
			return nil, &Error{Code: CodeBlocks}
		}
		if last > 0 {
			out = append(out, sheetRow{n, cells[:last], raw})
		}
	}
	if rows.Error() != nil {
		return nil, &Error{Code: CodeDamaged}
	}
	markTexts(f, name, out)
	return out, nil
}

// grouped is 420.000, which as a text means 420 thousand and as a number of Excel 420.
var grouped = regexp.MustCompile(`^-?\d{1,3}\.\d{3}$`)

const mostAsked = 200 // cells of a column; looking one up gets slower further down

// markTexts empties the stored form of such texts, so that nobody takes it for a number of Excel. The text itself stays in cells.
func markTexts(f *excelize.File, name string, rows []sheetRow) {
	type column struct{ asked, texts int }
	seen := map[int]column{}
	for _, r := range rows {
		for i, raw := range r.raw[:min(len(r.raw), len(r.cells))] {
			if !grouped.MatchString(strings.TrimSpace(raw)) {
				continue
			}
			c := seen[i]
			text := c.texts*2 > c.asked
			if c.asked < mostAsked {
				at, _ := excelize.CoordinatesToCellName(i+1, r.number)
				kind, err := f.GetCellType(name, at)
				text = err == nil && (kind == excelize.CellTypeSharedString || kind == excelize.CellTypeInlineString || kind == excelize.CellTypeFormula)
				c.asked++
				if text {
					c.texts++
				}
				seen[i] = c
			}
			if text {
				r.raw[i] = ""
			}
		}
	}
}

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

// fillMerged writes the value of a merged cell into the rows below it, where a reader would otherwise find nothing. Beside it, the value stays alone.
func fillMerged(f *excelize.File, name string, rows []sheetRow) {
	eachMerged(f, name, rows, func(from, to, column int) {
		for len(rows[to].cells) < column {
			rows[to].cells = append(rows[to].cells, "")
		}
		if column <= len(rows[from].cells) {
			rows[to].cells[column-1] = rows[from].cells[column-1]
		}
	})
}

// eachMerged names every row that a merged cell covers below its first one, as places in rows. from has the value.
func eachMerged(f *excelize.File, name string, rows []sheetRow, do func(from, to, column int)) {
	merged, err := f.GetMergeCells(name)
	if err != nil {
		return
	}
	at := map[int]int{}
	for i, r := range rows {
		at[r.number] = i
	}
	for _, m := range merged {
		column, first, err1 := excelize.CellNameToCoordinates(m.GetStartAxis())
		_, last, err2 := excelize.CellNameToCoordinates(m.GetEndAxis())
		from, there := at[first]
		if err1 != nil || err2 != nil || !there || oneLine(m.GetCellValue()) == "" || column > maxColumn {
			continue
		}
		for n := first + 1; n <= min(last, rows[len(rows)-1].number); n++ {
			if to, ok := at[n]; ok {
				do(from, to, column)
			}
		}
	}
}
