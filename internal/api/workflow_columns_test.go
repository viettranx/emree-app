package api

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"localai/internal/flow"
)

func TestTheColumnsOfAFileAreChosenBeforeARun(t *testing.T) {
	base := t.TempDir()
	d := &desktop{quit: make(chan struct{})}
	c := New(filepath.Join(base, "LocalAI"))
	c.System = d
	c.Open(t.Context())
	defer c.Close()
	s, r := NewWorkflowService(c), NewReportsService(c)
	const id = "debt-report"
	pick := func(node, name, text string) flow.FileRef {
		t.Helper()
		d.pick = filepath.Join(base, name)
		if err := os.WriteFile(d.pick, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		got := s.PickFiles(t.Context(), id, node)
		if !got.OK || len(got.Data) != 1 {
			t.Fatalf("%+v", got.Error)
		}
		return got.Data[0]
	}
	v := s.Get(t.Context(), id, 0)
	for _, f := range v.Data.Form {
		if want := map[string]int{"file": 0, "file2": 1}; f.Endings != nil && len(f.Endings) > 0 && (f.Report != "sum" || f.Table != want[f.Node]) {
			t.Errorf("%+v", f)
		}
	}
	owed := pick("file", "thu.csv", "Đối tác,Cột X,Hạn thanh toán\nLan,3000000,01/01/2090\nMinh,1000000,01/01/2090\n")
	due := pick("file2", "tra.csv", "Nhà cung cấp,Còn nợ,Hạn thanh toán\nKho A,700000,01/01/2090\n")

	if got := s.Columns(t.Context(), id, "sum", map[string]flow.FileRef{"file2": due}); !got.OK || got.Data != nil {
		t.Fatalf("without the first table there is nothing to ask: %+v %+v", got.Data, got.Error)
	}
	files := map[string]flow.FileRef{"file": owed, "file2": due}
	got := s.Columns(t.Context(), id, "sum", files)
	if !got.OK || len(got.Data.Tables) != 2 || len(got.Data.Missing) != 1 || got.Data.Rows != 2 || !got.Data.Tables[1].Ready || got.Data.Tables[1].File != "tra.csv" {
		t.Fatalf("%+v %+v", got.Data, got.Error)
	}
	fixed := r.Assign(t.Context(), got.Data.Session, "", map[string]string{"remaining": "Cột X"}, true)
	if !fixed.OK || !fixed.Data.Ready || fixed.Data.Tables[0].Said["remaining"] != "Cột X" {
		t.Fatalf("%+v %+v", fixed.Data, fixed.Error)
	}
	// The next file like this is known.
	if got = s.Columns(t.Context(), id, "sum", files); !got.OK || !got.Data.Ready {
		t.Fatalf("%+v %+v", got.Data, got.Error)
	}
	said := map[string]map[string]string{}
	for _, x := range got.Data.Tables {
		said[x.ID] = x.Said
	}
	form := map[string]json.RawMessage{}
	for k, x := range map[string]any{"file": owed, "file2": due, "sum": said} {
		form[k], _ = json.Marshal(x)
	}
	run := s.Start(t.Context(), id, flow.StartOptions{Form: form})
	if !run.OK || run.Data.Run == "" {
		t.Fatalf("%+v %+v", run.Data, run.Error)
	}
	for end := time.Now().Add(20 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		x := s.View(t.Context(), run.Data.Run)
		if x.Data.State == "done" { // without a model the page is made all the same
			break
		}
		if x.Data.State == "failed" || time.Now().After(end) {
			t.Fatalf("%+v", x.Data)
		}
	}
}
