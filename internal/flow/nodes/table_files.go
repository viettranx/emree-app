package nodes

import (
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"path"
	"slices"
	"strings"

	"localai/internal/flow"
	"localai/internal/lang"
	"localai/internal/parsers"
)

func tableNode(m flow.Manifest) flow.Manifest {
	m.Version, m.Group = 1, "table"
	return m
}

func tableRead(reader Reader) flow.Definition {
	return flow.Definition{
		Manifest: tableNode(flow.Manifest{Type: "table.read", Icon: "sheet", Title: "Đọc bảng tính", About: "Excel, CSV thành bảng",
			Inputs:  one("f", "Tệp", flow.File),
			Outputs: []flow.Output{{ID: "b", Title: "Bảng", Kind: flow.Table}},
			Settings: append([]flow.Setting{
				{ID: "sheet", Title: "Trang tính", Control: flow.CtlSelect, Default: "first", Options: options("first", "Trang đầu tiên", "all", "Tất cả các trang", "named", "Theo tên")},
				{ID: "sheet_name", Title: "Tên trang tính", Control: flow.CtlText, Required: true, Max: num(200), ShowIf: map[string]string{"sheet": "named"}},
				{ID: "header", Title: "Tên cột ở dòng", Hint: "Ghi 0 thì app tự tìm, kể cả khi phía trên có tên bảng", Control: flow.CtlNumber, Default: 0, Min: num(0), Max: num(1000), Whole: true},
			}, advanced(
				flow.Setting{ID: "decimal", Title: "Dấu thập phân", Control: flow.CtlSegmented, Default: guess, Options: options(guess, "Tự đoán", commaIsDot, "1.234,5", dotIsDot, "1,234.5")},
				flow.Setting{ID: "dates", Title: "Kiểu ghi ngày", Control: flow.CtlSegmented, Default: "day", Options: options("day", "Ngày/tháng", "month", "Tháng/ngày")},
				flow.Setting{ID: "skip_last", Title: "Số dòng cuối cần bỏ", Control: flow.CtlNumber, Default: 0, Min: num(0), Max: num(1000), Whole: true},
			)...)}),
		Run: func(ctx context.Context, c *flow.Call) (map[string]flow.Value, error) {
			f, b, err := c.Open(c.In["f"])
			if err != nil {
				return nil, err
			}
			g, err := ReadTable(ctx, reader, c.Settings, f.Name, b)
			if err != nil {
				return nil, err
			}
			return tables("b", g)
		},
	}
}

// ReadTable reads the table of an Excel or CSV file the way the settings of a table.read node say.
func ReadTable(ctx context.Context, reader Reader, s flow.Settings, name string, b []byte) (flow.Grid, error) {
	sheets, err := sheetsOf(ctx, reader, name, b)
	if err != nil {
		return flow.Grid{}, told(err)
	}
	if sheets, err = chosenSheets(sheets, s); err != nil {
		return flow.Grid{}, err
	}
	var list []flow.Grid
	for _, x := range sheets {
		g, err := sheetGrid(x, int(s.Number("header")), int(s.Number("skip_last")))
		if err != nil {
			if len(sheets) > 1 { // a sheet with a title page has no table
				continue
			}
			return flow.Grid{}, err
		}
		list = append(list, g)
	}
	if len(list) == 0 {
		return flow.Grid{}, flow.Fail("table_empty")
	}
	g, err := stack(list, nil, true)
	if err != nil {
		return flow.Grid{}, err
	}
	kinds(g, s.Text("decimal"), s.Text("dates") == "month", false)
	return g, nil
}

func sheetsOf(ctx context.Context, reader Reader, name string, b []byte) ([]parsers.Sheet, error) {
	switch strings.ToLower(path.Ext(name)) {
	case ".xlsx", ".xlsm":
		return reader.Sheets(ctx, b)
	case ".csv", ".tsv":
		return readCSV(b)
	}
	return nil, flow.Fail("file_format")
}

func chosenSheets(list []parsers.Sheet, s flow.Settings) ([]parsers.Sheet, error) {
	switch s.Text("sheet") {
	case "all":
		return list, nil
	case "named":
		want := s.Text("sheet_name")
		for _, x := range list {
			if folded(x.Name) == folded(want) {
				return []parsers.Sheet{x}, nil
			}
		}
		return nil, flow.Fail("sheet_gone", "sheet", want)
	}
	return list[:min(1, len(list))], nil
}

