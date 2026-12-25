package nodes

import (
	"context"
	"regexp"
	"slices"
	"strings"

	"localai/internal/flow"
	"localai/internal/lang"
	"localai/internal/parsers"
)

func docNode(m flow.Manifest) flow.Manifest {
	m.Version, m.Group = 1, "doc"
	return m
}

func docRead(reader Reader) flow.Definition {
	return flow.Definition{
		Manifest: docNode(flow.Manifest{Type: "doc.read", Icon: "file-text", Title: "Đọc tài liệu", About: "Word, PDF, Excel, CSV, trang web, ảnh chụp giấy tờ thành chữ và bảng",
			Inputs:  one("f", "Tệp", flow.File),
			Outputs: []flow.Output{{ID: "t", Title: "Chữ", Kind: flow.Text}, {ID: "b", Title: "Các bảng", Kind: flow.Table, List: true}, {ID: "p", Title: "Từng trang", Kind: flow.Text, List: true}},
			Settings: append([]flow.Setting{
				{ID: "what", Title: "Lấy gì", Control: flow.CtlMulti, Default: []string{"text", "tables"}, Required: true, Options: options("text", "Chữ", "tables", "Bảng", "pages", "Từng trang")},
			}, advanced(
				flow.Setting{ID: "from", Title: "Từ trang", Hint: "Chỉ tệp PDF có số trang", Control: flow.CtlNumber, Default: 1, Min: num(1), Whole: true},
				flow.Setting{ID: "to", Title: "Đến trang", Hint: "Để trống thì đọc đến hết", Control: flow.CtlNumber, Min: num(1), Whole: true},
				toggle("structure", "Giữ tiêu đề, danh sách", true),
			)...)}),
		Run: func(ctx context.Context, c *flow.Call) (map[string]flow.Value, error) {
			f, b, err := c.Open(c.In["f"])
			if err != nil {
				return nil, err
			}
			format, err := parsers.ReadableFormat(f.Name)
			if err != nil {
				return nil, told(err)
			}
			text, err := reader.Plain(ctx, format, b)
			if err != nil {
				return nil, told(err)
			}
			pages := []string{text}
			if format == parsers.PDF {
				pages = pagesOf(text)
				first, last := int(c.Settings.Number("from")), len(pages)
				if c.Settings.Has("to") {
					last = min(last, int(c.Settings.Number("to")))
				}
				if first > last {
					return nil, flow.Fail("item_pages", "count", cellText(float64(len(pages))))
				}
				pages = pages[first-1 : last]
			}
			what, res := c.Settings.Rows("what"), map[string]flow.Value{}
			if slices.Contains(what, "tables") {
				if res["b"], err = tablesIn(ctx, reader, format, f.Name, b, pages); err != nil {
					return nil, told(err)
				}
			}
			if !c.Settings.On("structure") {
				for i := range pages {
					pages[i] = structure.ReplaceAllString(pages[i], "")
				}
			}
			if slices.Contains(what, "text") {
				res["t"] = flow.TextValue(strings.Join(pages, "\n\n"))
			}
			if slices.Contains(what, "pages") {
				list := flow.ListValue()
				for _, p := range pages {
					list.Items = append(list.Items, flow.TextValue(p))
				}
				res["p"] = list
			}
			return res, nil
		},
		Verify: func(s flow.Settings, _ func(string) bool) []*flow.Failure {
			if s.Has("to") && s.Number("to") < s.Number("from") {
				return []*flow.Failure{bad("to")}
			}
			return nil
		},
	}
}

var (
	structure = regexp.MustCompile(`(?m)^(#{1,6} |- )`)
	pageMark  = regexp.MustCompile(`(?m)^\[(?:Trang|Page) \d+/\d+\]$`) // as the reader of PDF files writes it
)

func pagesOf(text string) []string {
	parts := pageMark.Split(text, -1)
	if len(parts) > 1 {
		parts = parts[1:] // nothing stands before the first page
	}
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
	}
	return parts
}

