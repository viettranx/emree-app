package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

const keepBackups = 3

type migration struct {
	version int
	sql     string
}

func readMigrations(files fs.FS) ([]migration, error) {
	names, err := fs.Glob(files, "*.sql")
	if err != nil {
		return nil, err
	}
	sort.Strings(names)
	out := make([]migration, 0, len(names))
	for i, n := range names {
		v, err := strconv.Atoi(strings.SplitN(n, "_", 2)[0])
		if err != nil || v != i+1 {
			return nil, fmt.Errorf("migration %s: numbers must run 0001, 0002, ...", n)
		}
		b, err := fs.ReadFile(files, n)
		if err != nil {
			return nil, err
		}
		out = append(out, migration{v, string(b)})
	}
	return out, nil
}

// migrate applies what is pending. A database that already holds data is copied first and put back if anything fails.
func (s *Store) migrate(ctx context.Context, files fs.FS, now time.Time) error {
	all, err := readMigrations(files)
	if err != nil {
		return err
	}
	// Read before writing anything, so that a database from a newer version is left untouched.
	current, err := schemaVersion(ctx, s.DB)
	if err != nil {
		return wrap("read schema version", err)
	}
	if current > len(all) {
		return ErrNewerSchema
	}
	if current == len(all) {
		return nil
	}
	backup := ""
	if current > 0 {
		if backup, err = s.backup(ctx, current, now); err != nil {
			return wrap("copy before migration", err)
		}
	}
	for _, m := range all[current:] {
		if err := apply(ctx, s.DB, m, now); err != nil {
			err = fmt.Errorf("migration %d: %w", m.version, err)
			if backup != "" {
				err = errors.Join(err, s.restore(backup))
			}
			return err
		}
	}
	return nil
}

func schemaVersion(ctx context.Context, db *sql.DB) (int, error) {
	var n int
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM sqlite_master WHERE type = 'table' AND name = 'schema_migration'`).Scan(&n); err != nil || n == 0 {
		return 0, err
	}
	var v int
	err := db.QueryRowContext(ctx, `SELECT coalesce(max(version), 0) FROM schema_migration`).Scan(&v)
	return v, err
}

func apply(ctx context.Context, db *sql.DB, m migration, now time.Time) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS schema_migration (version INTEGER PRIMARY KEY, applied_at INTEGER NOT NULL) STRICT`); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, m.sql); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO schema_migration (version, applied_at) VALUES (?, ?)`, m.version, now.Unix()); err != nil {
		return err
	}
	return tx.Commit()
}

// backup writes a complete copy that does not depend on the write-ahead log, and checks that it opens.
func (s *Store) backup(ctx context.Context, version int, now time.Time) (string, error) {
	dir := filepath.Join(s.Dir, "backups")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	need := int64(0)
	for _, n := range []string{dbName, dbName + "-wal"} {
		if st, err := os.Stat(filepath.Join(s.Dir, n)); err == nil {
			need += st.Size()
		}
	}
	if free, err := FreeSpace(dir); err == nil && free < need+need/10 {
		return "", fmt.Errorf("%w: %d bytes needed, %d free", ErrNoSpace, need+need/10, free)
	}
	path := filepath.Join(dir, fmt.Sprintf("app-%04d-%s.db", version, now.UTC().Format("20060102-150405.000")))
	if _, err := s.DB.ExecContext(ctx, `VACUUM INTO ?`, path); err != nil {
		return "", err
	}
	if err := checkCopy(ctx, path); err != nil {
		return "", err
	}
	old, _ := filepath.Glob(filepath.Join(dir, "app-*.db"))
	sort.Strings(old)
	for len(old) > keepBackups {
		_ = os.Remove(old[0])
		old = old[1:]
	}
	return path, nil
}

func checkCopy(ctx context.Context, path string) error {
	db, err := connect(path)
	if err != nil {
		return err
	}
	var result string
	err = db.QueryRowContext(ctx, `PRAGMA quick_check`).Scan(&result)
	if err = errors.Join(err, db.Close()); err != nil {
		return wrap("the copy does not open", err)
	}
	if result != "ok" {
		return errors.New("the copy is damaged")
	}
	return nil
}

// countRows returns the number of rows of every table, ordered by table name.
func countRows(ctx context.Context, db *sql.DB) ([]string, error) {
	rows, err := db.QueryContext(ctx, `SELECT name FROM sqlite_master WHERE type = 'table' ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		out = append(out, name)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i, name := range out {
		var n int64
		if err := db.QueryRowContext(ctx, `SELECT count(*) FROM "`+strings.ReplaceAll(name, `"`, `""`)+`"`).Scan(&n); err != nil {
			return nil, err
		}
		out[i] = fmt.Sprintf("%s=%d", name, n)
	}
	return out, nil
}

// restore puts the copy back in place of a database that a failed migration may have changed.
func (s *Store) restore(backup string) error {
	if err := s.DB.Close(); err != nil {
		return err
	}
	path := filepath.Join(s.Dir, dbName)
	b, err := os.ReadFile(backup)
	if err != nil {
		return err
	}
	tmp := path + ".restore"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, err = f.Write(b)
	// On the disk before the damaged database goes: a power cut must not leave neither of them.
	if err := errors.Join(err, f.Sync(), f.Close()); err != nil {
		return err
	}
	for _, ext := range []string{"-wal", "-shm"} {
		if err := os.Remove(path + ext); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	return os.Rename(tmp, path)
}
