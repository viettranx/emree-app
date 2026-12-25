package api

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"localai/internal/files"
)

func start(t *testing.T) (*Core, *desktop, string) {
	t.Helper()
	base := t.TempDir()
	d := &desktop{login: true, quit: make(chan struct{})}
	c := New(filepath.Join(base, "LocalAI"))
	c.System = d
	c.Open(t.Context())
	t.Cleanup(c.Close)
	if p := c.problem(); p != nil {
		t.Fatal(p)
	}
	return c, d, base
}

func TestDeleteAllDataLeavesNothingAndQuits(t *testing.T) {
	c, d, base := start(t)
	work := filepath.Join(base, "work")
	if err := errors.Join(os.Mkdir(work, 0o755), os.WriteFile(filepath.Join(work, "a.txt"), nil, 0o600)); err != nil {
		t.Fatal(err)
	}
	d.pick = work
	if r := NewFilesService(c).PickAndGrantFolder(t.Context(), files.ReadWrite); !r.OK {
		t.Fatal(r.Error)
	}
	p := NewPrivacyService(c)
	if r := p.GetDataSizes(); !r.OK || r.Data.Database == 0 || r.Data.Total != r.Data.Database+r.Data.Logs {
		t.Fatalf("%+v", r)
	}
	if r := p.CreateSupportFile(t.Context()); !r.OK {
		t.Fatal(r.Error)
	}
	r := p.DeleteAllData()
	if !r.OK || !r.Data.Quitting || len(r.Data.Failed)+len(r.Data.Kept) != 0 || d.login {
		t.Fatalf("%+v %+v", r, r.Error)
	}
	select {
	case <-d.quit:
	case <-time.After(10 * time.Second):
		t.Fatal("the app did not quit")
	}
	if r := p.GetDataSizes(); r.OK || r.Error.Code != "data_deleted" {
		t.Fatalf("%+v", r)
	}
	c.Close()
	if _, err := os.Lstat(c.home); !errors.Is(err, os.ErrNotExist) {
		t.Error("the data folder came back")
	}
	if _, err := os.Lstat(filepath.Join(work, "a.txt")); err != nil {
		t.Error("a file in an allowed folder is gone")
	}
}

func TestDeleteRefusedChangesNothing(t *testing.T) {
	c, d, _ := start(t)
	if _, err := c.store.DB.Exec(`DROP TABLE artifact`); err != nil { // no longer looks like our database
		t.Fatal(err)
	}
	if r := NewPrivacyService(c).DeleteAllData(); r.OK || r.Error.Code != "data_not_ours" || !d.login {
		t.Fatalf("%+v", r)
	}
	if r := NewSettingsService(c).Set(t.Context(), "ui.theme", "dark"); !r.OK {
		t.Fatal("the app stopped working:", r.Error)
	}
}

func TestQuitWorksWhenTheDataCannotBeOpened(t *testing.T) {
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	c := New(file)
	c.Open(t.Context())
	defer c.Close()
	d := &desktop{quit: make(chan struct{})}
	c.System = d
	if c.problem() == nil {
		t.Fatal("the data was opened")
	}
	if r := NewSystemService(c).Quit(); !r.OK {
		t.Fatal(r.Error)
	}
	select {
	case <-d.quit:
		t.Fatal("the app ended before the page got the answer")
	default:
	}
	select {
	case <-d.quit:
	case <-time.After(10 * time.Second):
		t.Fatal("the app did not quit")
	}
}

func TestChatWithoutAModelSaysSo(t *testing.T) {
	c, _, _ := start(t)
	s := NewChatService(c)
	at := s.SendMessage(t.Context(), "", "assistant", "Xin chào", false, false, nil)
	if !at.OK {
		t.Fatal(at.Error)
	}
	for range 200 {
		if m := s.GetMessages(t.Context(), at.Data.Session); m.OK && len(m.Data) == 2 && m.Data[1].State == "failed" {
			if m.Data[1].Code != "no_engine" {
				t.Fatalf("%+v", m.Data[1])
			}
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("no answer")
}

func TestAFileForTheChatNeedsTheDialog(t *testing.T) {
	c, d, base := start(t)
	s := NewChatService(c)
	d.pick = filepath.Join(base, "ghi chú.txt")
	if err := os.WriteFile(d.pick, []byte("Hẹn khách lúc 9 giờ"), 0o600); err != nil {
		t.Fatal(err)
	}
	a := s.PickFile(t.Context())
	if !a.OK || a.Data.Name != "ghi chú.txt" {
		t.Fatalf("%+v %+v", a, a.Error)
	}
	if r := s.SendMessage(t.Context(), "", "assistant", "Đọc [[file:1]]", false, false, []string{d.pick}); r.OK || r.Error.Code != "file_gone" {
		t.Fatalf("a path was taken for a file: %+v", r)
	}
	r := s.SendMessage(t.Context(), "", "assistant", "Đọc [[file:1]]", false, false, []string{a.Data.Token})
	if !r.OK {
		t.Fatal(r.Error)
	}
	if m := s.GetMessages(t.Context(), r.Data.Session); !m.OK || len(m.Data[0].Files) != 1 {
		t.Fatalf("%+v", m)
	}
	if len(c.waiting) != 0 {
		t.Error("the file was kept after sending")
	}
}
