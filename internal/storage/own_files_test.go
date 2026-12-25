package storage

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
)

func TestCopyInAndASecondName(t *testing.T) {
	s, err := Open(t.Context(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	sum, size, err := s.CopyIn("flows/a.tmp", strings.NewReader("hello"), 5)
	if err != nil || size != 5 || sum != "2cf24dba5fb0a30e26e83b2ac5b9e29e1b161e5c1fa7425e73043362938b9824" {
		t.Fatal(sum, size, err)
	}
	if _, _, err := s.CopyIn("flows/b.tmp", strings.NewReader("hello!"), 5); !errors.Is(err, ErrTooLarge) {
		t.Error(err)
	}
	if _, err := os.Stat(filepath.Join(s.Dir, "flows", "b.tmp")); err == nil {
		t.Error("half a file is left")
	}
	place, done, err := s.Named("flows/a.tmp", ".MOV")
	if err != nil || filepath.Ext(place) != ".mov" {
		t.Fatal(place, err)
	}
	if b, err := os.ReadFile(place); err != nil || string(b) != "hello" {
		t.Error(string(b), err)
	}
	done()
	if b, err := s.ReadFile("flows/a.tmp", 10); err != nil || string(b) != "hello" {
		t.Error("the file went with its second name", err)
	}
	if place, _, err = s.Named("flows/a.tmp", ".mp4"); err != nil {
		t.Fatal(err)
	}
	s.SweepScratch(nil)
	if _, err := os.Stat(place); err == nil {
		t.Error("a second name was left by a crash")
	}
	for _, c := range [][2]string{{"../x", ".mov"}, {"flows/a.tmp", "/../x"}, {"flows/a.tmp", ""}} {
		if _, _, err := s.Named(c[0], c[1]); err == nil {
			t.Error("accepted", c)
		}
	}
}

func TestResultsFromBeforeKeepTheirFiles(t *testing.T) {
	dir, before := t.TempDir(), fstest.MapFS{}
	names, _ := fs.Glob(embedded, "migrations/*.sql")
	for _, n := range names[:11] {
		b, err := embedded.ReadFile(n)
		if err != nil {
			t.Fatal(err)
		}
		before[filepath.Base(n)] = &fstest.MapFile{Data: b}
	}
	s, err := open(t.Context(), dir, before)
	if err != nil {
		t.Fatal(err)
	}
	a, b, hash := strings.Repeat("a", 64), strings.Repeat("b", 64), strings.Repeat("0", 64)
	file := func(id string) string { return `{"kind":"file","data":{"id":"` + id + `","name":"x","size":1}}` }
	for try, out := range []any{
		`{"f":` + file(a) + `,"o-1":{"list":true,"items":[` + file(a) + `,` + file(b) + `,{"gap":"failed"}]}}`,
		`{"d":{"kind":"json","data":{"kind":"file","data":7}},"e":` + file("../../x") + `,"t":{"kind":"text","data":"kind"}}`,
		nil,
	} {
		var stored any
		if out == nil {
			stored = a
		}
		if _, err := s.DB.Exec(`INSERT INTO node_result (input_hash, try, bytes, created_at, last_used_at, file, outputs_json) VALUES (?, ?, 1, 1, 1, ?, ?)`, hash, try+1, stored, out); err != nil {
			t.Fatal(err)
		}
	}
	_ = s.Close()
	if s, err = Open(t.Context(), dir); err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	var got string
	count := `SELECT coalesce(group_concat(file || try, ' '), '') FROM (SELECT * FROM result_file ORDER BY file)`
	if err := s.DB.QueryRow(count).Scan(&got); err != nil || got != a+"1 "+b+"1" {
		t.Fatal(got, err)
	}
	if _, err := s.DB.Exec(`DELETE FROM node_result`); err != nil {
		t.Fatal(err)
	}
	if err := s.DB.QueryRow(count).Scan(&got); err != nil || got != "" {
		t.Error("names of files stayed without their result:", got, err)
	}
}
