package api

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"localai/internal/files"
	"localai/internal/storage"
)

type desktop struct {
	pick   string
	opened string
	events []string
	login  bool // the login entry exists
	quit   chan struct{}
}

func (d *desktop) PickFolder(string) (string, error)               { return d.pick, nil }
func (d *desktop) PickFile(string, string, string) (string, error) { return d.pick, nil }
func (d *desktop) PickFiles(string, string, string) ([]string, error) {
	if d.pick == "" {
		return nil, nil
	}
	return []string{d.pick}, nil
}
func (d *desktop) OpenFile(path string) error         { d.opened = path; return nil }
func (d *desktop) OpenPage(url string) error          { d.opened = url; return nil }
func (d *desktop) StartsAtLogin() (bool, error)       { return d.login, nil }
func (d *desktop) Quit()                              { close(d.quit) }
func (d *desktop) Swap(context.Context, string) error { return nil }
func (d *desktop) SetStartAtLogin(on bool) error {
	if on {
		return errors.New("not here")
	}
	d.login = false
	return nil
}
func (d *desktop) Emit(name string, _ any) { d.events = append(d.events, name) }

func TestGrantAndSettingsThroughTheContract(t *testing.T) {
	base := t.TempDir()
	d := &desktop{}
	c := New(filepath.Join(base, "data"))
	c.System = d
	c.Open(t.Context())
	defer c.Close()
	fs := NewFilesService(c)
	if r := fs.PickAndGrantFolder(t.Context(), files.ReadWrite); !r.OK || r.Data {
		t.Fatalf("cancelling gave %+v", r)
	}
	d.pick = filepath.Join(base, "Hợp đồng")
	if err := os.Mkdir(d.pick, 0o755); err != nil {
		t.Fatal(err)
	}
	if r := fs.PickAndGrantFolder(t.Context(), files.ReadWrite); !r.OK || !r.Data {
		t.Fatalf("%+v", r.Error)
	}
	list := fs.CheckGrants(t.Context())
	if !list.OK || len(list.Data) != 1 || list.Data[0].Name != "Hợp đồng" {
		t.Fatalf("%+v", list)
	}
	if r := fs.RevokeGrant(t.Context(), list.Data[0].ID); !r.OK {
		t.Fatal(r.Error)
	}
	if r := fs.RevokeGrant(t.Context(), list.Data[0].ID); r.OK || r.Error.Code != "folder_not_allowed" {
		t.Fatalf("%+v", r)
	}
	if r := NewSettingsService(c).Set(t.Context(), "ui.theme", "dark"); !r.OK || len(d.events) != 1 {
		t.Fatal(r.Error, d.events)
	}
	if r := NewSettingsService(c).Set(t.Context(), "ui.theme", 3); r.OK || r.Error.Code != "setting_invalid" {
		t.Fatalf("%+v", r)
	}
	if r := NewSystemService(c).SetStartAtLogin(true); r.OK || r.Error.Message == "" {
		t.Fatalf("%+v", r)
	}
}

func TestBrokenDataIsReportedNotHidden(t *testing.T) {
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	c := New(file)
	c.Open(t.Context())
	defer c.Close()
	if i := NewSystemService(c).GetAppInfo(); !i.OK || i.Data.Problem == nil {
		t.Fatalf("%+v", i)
	}
	if r := NewSettingsService(c).GetAll(); r.OK || r.Error.Code != "not_ready" {
		t.Fatalf("%+v", r)
	}
	if f := failure(storage.ErrNewerSchema); f.Code != "data_newer" {
		t.Fatal(f)
	}
}

func TestLargeEventIsRefused(t *testing.T) {
	if checkEvent("x", strings.Repeat("a", maxEvent)) == nil || checkEvent("x", "a") != nil {
		t.Fatal("the limit does not work")
	}
}

func TestPlace(t *testing.T) {
	if filepath.Separator != '/' {
		t.Skip("written for / paths")
	}
	for in, want := range map[string]string{"/Users/an/Documents/Hợp đồng": "Tài liệu › Hợp đồng", "/Volumes/T7/Dự án": "T7 › Dự án", "/srv/data": "srv › data"} {
		if got := place(in, "/Users/an"); got != want {
			t.Errorf("%s gave %s", in, got)
		}
	}
}
