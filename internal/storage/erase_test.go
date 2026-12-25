package storage

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

func put(t *testing.T, path string) {
	t.Helper()
	if err := errors.Join(os.MkdirAll(filepath.Dir(path), 0o755), os.WriteFile(path, []byte("nội dung"), 0o600)); err != nil {
		t.Fatal(err)
	}
}

func exists(path string) bool { _, err := os.Lstat(path); return err == nil }

var ownNames = []string{
	"models/qwen/a.gguf", "engines/llama/1.2/run", "runs/r1/output/x.docx", "flows/ab/" + strings.Repeat("ab", 32), "recordings/m1/mic.wav", "images/2026-12/p.png",
	"fashion/clips/c.mp4", "bots/b1/avatar.png", "catalogue/list.json", "lan/cert", "cache/wazero-v1-arm64-darwin/1ac51a", "logs/app.log", "logs/app.log.2", "backups/app-0001-20261222-101112.000.db",
}

// ours makes a closed data folder with one file of every kind.
func ours(t *testing.T, dir string) {
	t.Helper()
	s, err := Open(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB.Exec(`INSERT INTO settings VALUES ('ui.theme', '"dark"', 1)`); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	for _, n := range ownNames {
		put(t, filepath.Join(dir, n))
	}
}

func TestEraseLeavesOtherPeoplesFiles(t *testing.T) {
	base := t.TempDir()
	dir, outside := filepath.Join(base, "data"), filepath.Join(base, "outside")
	ours(t, dir)
	strangers := []string{"thesis.docx", "photos/me.jpg", "models/loose.txt", "runs/r1/note.txt", "logs/diary.txt"}
	for _, n := range strangers {
		put(t, filepath.Join(dir, n))
	}
	put(t, filepath.Join(outside, "keep.txt"))
	links := []string{"models/link", "recordings/m1/system.wav", "lan/up"}
	for _, n := range links {
		if err := os.Symlink(outside, filepath.Join(dir, n)); err != nil {
			t.Skip("links are not available here:", err)
		}
	}
	got, err := Erase(dir, nil)
	if err != nil || len(got.Failed) > 0 {
		t.Fatalf("%+v %v", got, err)
	}
	for _, n := range append(ownNames, dbName, "backups", "engines", "models/qwen", "runs/r1/output") {
		if exists(filepath.Join(dir, n)) {
			t.Errorf("%s is still there", n)
		}
	}
	for _, n := range append(strangers, links...) {
		if !exists(filepath.Join(dir, n)) {
			t.Errorf("%s was removed", n)
		}
	}
	if !exists(filepath.Join(outside, "keep.txt")) {
		t.Error("a link was followed")
	}
	if want := []string{"lan/up", "logs/diary.txt", "models/link", "models/loose.txt", "photos", "recordings/m1/system.wav", "runs/r1/note.txt", "thesis.docx"}; !slices.Equal(slices.Sorted(slices.Values(got.Kept)), want) {
		t.Errorf("kept %q", got.Kept)
	}
}

func TestAWholeFolderThatIsALinkIsNotFollowed(t *testing.T) {
	base := t.TempDir()
	dir, outside := filepath.Join(base, "data"), filepath.Join(base, "outside")
	s, err := Open(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}
	_ = s.Close()
	put(t, filepath.Join(outside, "qwen", "a.gguf"))
	if err := os.Symlink(outside, filepath.Join(dir, "models")); err != nil {
		t.Skip("links are not available here:", err)
	}
	if n, err := Sizes(dir); err != nil || n[Models] != 0 {
		t.Error("a link was measured", n, err)
	}
	if _, err := Erase(dir, nil); err != nil || !exists(filepath.Join(outside, "qwen", "a.gguf")) {
		t.Fatal("the link was followed", err)
	}
}

func TestEraseRefusesFoldersThatAreNotOurs(t *testing.T) {
	base := t.TempDir()
	plain, other, good := filepath.Join(base, "plain"), filepath.Join(base, "other"), filepath.Join(base, "good")
	put(t, filepath.Join(plain, "models/m/a.gguf"))
	put(t, filepath.Join(other, "models/m/a.gguf"))
	db, err := connect(filepath.Join(other, dbName)) // a database of another program under the same name
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`CREATE TABLE settings (x)`); err != nil {
		t.Fatal(err)
	}
	_ = db.Close()
	for _, dir := range []string{plain, other} {
		if got, err := Erase(dir, nil); !errors.Is(err, ErrNotOurs) || !exists(filepath.Join(dir, "models/m/a.gguf")) {
			t.Errorf("%s: %+v %v", dir, got, err)
		}
	}
	ours(t, good)
	for _, granted := range []string{good, base, filepath.Join(good, "models"), strings.ToUpper(good)} {
		if _, err := Erase(good, []string{granted}); !errors.Is(err, ErrShared) || !exists(filepath.Join(good, ownNames[0])) {
			t.Errorf("allowed folder %s: %v", granted, err)
		}
	}
}

func TestEraseThatWasCutOffIsFinished(t *testing.T) {
	if runtime.GOOS == "windows" || os.Getuid() == 0 {
		t.Skip("cannot protect a file here")
	}
	dir := filepath.Join(t.TempDir(), "data")
	ours(t, dir)
	locked := filepath.Join(dir, "recordings", "m1")
	if err := os.Chmod(locked, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(locked, 0o700) })
	got, err := Erase(dir, nil)
	if err != nil || !slices.Contains(got.Failed, "recordings/m1/mic.wav") {
		t.Fatalf("%+v %v", got, err)
	}
	if err := os.Chmod(locked, 0o700); err != nil {
		t.Fatal(err)
	}
	if got, err := FinishErase(dir); err != nil || len(got.Failed) > 0 || exists(dir) {
		t.Fatalf("%+v %v", got, err)
	}
	// A folder that nobody asked to erase stays as it is.
	ours(t, dir)
	if _, err := FinishErase(dir); err != nil || !exists(filepath.Join(dir, dbName)) {
		t.Fatal("data was erased without a request", err)
	}
}

func TestSizes(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "data")
	ours(t, dir)
	put(t, filepath.Join(dir, "thesis.docx"))
	n, err := Sizes(dir)
	if err != nil {
		t.Fatal(err)
	}
	one := int64(len("nội dung"))
	if n[Models] != one || n[Pictures] != 2*one || n[Logs] != 2*one || n[Others] != 5*one || n[Database] <= one {
		t.Fatal(n)
	}
	if n, err := Sizes(t.TempDir()); err != nil || n[Models] != 0 {
		t.Fatal("an empty folder", n, err)
	}
}
