package files

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"localai/internal/storage"
)

func setup(t *testing.T, mode Mode) (*Files, Grant, string) {
	t.Helper()
	base := t.TempDir()
	st, err := storage.Open(t.Context(), filepath.Join(base, "data"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	dir := filepath.Join(base, "work")
	put(t, filepath.Join(dir, "a.txt"), "một")
	put(t, filepath.Join(base, "secret.txt"), "bí mật")
	f := New(st.DB, st.Dir)
	g, err := f.Allow(t.Context(), dir, mode)
	if err != nil {
		t.Fatal(err)
	}
	return f, g, dir
}

func put(t *testing.T, path, text string) {
	t.Helper()
	if err := errors.Join(os.MkdirAll(filepath.Dir(path), 0o755), os.WriteFile(path, []byte(text), 0o644)); err != nil {
		t.Fatal(err)
	}
}

func get(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestNothingOutsideTheFolderIsReached(t *testing.T) {
	f, g, dir := setup(t, ReadWrite)
	if err := errors.Join(os.Symlink("../secret.txt", filepath.Join(dir, "link.txt")), os.Symlink("..", filepath.Join(dir, "up"))); err != nil {
		t.Skip("links are not available here:", err)
	}
	for _, p := range []string{"../secret.txt", filepath.Join(filepath.Dir(dir), "secret.txt"), "link.txt", "up/secret.txt", ""} {
		if r, err := f.Open(t.Context(), g.ID, p); err == nil {
			_ = r.Close()
			t.Errorf("%q was opened", p)
		}
		if err := f.Replace(t.Context(), g.ID, p, strings.NewReader("x")); err == nil {
			t.Errorf("%q was replaced", p)
		}
	}
	for _, p := range []string{"../new.txt", "up/new.txt"} {
		if got, err := f.Create(t.Context(), g.ID, p, strings.NewReader("x")); err == nil {
			t.Errorf("%q was created as %q", p, got)
		}
	}
	if s := get(t, filepath.Join(filepath.Dir(dir), "secret.txt")); s != "bí mật" {
		t.Errorf("the file outside changed: %q", s)
	}
	list, err := f.ReadDir(t.Context(), g.ID, ".")
	if err != nil || len(list) != 3 {
		t.Fatal(list, err)
	}
	for _, e := range list {
		if e.Outside != (e.Name != "a.txt") {
			t.Errorf("%+v", e)
		}
	}
}

func TestCreateNeverReplaces(t *testing.T) {
	f, g, dir := setup(t, ReadWrite)
	got, err := f.Create(t.Context(), g.ID, "a.txt", strings.NewReader("hai"))
	if err != nil || got != "a (2).txt" || get(t, filepath.Join(dir, "a.txt")) != "một" || get(t, filepath.Join(dir, got)) != "hai" {
		t.Fatal(got, err)
	}
}

func TestReplaceKeepsTheLastFiveVersions(t *testing.T) {
	f, g, dir := setup(t, ReadWrite)
	put(t, filepath.Join(dir, oldFolder, "a.của tôi.txt"), "không đụng")
	for _, s := range strings.Split("2345678", "") {
		if err := f.Replace(t.Context(), g.ID, "a.txt", strings.NewReader(s)); errors.Is(err, ErrExists) {
			t.Fatal("two versions in one millisecond")
		} else if err != nil {
			t.Fatal(err)
		}
	}
	old, _ := filepath.Glob(filepath.Join(dir, oldFolder, "a.2*.txt"))
	if get(t, filepath.Join(dir, "a.txt")) != "8" || len(old) != keepVersions || get(t, old[len(old)-1]) != "7" {
		t.Fatal(old)
	}
	if get(t, filepath.Join(dir, oldFolder, "a.của tôi.txt")) != "không đụng" {
		t.Fatal("a file of the person was removed")
	}
}

type broken struct{}

func (broken) Read([]byte) (int, error) { return 0, io.ErrUnexpectedEOF }

func TestFailedWriteLeavesNothingBehind(t *testing.T) {
	f, g, dir := setup(t, ReadWrite)
	_, err := f.Create(t.Context(), g.ID, "b.txt", broken{})
	if err == nil || f.Replace(t.Context(), g.ID, "a.txt", broken{}) == nil {
		t.Fatal("a broken source was accepted")
	}
	if items, _ := os.ReadDir(dir); len(items) != 1 || get(t, filepath.Join(dir, "a.txt")) != "một" {
		t.Fatal(items)
	}
}

func TestGrantLimits(t *testing.T) {
	f, g, dir := setup(t, Read)
	if _, err := f.Create(t.Context(), g.ID, "b.txt", strings.NewReader("")); !errors.Is(err, ErrReadOnly) {
		t.Errorf("writing with a read grant gave %v", err)
	}
	for _, bad := range []string{f.dataDir, filepath.Dir(f.dataDir), filepath.VolumeName(dir) + string(filepath.Separator)} {
		if _, err := f.Allow(t.Context(), bad, Read); !errors.Is(err, ErrBadFolder) {
			t.Errorf("%s gave %v", bad, err)
		}
	}
	// Another folder at the same path is not the one that was allowed.
	if err := errors.Join(os.Rename(dir, dir+"-old"), os.Mkdir(dir, 0o755)); err != nil {
		t.Fatal(err)
	}
	if _, err := f.ReadDir(t.Context(), g.ID, "."); !errors.Is(err, ErrUnavailable) {
		t.Errorf("a replaced folder gave %v", err)
	}
	if list, err := f.Check(t.Context()); err != nil || list[0].State != Unavailable {
		t.Error(list, err)
	}
	if err := errors.Join(os.Remove(dir), os.Rename(dir+"-old", dir)); err != nil {
		t.Fatal(err)
	}
	if list, err := f.Check(t.Context()); err != nil || list[0].State != OK {
		t.Error("the folder came back but is not usable", list, err)
	}
	if err := f.Revoke(context.Background(), g.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.Open(t.Context(), g.ID, "a.txt"); !errors.Is(err, ErrNoGrant) {
		t.Errorf("a revoked grant gave %v", err)
	}
}

func TestCleanName(t *testing.T) {
	for in, want := range map[string]string{
		"báo cáo.docx":        "báo cáo.docx",
		"ba\u0301o.txt":       "báo.txt",
		"../../etc/passwd":    "_.._etc_passwd",
		`a\b:c?.txt`:          "a_b_c_.txt",
		"con.txt":             "_con.txt",
		"x.txt. .":            "x.txt",
		".env":                "env",
		"ảnh\u202Egpj.exe":    "ảnhgpj.exe",
		"line\nbreak\x00.txt": "linebreak.txt",
	} {
		if got, err := CleanName(in); err != nil || got != want {
			t.Errorf("%q gave %q, %v", in, got, err)
		}
	}
	if got, err := CleanName(strings.Repeat("ế", 200) + ".docx"); err != nil || len(got) > maxName || !strings.HasSuffix(got, "ế.docx") {
		t.Errorf("long name gave %d bytes, %v", len(got), err)
	}
	for _, bad := range []string{"", " . ", "\x00"} {
		if got, err := CleanName(bad); err == nil {
			t.Errorf("%q gave %q", bad, got)
		}
	}
}
