package nodes

import (
	"bytes"
	"context"
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"time"

	"localai/internal/clock"
	"localai/internal/flow"
	"localai/internal/lang"
	"localai/internal/report"
)

// Reports returns the nodes that make a report from a template: one computes it, the other writes the page. A model may add a few sentences in between.
// Own may be nil: then only the templates of the app can be chosen.
func Reports(own OwnReports) []flow.Definition {
	return []flow.Definition{reportData(own), reportWrite()}
}

// OwnReports are the report templates of the person.
type OwnReports interface {
	TemplateOptions() []flow.Option
	// TemplateBody is a template as report.Decode reads it, or empty when there is none.
	TemplateBody(id string) string
}

// ReportTemplate is the id of the setting that says which template report.data uses.
const ReportTemplate = "template"

// templateOf finds the template: the one of the person as it was when the call began, or one of the app.
func templateOf(id, body string) (report.Template, bool) {
	if body == "" {
		return report.Find(id)
	}
	t, err := report.Decode([]byte(body))
	return t, err == nil
}

// reportInput is what goes from the first node to the second.
type reportInput struct {
	Template string                   `json:"template"`
	Body     string                   `json:"body,omitempty"` // of a template of the person: it may be changed or gone when the page is written
	Head     report.Head              `json:"head"`
	Tables   map[string]report.Source `json:"tables"`
	Compare  string                   `json:"compare,omitempty"`
	Period   report.Period            `json:"period,omitzero"`
	Today    string                   `json:"today,omitempty"` // of the first node, so that both compute the same numbers
}

func (in reportInput) of(rows int, fields map[string]any) report.Input {
	return report.Input{Head: in.Head, Tables: in.Tables, Fields: fields, Compare: in.Compare, Period: in.Period, Today: in.Today, Rows: rows}
}

// periodOf reads which part of the tables the report is about. What is left as it is comes from the template.
func periodOf(s flow.Settings) (p report.Period, err error) {
	if p.Preset = s.Text("period"); p.Preset == "auto" {
		p.Preset = ""
	}
	if p.Compare = s.Text("versus"); p.Compare == "auto" {
		p.Compare = ""
	}
	if p.Preset != "custom" {
		return p, nil
	}
	for id, day := range map[string]*string{"from": &p.From, "to": &p.To} {
		if text := strings.TrimSpace(s.Text(id)); text != "" || id == "from" {
			d, ok := date(text, false)
			if !ok {
				return p, bad(id)
			}
			*day = d
		}
	}
	if p.To != "" && p.To < p.From {
		return p, bad("to")
	}
	return p, nil
}

