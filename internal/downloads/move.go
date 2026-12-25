package downloads

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
)

// ErrBadFolder means the models cannot be kept in this folder.
var ErrBadFolder = errors.New("the models cannot be kept in this folder")

// UseFolder makes dir the models folder: it copies what is there, checks the copies, calls save to store the choice, and only then removes the old files.
// Empty means the usual folder inside the data folder. After an error the old folder is still in use.
func (m *Manager) UseFolder(ctx context.Context, dir string, save func(dir string) error) (err error) {
	defer m.exclusive()()
	to, err := m.openNew(dir)
	if err != nil {
		return err
	}
	defer to.Close()
	from, _, err := m.open()
	if errors.Is(err, ErrFolderMissing) {
		return save(dir) // nothing to copy; the files count as missing and can be fetched again
	}
	if err != nil {
		return err
	}
	defer from.Close()
	if a, errA := from.Stat("."); errA == nil {
		if b, errB := to.Stat("."); errB == nil && os.SameFile(a, b) {
			return save(dir)
		}
	}

	list, err := m.records(ctx)
	if err != nil {
		return err
	}
	rows, err := m.rows(ctx, "")
	if err != nil {
		return err
	}
	hashes, need := map[string]string{}, int64(0) // unfinished files have no hash yet; they are checked when they are complete
	for _, i := range list {
		if sizeOf(from, i.rel) == i.Size {
			hashes[i.rel] = i.SHA256
		}
	}
	for _, r := range rows {
		if p := partOf(r.model, r.file); sizeOf(from, p) > 0 {
			hashes[p] = ""
		}
	}
	for rel := range hashes {
		need += sizeOf(from, rel)
		if _, err := to.Lstat(rel); !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("%w: a file is in the way", ErrBadFolder)
		}
	}
	if err := m.room(to.Name(), need, need); err != nil {
		return err
	}
	var made []string
	defer func() {
		if err != nil {
			for _, rel := range made {
				_ = to.Remove(rel)
				_ = to.Remove(path.Dir(rel))
			}
		}
	}()
	for rel, sha := range hashes {
		if err := copyFile(ctx, from, rel, to, rel, sha, nil); err != nil {
			return fmt.Errorf("copy a model file: %w", err)
		}
		made = append(made, rel)
	}
	if err := save(dir); err != nil {
		return err
	}
	for rel := range hashes {
		_ = from.Remove(rel) // a file that stays only takes room
		_ = from.Remove(path.Dir(rel))
	}
	return nil
}

func (m *Manager) openNew(dir string) (*os.Root, error) {
	data, err := filepath.EvalSymlinks(m.o.Store.Dir)
	if err != nil {
		return nil, err
	}
	if dir == "" {
		dir = filepath.Join(data, "models")
		r, err := m.o.Store.Root()
		if err != nil {
			return nil, err
		}
		defer r.Close()
		if err := r.MkdirAll("models", 0o700); err != nil {
			return nil, err
		}
		return os.OpenRoot(dir)
	}
	real, err := filepath.EvalSymlinks(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, ErrFolderMissing
	}
	if err != nil {
		return nil, err
	}
	// Inside the data folder the files would be moved and deleted together with it, but not found again.
	if rel, err := filepath.Rel(data, real); !filepath.IsAbs(dir) || err == nil && filepath.IsLocal(rel) {
		return nil, ErrBadFolder
	}
	return os.OpenRoot(real)
}
