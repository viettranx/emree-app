// Package files is the only way to the person's own files. Everything goes through a folder they allowed.
package files

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Mode says what a grant allows.
type Mode string

// State says whether a grant can be used now.
type State string

const (
	Read      Mode = "read"
	ReadWrite Mode = "read_write"

	OK          State = "ok"
	Unavailable State = "unavailable"
	Revoked     State = "revoked"
)

var (
	ErrNoGrant     = errors.New("folder is not allowed")
	ErrUnavailable = errors.New("folder is not there, or another folder took its place")
	ErrReadOnly    = errors.New("folder may only be read")
	ErrBadFolder   = errors.New("this folder cannot be allowed")
	ErrBadName     = errors.New("file name cannot be used")
	ErrExists      = errors.New("a file with this name exists")
)

// Grant is a folder the person allowed.
type Grant struct {
	ID        string    `json:"id"`
	Path      string    `json:"path"`
	Mode      Mode      `json:"mode"`
	State     State     `json:"state"`
	GrantedAt time.Time `json:"granted_at"`

	volume, folder string
}

// Files hands out access to granted folders. dataDir is the app's own folder, which can never be granted.
type Files struct {
	db      *sql.DB
	dataDir string
}

// New returns the module over an open database.
func New(db *sql.DB, dataDir string) *Files { return &Files{db, dataDir} }

// Allow records a folder the person just picked. Picking it again changes the mode of the same grant.
func (f *Files) Allow(ctx context.Context, path string, mode Mode) (Grant, error) {
	if mode != Read && mode != ReadWrite {
		return Grant{}, ErrBadFolder
	}
	real, err := realPath(path)
	if err != nil {
		return Grant{}, err
	}
	data, err := realPath(f.dataDir)
	if err != nil {
		return Grant{}, err
	}
	if filepath.Dir(real) == real || within(data, real) || within(real, data) {
		return Grant{}, ErrBadFolder
	}
	root, err := os.OpenRoot(real)
	if err != nil {
		return Grant{}, err
	}
	defer root.Close()
	volume, folder, err := identity(root)
	if err != nil {
		return Grant{}, err
	}
	g := Grant{ID: rand.Text(), Path: real, Mode: mode, State: OK, GrantedAt: time.Now(), volume: volume, folder: folder}
	err = f.db.QueryRowContext(ctx, `INSERT INTO folder_grant (id, path, volume_id, folder_id, mode, state, granted_at) VALUES (?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (path) WHERE state <> 'revoked' DO UPDATE SET volume_id = excluded.volume_id, folder_id = excluded.folder_id, mode = excluded.mode, state = 'ok'
		RETURNING id`, g.ID, g.Path, g.volume, g.folder, g.Mode, g.State, g.GrantedAt.Unix()).Scan(&g.ID)
	return g, err
}

// List returns the grants that were not taken back, oldest first.
func (f *Files) List(ctx context.Context) ([]Grant, error) {
	rows, err := f.db.QueryContext(ctx, `SELECT id, path, volume_id, folder_id, mode, state, granted_at FROM folder_grant WHERE state <> 'revoked' ORDER BY granted_at, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Grant{}
	for rows.Next() {
		g, err := scan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

// Check looks at every grant again and stores which ones can be used. It never creates a folder.
func (f *Files) Check(ctx context.Context) ([]Grant, error) {
	list, err := f.List(ctx)
	if err != nil {
		return nil, err
	}
	for i := range list {
		state := OK
		if root, err := open(list[i]); err != nil {
			state = Unavailable
		} else {
			_ = root.Close()
		}
		if state != list[i].State {
			list[i].State = state
			if _, err := f.db.ExecContext(ctx, `UPDATE folder_grant SET state = ? WHERE id = ? AND state <> 'revoked'`, state, list[i].ID); err != nil {
				return nil, err
			}
		}
	}
	return list, nil
}

// SetMode changes what a grant allows.
func (f *Files) SetMode(ctx context.Context, id string, mode Mode) error {
	if mode != Read && mode != ReadWrite {
		return ErrBadFolder
	}
	return f.update(ctx, `UPDATE folder_grant SET mode = ? WHERE id = ? AND state <> 'revoked'`, mode, id)
}

// Revoke takes the permission back. The row stays as a record, without the bookmark.
func (f *Files) Revoke(ctx context.Context, id string) error {
	return f.update(ctx, `UPDATE folder_grant SET state = 'revoked', revoked_at = ?, bookmark = NULL WHERE id = ? AND state <> 'revoked'`, time.Now().Unix(), id)
}

func (f *Files) update(ctx context.Context, query string, args ...any) error {
	res, err := f.db.ExecContext(ctx, query, args...)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return errors.Join(ErrNoGrant, err)
	}
	return nil
}

// root opens a granted folder for one operation. The grant is read each time, so taking it back works at once.
func (f *Files) root(ctx context.Context, id string, write bool) (*os.Root, error) {
	g, err := scan(f.db.QueryRowContext(ctx, `SELECT id, path, volume_id, folder_id, mode, state, granted_at FROM folder_grant WHERE id = ? AND state <> 'revoked'`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNoGrant
	}
	if err != nil {
		return nil, err
	}
	if write && g.Mode != ReadWrite {
		return nil, ErrReadOnly
	}
	return open(g)
}

// open refuses a different folder that now sits at the same path.
func open(g Grant) (*os.Root, error) {
	root, err := os.OpenRoot(g.Path)
	if err != nil {
		return nil, errors.Join(ErrUnavailable, err)
	}
	volume, folder, err := identity(root)
	if err != nil || volume != g.volume || folder != g.folder {
		_ = root.Close()
		return nil, errors.Join(ErrUnavailable, err)
	}
	return root, nil
}

func scan(row interface{ Scan(...any) error }) (Grant, error) {
	var g Grant
	var at int64
	err := row.Scan(&g.ID, &g.Path, &g.volume, &g.folder, &g.Mode, &g.State, &at)
	g.GrantedAt = time.Unix(at, 0)
	return g, err
}

func realPath(p string) (string, error) {
	abs, err := filepath.Abs(p)
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(abs)
}

// within reports whether p is dir or lies inside it. Letter case is ignored because most Mac and Windows disks ignore it.
func within(p, dir string) bool {
	rel, err := filepath.Rel(strings.ToLower(dir), strings.ToLower(p))
	return err == nil && filepath.IsLocal(rel)
}