func reportData(own OwnReports) flow.Definition {
	var kinds []string
	for _, t := range report.Originals() { // the registry translates the manifest when it gives it out
		kinds = append(kinds, t.ID, t.Name)
	}
	periods := []string{"auto", "Theo mẫu"}
	for _, p := range report.Presets() {
		periods = append(periods, p.ID, p.Name)
	}
	template := flow.Setting{ID: ReportTemplate, Title: "Mẫu báo cáo", Control: flow.CtlSelect, Default: kinds[0], Options: options(kinds...)}
	if own != nil {
		template.More, template.Body = own.TemplateOptions, own.TemplateBody
	}
	return flow.Definition{
		Manifest: docNode(flow.Manifest{Type: "report.data", Icon: "sigma", Title: "Tính số liệu báo cáo", About: "Cộng số theo mẫu có sẵn hoặc mẫu của bạn", Words: []string{"dashboard", "báo cáo", "doanh thu", "công nợ"}, Can: flow.Can{Columns: true},
			Inputs:  []flow.Port{{ID: "b", Title: "Bảng chính", Kinds: []flow.Kind{flow.Table}, Optional: true}, {ID: "b2", Title: "Bảng thứ hai", Kinds: []flow.Kind{flow.Table}, Optional: true}},
			Outputs: []flow.Output{{ID: "d", Title: "Số liệu báo cáo", Kind: flow.JSON}, {ID: "t", Title: "Số liệu dạng chữ", Kind: flow.Text}},
			Settings: append([]flow.Setting{
				template,
				{ID: "title", Title: "Tiêu đề", Hint: "Để trống thì lấy tiêu đề của mẫu", Control: flow.CtlPrompt, Portable: true, Max: num(200)},
				{ID: "organisation", Title: "Tên công ty", Control: flow.CtlText, Portable: true, Max: num(200)},
				{ID: "by", Title: "Người lập", Control: flow.CtlText, Portable: true, Max: num(200)},
				{ID: "columns", Title: "Ý nghĩa của từng cột", Hint: "App tự nhận cột theo tên. Chỉ cần ghi cột nhận sai, ví dụ: Tiền hàng = Doanh thu", Control: flow.CtlPairs, Portable: true, Max: num(30)},
			}, advanced(
				flow.Setting{ID: "period", Title: "Kỳ báo cáo", Hint: "Theo mẫu: báo cáo kinh doanh và thu chi lấy tháng gần nhất có dữ liệu. Có bảng kỳ trước thì lấy cả bảng chính", Control: flow.CtlSelect, Default: "auto", Portable: true, Options: options(periods...)},
				flow.Setting{ID: "from", Title: "Từ ngày", Hint: "Chỉ dùng khi chọn “Từ ngày đến ngày”. Ví dụ: 01/12/2026", Control: flow.CtlText, Portable: true, Max: num(10)},
				flow.Setting{ID: "to", Title: "Đến ngày", Hint: "Để trống thì đến ngày cuối có dữ liệu", Control: flow.CtlText, Portable: true, Max: num(10)},
				flow.Setting{ID: "versus", Title: "So với", Control: flow.CtlSelect, Default: "auto", Portable: true, Options: options("auto", "Theo mẫu", "before", "Kỳ liền trước", "year", "Cùng kỳ năm trước", report.ComparePlan, "Kế hoạch", "none", "Không so")},
				flow.Setting{ID: "compare", Title: "Tên kỳ trước", Hint: "Ví dụ: tháng 11/2026", Control: flow.CtlText, Portable: true, Max: num(100)},
			)...)}),
		Run: func(_ context.Context, c *flow.Call) (map[string]flow.Value, error) {
			s := c.Settings
			body := s.Text(ReportTemplate + "_body")
			t, ok := templateOf(s.Text(ReportTemplate), body)
			if !ok {
				return nil, bad("template")
			}
			period, err := periodOf(s)
			if err != nil {
				return nil, err
			}
			in := reportInput{Template: t.ID, Body: body, Compare: oneLine(s.Text("compare")), Period: period, Today: clock.Now().Format(time.DateOnly), Tables: map[string]report.Source{},
				Head: report.Head{Title: oneLine(filled(c, "title")), Organisation: oneLine(s.Text("organisation")), PreparedBy: oneLine(s.Text("by"))}}
			chosen := map[string]map[string]string{} // by table: role to column as the person chose beside the files, or nothing for a column that is not to be used
			if !none(c.Form) && json.Unmarshal(c.Form, &chosen) != nil {
				return nil, bad("columns")
			}
			for i, port := range reportPorts {
				g, ok := c.In[port].Grid()
				if !ok || i >= len(t.Tables) {
					continue
				}
				spec := t.Tables[i]
				if spec.ID == report.Earlier { // it has the columns of the first table
					spec.Roles, spec.Main, spec.Words = t.Tables[0].Roles, t.Tables[0].Main, t.Tables[0].Words
				}
				own := Said(spec, g, s.Pairs("columns"))
				if spec.ID == report.Earlier { // two periods are only compared by the same columns
					for role, column := range in.Tables[t.Tables[0].ID].Roles {
						if own[role] == "" && slices.Contains(g.Columns, column) {
							own[role] = column
						}
					}
				}
				src, err := sourceOf(spec, g, own, chosen[spec.ID])
				if err != nil {
					return nil, err
				}
				in.Tables[spec.ID] = src
			}
			raw, err := json.Marshal(in)
			if err != nil {
				return nil, err
			}
			d, ok := flow.NewValue(flow.JSON, raw)
			if !ok {
				return nil, flow.Fail("unexpected")
			}
			words := report.Words(report.Build(t, in.of(0, nil)))
			return map[string]flow.Value{"d": d, "t": flow.TextValue(words)}, nil
		},
	}
}

// reportPorts are the tables of report.data, in the order of the tables of a template.
var reportPorts = []string{"b", "b2"}

// ReportFile is a node with a chosen file whose table goes straight into a report.
type ReportFile struct {
	File, Read, Report string // nodes
	Table              int    // of the template
}

