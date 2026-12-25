package api

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"localai/internal/flow"
	"localai/internal/llm/llmtest"
	"localai/internal/report"
	"localai/internal/reports"
)

// heard keeps the last event with its data, as the page gets it.
type heard struct {
	desktop
	name string
	data any
}

func (h *heard) Emit(name string, data any) { h.name, h.data = name, data }

func TestReportsThroughTheContract(t *testing.T) {
	base := t.TempDir()
	d := &heard{desktop: desktop{quit: make(chan struct{})}}
	c := New(filepath.Join(base, "LocalAI"))
	c.System, c.Models = d, &llmtest.Model{Size: 8192}
	c.Open(t.Context())
	defer c.Close()
	s := NewReportsService(c)
	write := func(name, text string) string {
		p := filepath.Join(base, name)
		if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}

	if r := s.Pick(t.Context(), "kinh-doanh"); !r.OK || r.Data != nil {
		t.Errorf("a cancelled dialog gives nothing: %+v", r)
	}
	table := write("bán hàng.csv", "CỬA HÀNG MẪU,,\nNgày,Mã đơn,Thành tiền\n01/12/2026,A1,100000\n02/12/2026,A2,250000\n")
	d.pick = table
	o := s.Pick(t.Context(), "kinh-doanh")
	if !o.OK || !o.Data.Ready || o.Data.File != "bán hàng.csv" {
		t.Fatalf("%+v %+v", o.Data, o.Error)
	}
	q := reports.Query{Detail: true}
	p := s.View(t.Context(), o.Data.Session, q)
	if !p.OK || !strings.Contains(p.Data.HTML, "350.000") {
		t.Fatalf("%+v", p.Error)
	}

	d.pick = filepath.Join(base, "ra")
	if err := os.Mkdir(d.pick, 0o755); err != nil {
		t.Fatal(err)
	}
	saved := s.Save(t.Context(), o.Data.Session, q)
	if !saved.OK {
		t.Fatal(saved.Error)
	}
	if b, err := os.ReadFile(filepath.Join(d.pick, saved.Data)); err != nil || !strings.Contains(string(b), "350.000") {
		t.Error("the saved page", err)
	}
	if again := s.Save(t.Context(), o.Data.Session, q); !again.OK || again.Data == saved.Data {
		t.Error("an older file was written over", again.Data)
	}

	if r := s.Take(t.Context(), "kinh-doanh", table); r.OK || r.Error.Code != "file_gone" {
		t.Errorf("a path of the page was opened: %+v", r)
	}
	c.Dropped("report", []string{table})
	drop := d.data.(map[string]any)["files"].([]DroppedFile)[0]
	if d.name != "file.dropped" || drop.Name != "bán hàng.csv" || strings.Contains(drop.Token, base) {
		t.Fatalf("%s %v", d.name, d.data)
	}
	if r := s.Take(t.Context(), "kinh-doanh", drop.Token); !r.OK || !r.Data.Ready {
		t.Errorf("%+v", r.Error)
	}
	if r := s.Take(t.Context(), "kinh-doanh", drop.Token); r.OK {
		t.Error("a token works once")
	}
	c.Dropped("report", []string{write("ảnh.png", "x")})
	drop = d.data.(map[string]any)["files"].([]DroppedFile)[0]
	if r := s.Take(t.Context(), "kinh-doanh", drop.Token); r.OK || r.Error.Code != "report_format" {
		t.Errorf("%+v", r)
	}

	d.pick = write("la.report.json", `{"format":1,"script":"x"}`)
	if r := s.Import(t.Context()); r.OK || r.Error.Code != "report_file" {
		t.Errorf("%+v", r)
	}
	if l := s.Templates(t.Context()); !l.OK || len(l.Data.Mine) != 0 {
		t.Error("a refused file was kept")
	}
	draft := s.Draft(t.Context(), "kinh-doanh", o.Data.Session)
	if r := s.Change(draft.Data.ID, report.Change{Op: "run", Value: "x"}); r.OK || r.Error.Code != "report_change" || r.Error.Message == "" {
		t.Errorf("%+v", r)
	}
	if r := s.Close(o.Data.Session); !r.OK {
		t.Error(r.Error)
	}
	if r := s.View(t.Context(), o.Data.Session, q); r.OK || r.Error.Code != "report_closed" {
		t.Errorf("%+v", r)
	}
}

func TestAWorkflowCarriesItsReportTemplate(t *testing.T) {
	base := t.TempDir()
	d := &desktop{quit: make(chan struct{})}
	c := New(filepath.Join(base, "LocalAI"))
	c.System, c.Models = d, &llmtest.Model{Size: 8192}
	c.Open(t.Context())
	defer c.Close()
	s, w := NewReportsService(c), NewWorkflowService(c)
	own := s.Copy(t.Context(), "kinh-doanh").Data
	s.Rename(t.Context(), own.ID, "Của riêng tôi")

	shown := false
	for _, m := range w.ListNodes().Data {
		for _, x := range m.Settings {
			for _, o := range x.Options {
				shown = shown || m.Type == "report.data" && o == flow.Option{ID: own.ID, Title: "Của riêng tôi"}
			}
		}
	}
	if !shown {
		t.Error("the node does not offer the template")
	}
	ready := w.Get(t.Context(), "sales-report", 0)
	if !ready.OK {
		t.Fatal(ready.Error)
	}
	g := ready.Data.Graph
	reportNodes(g, func(string) string { return own.ID })
	made, err := c.flows.Create(t.Context(), g, flow.Mine)
	if err != nil {
		t.Fatal(err)
	}
	d.pick = base
	name := w.Export(t.Context(), made.ID)
	if !name.OK {
		t.Fatal(name.Error)
	}
	d.pick = filepath.Join(base, name.Data)
	file, _ := os.ReadFile(d.pick)
	if !strings.Contains(string(file), carriedTemplates) || !strings.Contains(string(file), "Của riêng tôi") {
		t.Fatal("the file does not carry the template")
	}
	if r := s.Delete(t.Context(), own.ID); !r.OK {
		t.Fatal(r.Error)
	}
	in := w.Import(t.Context())
	if !in.OK || len(in.Data.Problems) != 0 {
		t.Fatalf("%+v %+v", in.Data, in.Error)
	}
	mine := s.Templates(t.Context()).Data.Mine
	used := ""
	reportNodes(in.Data.Graph, func(id string) string { used = id; return id })
	if len(mine) != 1 || mine[0].Name != "Của riêng tôi" || used != mine[0].ID || used == own.ID || in.Data.Graph.Extra[carriedTemplates] != nil {
		t.Errorf("%+v %q", mine, used)
	}

	var bad map[string]any
	_ = json.Unmarshal(file, &bad)
	bad[carriedTemplates].(map[string]any)[own.ID].(map[string]any)["onload"] = "x"
	raw, _ := json.Marshal(bad)
	if err := os.WriteFile(d.pick, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	before := len(w.List(t.Context()).Data)
	if r := w.Import(t.Context()); r.OK || r.Error.Code != "report_file" {
		t.Errorf("%+v", r)
	}
	if len(w.List(t.Context()).Data) != before || len(s.Templates(t.Context()).Data.Mine) != 1 {
		t.Error("something of a refused file was kept")
	}
}