// tablesIn returns the sheets of a spreadsheet, or the tables between the text of a document.
func tablesIn(ctx context.Context, reader Reader, format parsers.Format, name string, b []byte, pages []string) (flow.Value, error) {
	list := flow.ListValue()
	list.Items = []flow.Value{}
	add := func(rows [][]any) error {
		g, err := grid(rows)
		if err != nil {
			return err
		}
		kinds(g, guess, false, false)
		if v, ok := flow.TableValue(g); ok {
			list.Items = append(list.Items, v)
		}
		return nil
	}
	if format == parsers.XLSX || format == parsers.CSVTable {
		sheets, err := sheetsOf(ctx, reader, name, b)
		if err != nil {
			return list, err
		}
		for _, s := range sheets {
			rows := make([][]any, len(s.Rows))
			for i, r := range s.Rows {
				rows[i] = r.Cells
			}
			if len(rows) > 0 {
				if err := add(rows); err != nil {
					return list, err
				}
			}
		}
		return list, nil
	}
	for _, p := range pages {
		var rows [][]any
		end := func() error {
			r := rows
			if rows = nil; len(r) < 2 { // a single row is a line with signs in it
				return nil
			}
			return add(r)
		}
		for l := range strings.Lines(p) {
			cells, ok := tableLine(l)
			if ok {
				if cells != nil {
					rows = append(rows, cells)
				}
			} else if err := end(); err != nil {
				return list, err
			}
		}
		if err := end(); err != nil {
			return list, err
		}
	}
	return list, nil
}

// tableLine reads a line such as "| a | b |". The line under the head of a Markdown table has no cells.
func tableLine(l string) (cells []any, ok bool) {
	l = strings.TrimSpace(l)
	if len(l) < 3 || l[0] != '|' || l[len(l)-1] != '|' {
		return nil, false
	}
	if strings.Trim(l, "|-: ") == "" && strings.Contains(l, "-") {
		return nil, true
	}
	for x := range strings.SplitSeq(l[1:len(l)-1], "|") {
		if x = strings.TrimSpace(x); x == "" {
			cells = append(cells, nil)
		} else {
			cells = append(cells, x)
		}
	}
	return cells, true
}

func docWrite() flow.Definition {
	return flow.Definition{
		Manifest: docNode(flow.Manifest{Type: "doc.write", Icon: "file-pen", Title: "Viết ra tài liệu", About: "Word, Markdown",
			Inputs:  []flow.Port{{ID: "t", Title: "Chữ", Kinds: []flow.Kind{flow.Text, flow.Transcript}}, {ID: "b", Title: "Bảng", Kinds: []flow.Kind{flow.Table}, Optional: true}},
			Outputs: []flow.Output{{ID: "f", Title: "Tệp", Kind: flow.File}},
			Settings: []flow.Setting{
				{ID: "format", Title: "Dạng tệp", Control: flow.CtlSegmented, Default: "docx", Options: options("docx", "Word", "md", "Markdown")},
				{ID: "title", Title: "Tiêu đề", Control: flow.CtlPrompt, Portable: true, Max: num(200)},
				{ID: "times", Title: "Ghi giờ trước mỗi câu", Hint: "Chỉ dùng cho bản chép lời", Advanced: true, Control: flow.CtlToggle, Default: true},
			}}),
		Run: func(_ context.Context, c *flow.Call) (map[string]flow.Value, error) {
			text, title := strings.TrimSpace(c.In["t"].Text()), oneLine(filled(c, "title"))
			if s, ok := c.In["t"].Script(); ok && c.Settings.On("times") {
				var rows []string // each a paragraph, or Word would run them together
				for _, l := range s.Lines {
					rows = append(rows, "["+l.Clock()+"] "+l.Text)
				}
				text = strings.Join(rows, "\n\n")
			}
			if title != "" && !strings.HasPrefix(text, "# "+title) {
				text = "# " + title + "\n\n" + text
			}
			word := c.Settings.Text("format") == "docx"
			if g, ok := c.In["b"].Grid(); ok {
				bar := `\|`
				if word {
					bar = cellBar
				}
				head, rows := markdown(g, bar)
				if len(rows) == 0 {
					head = lang.T("Không có mục nào.")
				}
				text = strings.TrimSpace(text + "\n\n" + head + "\n" + strings.Join(rows, "\n"))
			}
			name := title
			if r := []rune(name); len(r) > 100 {
				name = string(r[:100])
			}
			if name == "" {
				name = lang.T("Tài liệu")
			}
			if !word {
				return saved(c, "f", name, ".md", []byte(text+"\n"))
			}
			b, err := parsers.NewDOCX(text)
			if err != nil {
				return nil, told(err)
			}
			return saved(c, "f", name, ".docx", b)
		},
	}
}

// filled writes out a text with variables.
func filled(c *flow.Call, setting string) string {
	var b strings.Builder
	for _, g := range c.Settings.Segments(setting) {
		switch s := ""; {
		case g.Var == "" && g.Field == "":
			b.WriteString(g.Text)
		default:
			if s = lookup(c, g, ""); s == "" {
				s = g.Empty
			}
			b.WriteString(s)
		}
	}
	return b.String()
}
