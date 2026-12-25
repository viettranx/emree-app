package api

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/zalando/go-keyring"

	"localai/internal/hardware"
	"localai/internal/llm"
	"localai/internal/llm/llmtest"
	"localai/internal/parsers"
)

func TestMain(m *testing.M) {
	if len(os.Args) == 3 && os.Args[1] == "worker" { // the test program plays the app that reads documents
		run := parsers.RunWorker
		if os.Args[2] == "hardware" {
			run = hardware.RunChild
		}
		if run(os.Stdin, os.Stdout) != nil {
			os.Exit(1)
		}
		return
	}
	keyring.MockInit() // never the real keychain
	os.Exit(m.Run())
}

func TestADocumentFromTheDialogToTheSavedFile(t *testing.T) {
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
	s := NewTranslateService(c)

	d.pick = filepath.Join(base, "thư.txt")
	if err := os.WriteFile(d.pick, []byte("Dear customer\n\nThank you for the order"), 0o600); err != nil {
		t.Fatal(err)
	}
	picked := s.PickDocument()
	if !picked.OK || picked.Data.Name != "thư.txt" {
		t.Fatalf("%+v", picked)
	}
	if r := s.StartDocument(t.Context(), d.pick, Languages{"en", "vi"}); r.OK || r.Error.Code != "file_gone" {
		t.Fatalf("the page could name a path: %+v", r)
	}
	run := s.StartDocument(t.Context(), picked.Data.Token, Languages{"en", "vi"})
	if !run.OK {
		t.Fatal(run.Error)
	}
	for end := time.Now().Add(10 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		if l := s.ListDocuments(t.Context()); l.OK && l.Data[0].State == "done" {
			break
		} else if time.Now().After(end) {
			t.Fatalf("%+v %+v", l.Data, l.Error)
		}
	}
	got := s.GetDocument(t.Context(), run.Data)
	if !got.OK || len(got.Data.Artifacts) != 2 {
		t.Fatalf("%+v", got)
	}
	d.pick = filepath.Join(base, "ra")
	if err := os.Mkdir(d.pick, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"thư.vi.txt", "thư.vi (2).txt"} { // never over an existing file
		if r := s.SaveResult(t.Context(), got.Data.Artifacts[0].ID); !r.OK || r.Data != want {
			t.Fatalf("%+v %+v", r, r.Error)
		}
	}
	if b, err := os.ReadFile(filepath.Join(d.pick, "thư.vi.txt")); err != nil || !strings.HasPrefix(string(b), "Đây là bản dịch của Dear customer") {
		t.Fatal(string(b), err)
	}
	if r := s.OpenResult(t.Context(), "../../x"); r.OK || d.opened != "" {
		t.Fatalf("%+v", r)
	}
	if r := s.Delete(t.Context(), run.Data); !r.OK {
		t.Fatal(r.Error)
	}
	if left, _ := filepath.Glob(filepath.Join(c.home, "runs", "*")); len(left) != 0 {
		t.Fatal("files of a deleted translation are left", left)
	}
}