func sheetGrid(s parsers.Sheet, header, skipLast int) (flow.Grid, error) {
	if header == 0 {
		header = headRow(s)
	}
	at := slices.IndexFunc(s.Rows, func(r parsers.SheetRow) bool { return r.Number == header })
	if at < 0 {
		return flow.Grid{}, flow.Fail("table_empty")
	}
	rows := s.Rows[at:max(at+1, len(s.Rows)-skipLast)]
	list := make([][]any, len(rows))
	for i, r := range rows {
		list[i] = r.Cells
	}
	return grid(list)
}

func readCSV(b []byte) ([]parsers.Sheet, error) {
	s, err := parsers.CSV(b, mostRows+1)
	if errors.Is(err, &parsers.Error{Code: parsers.CodeBlocks}) {
		return nil, tooLong()
	}
	return []parsers.Sheet{s}, err
}

func tableWrite() flow.Definition {
	return flow.Definition{
		Manifest: tableNode(flow.Manifest{Type: "table.write", Icon: "file-spreadsheet", Title: "Ghi ra Excel", About: "Mỗi bảng một trang tính",
			Inputs:  []flow.Port{{ID: "b", Title: "Bảng", Kinds: []flow.Kind{flow.Table}, Repeat: 1, Named: true}},
			Outputs: []flow.Output{{ID: "f", Title: "Tệp", Kind: flow.File}},
			Settings: append([]flow.Setting{
				{ID: "format", Title: "Dạng tệp", Control: flow.CtlSegmented, Default: "xlsx", Options: options("xlsx", "Excel", "csv", "CSV")},
				{ID: "sheet", Title: "Tên trang tính", Hint: "Khi có nhiều bảng, mỗi trang mang tên ô đưa bảng vào", Control: flow.CtlPrompt, Max: num(200)},
			}, advanced(toggle("lines", "Kẻ bảng, cố định dòng đầu", true), toggle("money", "Hiện tiền có dấu chấm", true))...)}),
		Run: func(_ context.Context, c *flow.Call) (map[string]flow.Value, error) {
			var list []parsers.NewSheet
			title := oneLine(filled(c, "sheet"))
			for i, v := range c.In["b"].Items {
				g, ok := v.Grid()
				if !ok {
					return nil, flow.Fail("unexpected")
				}
				list = append(list, parsers.NewSheet{Name: c.From["b"][i], Head: g.Columns, Rows: g.Rows})
			}
			if len(list) == 1 && title != "" {
				list[0].Name = title
			}
			name := title
			if name == "" {
				name = lang.T("Bảng")
			}
			if c.Settings.Text("format") == "csv" {
				if len(list) != 1 {
					return nil, flow.Fail("csv_one")
				}
				b, err := writeCSV(list[0])
				if err != nil {
					return nil, err
				}
				return saved(c, "f", name, ".csv", b)
			}
			b, err := parsers.NewXLSX(list, parsers.SheetStyle{Lines: c.Settings.On("lines"), Money: c.Settings.On("money")})
			if err != nil {
				return nil, told(err)
			}
			return saved(c, "f", name, ".xlsx", b)
		},
	}
}

func saved(c *flow.Call, port, name, ext string, b []byte) (map[string]flow.Value, error) {
	name = strings.NewReplacer("/", "-", `\`, "-").Replace(name) // a date in a title is not a folder
	v, err := c.Save(name+ext, b)
	if err != nil {
		return nil, err
	}
	return out(port, v), nil
}

func writeCSV(s parsers.NewSheet) ([]byte, error) {
	var b bytes.Buffer
	b.WriteString("\uFEFF") // Excel only reads Vietnamese letters right with this in front
	w := csv.NewWriter(&b)
	line := func(cells []any) error {
		record := make([]string, len(cells))
		for i, c := range cells {
			if record[i] = cellText(c); !isNumber(c) {
				record[i] = harmless(record[i])
			}
		}
		return w.Write(record)
	}
	head := make([]any, len(s.Head))
	for i, h := range s.Head {
		head[i] = h
	}
	if err := line(head); err != nil {
		return nil, err
	}
	for _, r := range s.Rows {
		if err := line(r); err != nil {
			return nil, err
		}
	}
	w.Flush()
	return b.Bytes(), w.Error()
}

func isNumber(v any) bool { _, ok := v.(float64); return ok }

// harmless keeps Excel from running a text of a stranger as a formula. A phone number such as +84 90 stays as it is.
func harmless(s string) string {
	if s == "" || !strings.ContainsRune("=@+-\t\r", rune(s[0])) || strings.ContainsRune("+-", rune(s[0])) && strings.Trim(s[1:], "0123456789 .,") == "" {
		return s
	}
	return "'" + s
}
