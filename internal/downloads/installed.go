package downloads

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"time"

	"localai/internal/catalogue"
)

// Installed is a file that passed its check. Only such files may be loaded.
type Installed struct {
	Model   string `json:"model_id"`
	File    string `json:"file"`
	Path    string `json:"-"` // full path
	SHA256  string `json:"sha256"`
	Size    int64  `json:"size"`
	Source  string `json:"source"`
	Present bool   `json:"present"` // false when the file or its disk is gone, or its size changed

	rel string
}

// Installed returns every installed file.
func (m *Manager) Installed(ctx context.Context) ([]Installed, error) {
	out, err := m.records(ctx)
	if err != nil {
		return nil, err
	}
	root, dir, err := m.open()
	if errors.Is(err, ErrFolderMissing) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	defer root.Close()
	for i := range out {
		out[i].Path = filepath.Join(dir, filepath.FromSlash(out[i].rel))
		out[i].Present = sizeOf(root, out[i].rel) == out[i].Size
	}
	return out, nil
}

// Open opens an installed file for reading.
func (m *Manager) Open(ctx context.Context, model, file string) (*os.File, error) {
	list, err := m.records(ctx)
	if err != nil {
		return nil, err
	}
	root, _, err := m.open()
	if err != nil {
		return nil, err
	}
	defer root.Close()
	for _, i := range list {
		if i.Model == model && i.File == file && sizeOf(root, i.rel) == i.Size {
			return root.Open(i.rel)
		}
	}
	return nil, os.ErrNotExist
}

func (m *Manager) records(ctx context.Context) ([]Installed, error) {
	rows, err := m.o.Store.DB.QueryContext(ctx, `SELECT model_id, file, path, sha256, size, source FROM installed_model ORDER BY model_id, file`)
	if err != nil {
		return nil, fmt.Errorf("read the installed models: %w", err)
	}
	defer rows.Close()
	out := []Installed{}
	for rows.Next() {
		var i Installed
		if err := rows.Scan(&i.Model, &i.File, &i.rel, &i.SHA256, &i.Size, &i.Source); err != nil {
			return nil, err
		}
		out = append(out, i)
	}
	return out, rows.Err()
}

func (m *Manager) installed(ctx context.Context, root *os.Root, model string, f catalogue.File) (bool, error) {
	list, err := m.records(ctx)
	for _, i := range list {
		if i.Model == model && i.File == f.Name && i.SHA256 == f.SHA256 && sizeOf(root, i.rel) == f.Size {
			return true, nil
		}
	}
	return false, err
}

// sameFile returns the path of an installed file with the same content. Compression levels of a model share their vision file.
func (m *Manager) sameFile(ctx context.Context, root *os.Root, f catalogue.File) (string, error) {
	list, err := m.records(ctx)
	for _, i := range list {
		if i.SHA256 == f.SHA256 && sizeOf(root, i.rel) == f.Size {
			return i.rel, nil
		}
	}
	return "", err
}

// record notes a checked file as installed and ends its download. rel is where the file is.
func (m *Manager) record(ctx context.Context, model string, f catalogue.File, rel, source string) error {
	// The file is already in place, so this must not be cut short.
	ctx = context.WithoutCancel(ctx)
	tx, err := m.o.Store.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	for _, q := range []struct {
		sql  string
		args []any
	}{
		// A new version took the place of an older one that other models may have shared.
		{`DELETE FROM installed_model WHERE path = ? AND sha256 <> ?`, []any{rel, f.SHA256}},
		{`INSERT INTO installed_model (model_id, file, path, sha256, size, installed_at, source) VALUES (?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT (model_id, file) DO UPDATE SET path = excluded.path, sha256 = excluded.sha256, size = excluded.size, installed_at = excluded.installed_at, source = excluded.source`,
			[]any{model, f.Name, rel, f.SHA256, f.Size, time.Now().Unix(), source}},
		{`DELETE FROM download WHERE target = ? AND file = ?`, []any{model, f.Name}},
	} {
		if _, err := tx.ExecContext(ctx, q.sql, q.args...); err != nil {
			return fmt.Errorf("record an installed file: %w", err)
		}
	}
	return tx.Commit()
}

// Remove deletes the installed files of a model. A file that another model uses stays. The caller makes sure no engine has them open.
func (m *Manager) Remove(ctx context.Context, model string) error {
	defer m.exclusive()()
	list, err := m.records(ctx)
	if err != nil {
		return err
	}
	root, _, err := m.open()
	if err != nil {
		return err
	}
	defer root.Close()
	used := map[string]bool{}
	for _, i := range list {
		used[i.rel] = used[i.rel] || i.Model != model
	}
	for _, i := range list {
		if i.Model != model {
			continue
		}
		if !used[i.rel] {
			if err := remove(root, i.rel); err != nil {
				return fmt.Errorf("remove a model file: %w", err)
			}
			_ = root.Remove(path.Dir(i.rel)) // only works when it is empty
		}
		if _, err := m.exec(ctx, `DELETE FROM installed_model WHERE model_id = ? AND file = ?`, i.Model, i.File); err != nil {
			return err
		}
	}
	return nil
}