// ReportFiles finds them. With other nodes in between the columns may be others, so those are left out.
func ReportFiles(w *flow.Workflow) (out []ReportFile) {
	kind := func(id string) string {
		i := slices.IndexFunc(w.Nodes, func(n flow.Node) bool { return n.ID == id && n.Disabled == "" })
		if i < 0 {
			return ""
		}
		name, _, _ := strings.Cut(w.Nodes[i].Type, "@")
		return name
	}
	for _, e := range w.Edges {
		at := slices.Index(reportPorts, e.In)
		if at < 0 || kind(e.To) != "report.data" || kind(e.From) != "table.read" {
			continue
		}
		for _, f := range w.Edges {
			if f.To == e.From && kind(f.From) == "in.file" {
				out = append(out, ReportFile{f.From, e.From, e.To, at})
			}
		}
	}
	return out
}

// Said reads what stands in the setting for the columns: role to column. A pair that does not fit may be for the other table.
func Said(spec report.TableSpec, g flow.Grid, pairs []flow.Pair) map[string]string {
	own := map[string]string{}
	for _, p := range pairs {
		if at, err := places(g, p.From); err == nil {
			if role, known := spec.Role(p.To); known {
				own[role] = g.Columns[at[0]]
			}
		}
	}
	return own
}

// sourceOf finds out what the columns mean: first what was chosen beside the file, then what the settings say, the rest by their names and cells.
func sourceOf(spec report.TableSpec, g flow.Grid, own, chosen map[string]string) (report.Source, error) {
	for _, column := range chosen { // a column means one thing
		maps.DeleteFunc(own, func(_, c string) bool { return c == column })
	}
	maps.Copy(own, chosen)
	table := report.Table{Columns: g.Columns, Rows: g.Rows}
	found := spec.Assign(table, report.Choices{Said: own})
	found.Drop(own)
	if lacks := spec.Lacks(found.Roles); len(lacks) > 0 {
		names := strings.Join(g.Columns, ", ")
		if r := []rune(names); len(r) > 300 {
			names = string(r[:300]) + "…"
		}
		return report.Source{}, flow.Fail("report_column", "role", strings.Join(lacks, lang.T("» hoặc «")), "first", lacks[0], "columns", names)
	}
	return report.Source{Table: table, Roles: found.Roles, Notices: found.Notices}, nil
}

func reportWrite() flow.Definition {
	return flow.Definition{
		Manifest: docNode(flow.Manifest{Type: "report.write", Icon: "file-chart-column", Title: "Viết báo cáo HTML", About: "Trang báo cáo có biểu đồ, mở bằng trình duyệt", Words: []string{"dashboard", "web", "biểu đồ"},
			Inputs: []flow.Port{{ID: "d", Title: "Số liệu báo cáo", Kinds: []flow.Kind{flow.JSON}},
				{ID: "w", Title: "Phần chữ do mô hình viết", Kinds: []flow.Kind{flow.JSON}, Optional: true}, {ID: "s", Title: "Đoạn tóm tắt", Kinds: []flow.Kind{flow.Text}, Optional: true}},
			Outputs: []flow.Output{{ID: "f", Title: "Tệp HTML", Kind: flow.File}},
			Settings: advanced(
				flow.Setting{ID: "footer", Title: "Dòng cuối trang", Control: flow.CtlText, Max: num(200)},
				flow.Setting{ID: "rows", Title: "Số dòng tối đa của một bảng", Control: flow.CtlNumber, Default: 100, Min: num(1), Max: num(2000), Whole: true},
			)}),
		Run: func(_ context.Context, c *flow.Call) (map[string]flow.Value, error) {
			var in reportInput
			if c.In["d"].Into(&in) != nil {
				return nil, flow.Fail("report_data")
			}
			t, ok := templateOf(in.Template, in.Body)
			if !ok {
				return nil, flow.Fail("report_data")
			}
			if in.Today == "" { // figures that were kept from before they had a day
				in.Today = clock.Now().Format(time.DateOnly)
			}
			fields := map[string]any{}
			_ = c.In["w"].Into(&fields) // without it, or with a list, the report has only what was computed
			if fields == nil {
				fields = map[string]any{}
			}
			if s := strings.TrimSpace(c.In["s"].Text()); s != "" {
				for _, id := range []string{"summary", "remark"} {
					if slices.ContainsFunc(t.Fields, func(f report.Field) bool { return f.ID == id }) {
						fields[id] = s
						break
					}
				}
			}
			rows := int(c.Settings.Number("rows"))
			r := report.Build(t, in.of(rows, fields))
			var b bytes.Buffer
			if err := report.Render(&b, r, report.Options{Accent: t.Accent, Footer: c.Settings.Text("footer"), Rows: rows}); err != nil {
				return nil, err
			}
			name := r.Head.Title
			if x := []rune(name); len(x) > 100 {
				name = string(x[:100])
			}
			return saved(c, "f", name, ".html", b.Bytes())
		},
	}
}
