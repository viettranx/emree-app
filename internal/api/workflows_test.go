package api

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"localai/internal/flow"
	"localai/internal/llm"
	"localai/internal/llm/llmtest"
)

func TestAWorkflowFromTheDialogToTheSavedFile(t *testing.T) {
	base := t.TempDir()
	d := &desktop{quit: make(chan struct{})}
	c := New(filepath.Join(base, "LocalAI"))
	c.System = d
	c.Models = &llmtest.Model{Size: 8192, Reply: func(r llm.Request) (string, error) {
		_, text, _ := strings.Cut(r.Messages[len(r.Messages)-1].Content, "TEXT:\n")
		return "Đây là bản dịch của " + text, nil
	}}
	c.Open(t.Context())
	defer c.Close()
	s := NewWorkflowService(c)
	list := s.List(t.Context())
	if !list.OK || len(list.Data) != 18 || list.Data[0].Group == "" || list.Data[0].Source != flow.BuiltIn {
		t.Fatalf("%+v %+v", list.Data, list.Error)
	}
	for _, i := range list.Data {
		v := s.Get(t.Context(), i.ID, 0)
		if !v.OK || len(v.Data.Problems) != 0 || len(v.Data.Form) == 0 || len(v.Data.Results) == 0 {
			t.Fatalf("%s %+v %+v", i.ID, v.Data, v.Error)
		}
	}
	const id = "translate-documents"
	d.pick = filepath.Join(base, "ảnh.png")
	if err := os.WriteFile(d.pick, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if r := s.PickFiles(t.Context(), id, "files"); r.OK || r.Error.Code != "file_kind" || !strings.Contains(r.Error.Message, "loại tệp") {
		t.Fatalf("%+v", r.Error)
	}
	if r := s.PickFiles(t.Context(), id, "to"); r.OK || r.Error.Code != "workflow_node_gone" {
		t.Fatalf("%+v", r.Error)
	}
	if r := s.Start(t.Context(), id, flow.StartOptions{}); !r.OK || r.Data.Run != "" || len(r.Data.Problems) != 1 || r.Data.Problems[0].Code != "form_missing" {
		t.Fatalf("%+v %+v", r.Data, r.Error)
	}
	d.pick = filepath.Join(base, "thư.txt")
	if err := os.WriteFile(d.pick, []byte("Dear customer\n\nThank you for the order"), 0o600); err != nil {
		t.Fatal(err)
	}
	picked := s.PickFiles(t.Context(), id, "files")
	if !picked.OK || len(picked.Data) != 1 || picked.Data[0].Name != "thư.txt" {
		t.Fatalf("%+v %+v", picked.Data, picked.Error)
	}
	if r := s.ForgetFile(t.Context(), picked.Data[0].ID); !r.OK {
		t.Fatal(r.Error)
	}
	raw, _ := json.Marshal(picked.Data)
	o := flow.StartOptions{Form: map[string]json.RawMessage{"files": raw}}
	if r := s.Start(t.Context(), id, o); !r.OK || len(r.Data.Problems) != 1 || r.Data.Problems[0].Code != "file_gone" {
		t.Fatalf("%+v %+v", r.Data, r.Error)
	}
	d.events = nil
	s.PickFiles(t.Context(), id, "files")
	if n := strings.Count(strings.Join(d.events, " "), "workflow.copying"); n != 2 {
		t.Error("the page was told about the copy", n, "times")
	}
	run := s.Start(t.Context(), id, o)
	if !run.OK || run.Data.Run == "" {
		t.Fatalf("%+v %+v", run.Data, run.Error)
	}
	for end := time.Now().Add(10 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		if v := s.View(t.Context(), run.Data.Run); v.OK && v.Data.State == "done" {
			break
		} else if time.Now().After(end) {
			t.Fatalf("%+v %+v", v.Data, v.Error)
		}
	}
	d.pick = filepath.Join(base, "ra")
	if err := os.Mkdir(d.pick, 0o755); err != nil {
		t.Fatal(err)
	}
	if r := s.SaveResult(t.Context(), run.Data.Run, "show", "", -1); !r.OK || len(r.Data) != 1 || r.Data[0] != "thư (vi).txt" {
		t.Fatalf("%+v %+v", r.Data, r.Error)
	}
	if b, err := os.ReadFile(filepath.Join(d.pick, "thư (vi).txt")); err != nil || !strings.HasPrefix(string(b), "Đây là bản dịch của Dear customer") {
		t.Fatal(string(b), err)
	}
	if r := s.SaveResult(t.Context(), run.Data.Run, "show", "", 5); r.OK || r.Error.Code != "workflow_result_gone" {
		t.Fatalf("%+v", r)
	}

	if r := s.Delete(t.Context(), id); r.OK || r.Error.Code != "workflow_built_in" {
		t.Fatalf("%+v", r)
	}
	name := s.Export(t.Context(), id)
	if !name.OK || name.Data != "Dịch nhiều tài liệu.workflow.json" {
		t.Fatalf("%+v %+v", name.Data, name.Error)
	}
	d.pick = filepath.Join(d.pick, name.Data)
	in := s.Import(t.Context())
	if !in.OK || in.Data.Source != flow.Imported || in.Data.Graph.ID == id || len(in.Data.Problems) != 0 {
		t.Fatalf("%+v %+v", in.Data, in.Error)
	}
	if r := s.Runs(t.Context(), in.Data.Graph.ID); !r.OK || len(r.Data) != 0 {
		t.Fatal("an import started something")
	}
	in.Data.Graph.Name = "Của tôi"
	if r := s.Save(t.Context(), *in.Data.Graph); !r.OK || r.Data.Graph.Rev != 2 {
		t.Fatalf("%+v", r.Error)
	}
	if r := s.Save(t.Context(), *in.Data.Graph); r.OK || r.Error.Code != "workflow_conflict" {
		t.Fatalf("%+v", r)
	}
	if err := os.WriteFile(d.pick, []byte(`{"format":99}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if r := s.Import(t.Context()); r.OK || r.Error.Code != "workflow_newer" {
		t.Fatalf("%+v", r)
	}
	if r := s.Copy(t.Context(), id, " Bản của tôi "); !r.OK || r.Data.Source != flow.Mine || r.Data.Graph.Name != "Bản của tôi" {
		t.Fatalf("%+v", r.Error)
	}
	// The file came from the app, so its copy can go back; what the graph says itself does not count.
	if r := s.Restore(t.Context(), in.Data.Graph.ID); !r.OK || r.Data.Base != id || r.Data.Source != flow.Imported || r.Data.Graph.Rev != 3 || r.Data.Graph.Name != "Của tôi" {
		t.Fatalf("%+v %+v", r.Data, r.Error)
	}
	if r := s.Restore(t.Context(), id); r.OK || r.Error.Code != "workflow_original" || !strings.Contains(r.Error.Message, "bản gốc") {
		t.Fatalf("%+v", r)
	}
	if err := os.WriteFile(d.pick, []byte(`{"format":1,"id":"x","rev":1,"name":"Lạ","nodes":[],"edges":[],"base":"https://example.com/x.json"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if r := s.Import(t.Context()); !r.OK || r.Data.Base != "" {
		t.Fatalf("%+v %+v", r.Data, r.Error)
	} else if r := s.Restore(t.Context(), r.Data.Graph.ID); r.OK || r.Error.Code != "workflow_no_origin" {
		t.Fatalf("%+v", r)
	}
	if r := s.Create(t.Context(), "Trống"); !r.OK || len(r.Data.Problems) != 1 || r.Data.Problems[0].Code != "empty" {
		t.Fatalf("%+v %+v", r.Data, r.Error)
	}
}

func TestARecordingWithoutASpeechEngine(t *testing.T) {
	d := &desktop{pick: filepath.Join(t.TempDir(), "hop.wav")}
	if err := os.WriteFile(d.pick, append([]byte("RIFF\x2c\x00\x00\x00WAVEfmt \x10\x00\x00\x00\x01\x00\x01\x00\x80\x3e\x00\x00\x00\x7d\x00\x00\x02\x00\x10\x00data\x40\x1f\x00\x00"), make([]byte, 8000)...), 0o600); err != nil {
		t.Fatal(err)
	}
	c := New(filepath.Join(t.TempDir(), "LocalAI"))
	c.System, c.Models = d, &llmtest.Model{Size: 8192}
	c.Open(t.Context())
	defer c.Close()
	s := NewWorkflowService(c)
	f := s.PickFiles(t.Context(), "meeting-minutes", "media")
	if !f.OK {
		t.Fatal(f.Error)
	}
	raw, _ := json.Marshal(f.Data[0])
	run := s.Start(t.Context(), "meeting-minutes", flow.StartOptions{Form: map[string]json.RawMessage{"media": raw}})
	if !run.OK || run.Data.Run == "" {
		t.Fatalf("%+v %+v", run.Data, run.Error)
	}
	for end := time.Now().Add(10 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		v := s.View(t.Context(), run.Data.Run)
		if v.OK && v.Data.State == "failed" {
			if v.Data.Code != "no_engine" || v.Data.Message == "" {
				t.Fatalf("%+v", v.Data)
			}
			break
		} else if time.Now().After(end) {
			t.Fatalf("%+v %+v", v.Data, v.Error)
		}
	}
}
