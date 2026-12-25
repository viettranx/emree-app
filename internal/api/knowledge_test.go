package api

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"localai/internal/llm"
	"localai/internal/llm/llmtest"
)

func TestAsksADocumentThroughTheContract(t *testing.T) {
	base := t.TempDir()
	d := &desktop{}
	c := New(filepath.Join(base, "data"))
	c.System = d
	c.Models = &llmtest.Model{Size: 8192, Reply: func(llm.Request) (string, error) { return "Giao trước 17 giờ [1].", nil }}
	c.Open(t.Context())
	defer c.Close()
	s := NewKnowledgeService(c)
	if r := s.Create(t.Context(), " ", ""); r.OK || r.Error.Code != "knowledge_name" {
		t.Fatalf("%+v", r.Error)
	}
	set := s.Create(t.Context(), "Kho", "").Data
	if r := s.AddFiles(t.Context(), set.ID); !r.OK || r.Data != nil {
		t.Fatalf("cancelling gave %+v", r)
	}
	d.pick = filepath.Join(base, "quy trình.txt")
	if err := os.WriteFile(d.pick, []byte("Đơn trong nội thành giao trước 17 giờ."), 0o600); err != nil {
		t.Fatal(err)
	}
	if r := s.AddFiles(t.Context(), set.ID); !r.OK || len(r.Data.Sources) != 1 || r.Data.Sources[0].Pieces != 1 {
		t.Fatalf("%+v %+v", r.Data, r.Error)
	}
	if r := s.AddFiles(t.Context(), set.ID); !r.OK || !slices.Equal(r.Data.Known, []string{"quy trình.txt"}) {
		t.Fatalf("%+v %+v", r.Data, r.Error)
	}
	r := s.Ask(t.Context(), set.ID, "Giao noi thanh truoc may gio?")
	if !r.OK || !r.Data.Found || r.Data.Text != "Giao trước 17 giờ. [1]" && !strings.HasPrefix(r.Data.Text, "Giao trước 17 giờ") {
		t.Fatalf("%+v %+v", r.Data, r.Error)
	}
	if o := s.Open(t.Context(), r.Data.Sources[0].Source); !o.OK || d.opened != d.pick {
		t.Fatalf("%+v %q", o.Error, d.opened)
	}
	broken := filepath.Join(base, "hỏng.docx")
	if err := os.WriteFile(broken, []byte("not a zip"), 0o600); err != nil {
		t.Fatal(err)
	}
	d.pick = broken
	if r := s.AddFiles(t.Context(), set.ID); !r.OK || r.Data.Sources[0].Reason == "" {
		t.Fatalf("%+v %+v", r.Data, r.Error)
	}
	if !slices.Contains(d.events, "knowledge.adding") || !slices.Contains(d.events, "knowledge.changed") {
		t.Error(d.events)
	}
}
