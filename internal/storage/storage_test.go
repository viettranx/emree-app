package storage

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"
)

func files(sql ...string) fstest.MapFS {
	m := fstest.MapFS{}
	for i, s := range sql {
		m[[]string{"0001_a.sql", "0002_b.sql", "0003_c.sql"}[i]] = &fstest.MapFile{Data: []byte(s)}
	}
	return m
}

func TestOpenAppliesMigrationsInAFolderWithOddCharacters(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "Dữ liệu #1 100%")
	for range 2 { // the second open finds nothing to do
		s, err := Open(context.Background(), dir)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := s.DB.Exec(`INSERT OR REPLACE INTO settings VALUES ('a', '1', 1)`); err != nil {
			t.Fatal(err)
		}
		var mode string
		if err := s.DB.QueryRow(`PRAGMA journal_mode`).Scan(&mode); err != nil || mode != "wal" {
			t.Fatalf("journal mode %q, %v", mode, err)
		}
		_ = s.Close()
	}
	if _, err := os.Stat(filepath.Join(dir, dbName)); err != nil {
		t.Fatal("the database is not in the folder:", err)
	}
}

func TestFailedMigrationPutsTheDataBack(t *testing.T) {
	ctx, dir := context.Background(), t.TempDir()
	first := `CREATE TABLE note (t TEXT); INSERT INTO note VALUES ('giữ lại')`
	s, err := open(ctx, dir, files(first))
	if err != nil {
		t.Fatal(err)
	}
	_ = s.Close()
	// The second file succeeds and drops data, the third fails: both must be undone.
	if _, err := open(ctx, dir, files(first, `DROP TABLE note`, `NOT SQL`)); err == nil {
		t.Fatal("a broken migration was accepted")
	}
	s, err = open(ctx, dir, files(first))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	var got string
	if err := s.DB.QueryRow(`SELECT t FROM note`).Scan(&got); err != nil || got != "giữ lại" {
		t.Fatalf("got %q, %v", got, err)
	}
}

func TestNewerDatabaseIsRefused(t *testing.T) {
	ctx, dir := context.Background(), t.TempDir()
	s, err := open(ctx, dir, files(`CREATE TABLE a (x)`, `CREATE TABLE b (x)`))
	if err != nil {
		t.Fatal(err)
	}
	_ = s.Close()
	if _, err := open(ctx, dir, files(`CREATE TABLE a (x)`)); !errors.Is(err, ErrNewerSchema) {
		t.Fatalf("got %v", err)
	}
}

func TestPathsStayInside(t *testing.T) {
	s := &Store{Dir: t.TempDir()}
	for _, bad := range []string{"../x", "a/../../x", "/etc/passwd", ""} {
		if _, err := s.Path(bad); !errors.Is(err, ErrOutside) {
			t.Errorf("%q gave %v", bad, err)
		}
	}
	full, err := s.Path("models/a.gguf")
	if err != nil {
		t.Fatal(err)
	}
	if rel, err := s.Rel(full); err != nil || rel != "models/a.gguf" {
		t.Fatal(rel, err)
	}
}

func TestAFullDiskIsRecognised(t *testing.T) {
	s, err := Open(t.Context(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	c, err := s.DB.Conn(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if _, err := c.ExecContext(t.Context(), `CREATE TABLE big (x BLOB)`); err != nil {
		t.Fatal(err)
	}
	if _, err := c.ExecContext(t.Context(), `PRAGMA max_page_count = 1`); err != nil { // falls back to the present size
		t.Fatal(err)
	}
	if _, err := c.ExecContext(t.Context(), `INSERT INTO big VALUES (randomblob(1000000))`); !IsFull(err) {
		t.Fatal(err)
	}
	if IsFull(errors.New("full")) {
		t.Error("any error counts as a full disk")
	}
}
