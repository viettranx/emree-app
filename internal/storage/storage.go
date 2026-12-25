// Package storage owns the app's private data folder and its SQLite database.
package storage

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"time"

	"modernc.org/sqlite" // database driver, no cgo
)

//go:embed migrations/*.sql
var embedded embed.FS

const dbName = "app.db"

var (
	// ErrNewerSchema means a newer version of the app wrote this database.
	ErrNewerSchema = errors.New("database was written by a newer version")
	// ErrNoSpace means there is no room, for example for the copy taken before a migration. See also IsFull.
	ErrNoSpace = errors.New("not enough free space")
	// ErrOutside means a path points outside the data folder.
	ErrOutside = errors.New("path is outside the data folder")
)

// Store is an open data folder.
type Store struct {
	DB  *sql.DB
	Dir string
}

// Open creates the folder if needed, applies pending migrations and returns the store.
func Open(ctx context.Context, dir string) (*Store, error) {
	sub, err := fs.Sub(embedded, "migrations")
	if err != nil {
		return nil, err
	}
	return open(ctx, dir, sub)
}

func open(ctx context.Context, dir string, migrations fs.FS) (*Store, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	db, err := connect(filepath.Join(dir, dbName))
	if err != nil {
		return nil, err
	}
	s := &Store{DB: db, Dir: dir}
	if err := s.migrate(ctx, migrations, time.Now()); err != nil {
		_ = s.DB.Close()
		return nil, err
	}
	return s, nil
}

func connect(path string) (*sql.DB, error) {
	return openDB(path, url.Values{"_pragma": {"busy_timeout(5000)", "journal_mode(WAL)", "foreign_keys(1)", "synchronous(NORMAL)"}, "_txlock": {"immediate"}})
}

func openDB(path string, q url.Values) (*sql.DB, error) {
	// The path is escaped so that spaces, "?" and "#" in a folder name stay part of the name.
	p := filepath.ToSlash(path)
	if p[0] != '/' {
		p = "/" + p // C:/... on Windows
	}
	return sql.Open("sqlite", (&url.URL{Scheme: "file", Path: p, RawQuery: q.Encode()}).String())
}

// Close closes the database.
func (s *Store) Close() error { return s.DB.Close() }

// Root opens the data folder for file work that cannot leave it. The caller closes it.
func (s *Store) Root() (*os.Root, error) { return os.OpenRoot(s.Dir) }

// SchemaVersion is the number of the last migration that ran.
func (s *Store) SchemaVersion(ctx context.Context) (int, error) { return schemaVersion(ctx, s.DB) }

// Path turns a relative path kept in the database into a full one. Paths that leave the folder are refused.
func (s *Store) Path(rel string) (string, error) {
	if !filepath.IsLocal(filepath.FromSlash(rel)) {
		return "", ErrOutside
	}
	return filepath.Join(s.Dir, filepath.FromSlash(rel)), nil
}

// Rel turns a full path inside the data folder into the form kept in the database.
func (s *Store) Rel(full string) (string, error) {
	rel, err := filepath.Rel(s.Dir, full)
	if err != nil || !filepath.IsLocal(rel) {
		return "", ErrOutside
	}
	return filepath.ToSlash(rel), nil
}

func wrap(what string, err error) error { return fmt.Errorf("%s: %w", what, err) }

// IsFull says whether the database could not write because the disk is full.
func IsFull(err error) bool {
	const full = 13 // SQLITE_FULL
	e := (*sqlite.Error)(nil)
	return errors.As(err, &e) && e.Code()&0xff == full
}
