package nodes

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"localai/internal/flow"
	"localai/internal/parsers"
	"localai/internal/report"
)

type fakeSheets struct {
	fakeReader
	list []parsers.Sheet
}

func (f fakeSheets) Sheets(context.Context, []byte) ([]parsers.Sheet, error) { return f.list, nil }

func TestReadTablesSkipsTitlesAndEmptySheets(t *testing.T) {
	row := func(n int, cells ...any) parsers.SheetRow { return parsers.SheetRow{Number: n, Cells: cells} }
	got, err := ReadTables(t.Context(), fakeSheets{list: []parsers.Sheet{
		{Name: "Bìa"},
		{Name: "Đơn", Rows: []parsers.SheetRow{row(1, "CỬA HÀNG MẪU"), row(3, "Ngày", "Khách", "Tiền"), row(4, "01/12/2026", "An", "1.200.000"), row(5, "02/12/2026", "Bình", "300.000")}},
	}}, "a.xlsx", nil)
	if err != nil || len(got) != 1 || got[0].Name != "Đơn" || !slices.Equal(got[0].Columns, []string{"Ngày", "Khách", "Tiền"}) || len(got[0].Rows) != 2 {
		t.Fatalf("%+v %v", got, err)
	}
	if got[0].Rows[0][2] != 1200000.0 || got[0].Rows[0][0] != "2026-12-01" {
		t.Errorf("%#v", got[0].Rows[0])
	}
	if _, err := ReadTables(t.Context(), fakeSheets{}, "a.pdf", nil); err == nil {
		t.Error("a PDF is not a table")
	}
}

type ownReports map[string]string

func (o ownReports) TemplateOptions() []flow.Option {
	return []flow.Option{{ID: "own-1", Title: "Của tôi"}}
}
func (o ownReports) TemplateBody(id string) string { return o[id] }

func TestReportOfAnOwnTemplate(t *testing.T) {
	x, _ := report.Find("kinh-doanh")
	x.ID, x.Name, x.Base, x.Title = "own-1", "Của tôi", "kinh-doanh", "Bán hàng của tôi"
	raw, err := report.Encode(x)
	if err != nil {
		t.Fatal(err)
	}
	if got, ok := templateOf("own-1", string(raw)); !ok || got.Title != x.Title {
		t.Error("the content that came with the call is what counts")
	}
	if _, ok := templateOf("own-1", ""); ok {
		t.Error("a template that is gone was found")
	}
	if _, ok := templateOf("own-1", `{"format":1,"x":2}`); ok {
		t.Error("a broken template was taken")
	}
	// A run takes the template as it is then: another content is another result, also with the same table.
	own := ownReports{"own-1": string(raw)}
	all, _ := allNodes(func(_, _ string, _ bool) string { return "{}" })
	b := readyBench(t, slices.Concat(Reports(own), all[2:])...)
	list, _ := Ready()
	w := list[slices.IndexFunc(list, func(w *flow.Workflow) bool { return w.ID == "sales-report" })]
	for i, n := range w.Nodes {
		if n.Type == "report.data@1" {
			w.Nodes[i].Params[ReportTemplate] = json.RawMessage(`"own-1"`)
			delete(w.Nodes[i].Params, "title")
		}
	}
	made, err := b.Create(t.Context(), w, flow.Mine)
	if err != nil {
		t.Fatal(err)
	}
	form := `{"file":` + b.file("ban.csv", []byte("Ngày,Người bán,Tiền hàng\n01/12/2026,An,1000000\n")) + `}`
	page := func() string {
		run := b.runs(made.ID, form)
		b.until(run, "done")
		_, f := b.made(run, "show")
		return string(f)
	}
	has(t, page(), "Bán hàng của tôi", "1 triệu")
	own["own-1"] = strings.Replace(own["own-1"], x.Title, "Tên mới", 1)
	has(t, page(), "Tên mới")

	reg, err := flow.NewRegistry(Reports(ownReports{"own-1": string(raw)})...)
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range reg.Manifests() {
		for _, s := range m.Settings {
			if s.ID == ReportTemplate && (len(s.Options) != len(report.Templates())+1 || s.Options[len(s.Options)-1].Title != "Của tôi") {
				t.Errorf("%+v", s.Options)
			}
		}
	}
}

func TestAnyTableInAWorkflow(t *testing.T) {
	x, _ := report.ExampleOf("bang-bat-ky", "2026-12-24")
	in := map[string]flow.Value{}
	for _, table := range x.Tables {
		in["b"], _ = flow.TableValue(flow.Grid{Columns: table.Columns, Rows: table.Rows})
	}
	out, code := direct(t, reportData(nil), `{"template":"bang-bat-ky"}`, in)
	if code != "" || len(out["t"].Text()) < 200 {
		t.Fatal(code, out["t"].Text())
	}
}
