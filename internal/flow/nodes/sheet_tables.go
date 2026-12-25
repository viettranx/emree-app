package nodes

import (
	"context"

	"localai/internal/flow"
	"localai/internal/parsers"
)

// SheetTable is a table with the name of the sheet it stands on.
type SheetTable struct {
	Name string
	flow.Grid
}

const titleRows = 20 // rows above a table that may hold a title, a company or a date

// ReadTables reads every sheet of an Excel or CSV file as a table, with numbers and days found out the way table.read does.
// A sheet without a table is left out. The row with the names is the first one that is filled about as far as the table is wide.
func ReadTables(ctx context.Context, reader Reader, name string, file []byte) ([]SheetTable, error) {
	sheets, err := sheetsOf(ctx, reader, name, file)
	if err != nil {
		return nil, told(err)
	}
	var out []SheetTable
	for _, s := range sheets {
		g, err := sheetGrid(s, 0, 0)
		if err != nil {
			if len(sheets) > 1 {
				continue
			}
			return nil, err
		}
		if len(g.Rows) == 0 {
			continue
		}
		kinds(g, guess, false, false)
		out = append(out, SheetTable{s.Name, g})
	}
	if len(out) == 0 {
		return nil, flow.Fail("table_empty")
	}
	return out, nil
}

// headRow finds the row with the names of the columns: the first one that is nearly as full as the fullest.
func headRow(s parsers.Sheet) int {
	filled := func(r parsers.SheetRow) (n int) {
		for _, c := range r.Cells {
			if !blank(c) {
				n++
			}
		}
		return n
	}
	rows := s.Rows[:min(len(s.Rows), titleRows+1)]
	widest := 0
	for _, r := range rows {
		widest = max(widest, filled(r))
	}
	for _, r := range rows {
		if n := filled(r); n > 0 && n*3 >= widest*2 {
			return r.Number
		}
	}
	return 1
}
