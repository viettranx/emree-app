package downloads

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
)

func partOf(model, file string) string { return path.Join(model, file+".part") }

// open returns the models folder. All file work goes through the root, so no name can lead outside.
// Only the usual folder is made when it is missing: a chosen one may be on a disk that is not connected.
func (m *Manager) open() (*os.Root, string, error) {
	dir := m.o.Folder()
	if dir == "" {
		data, err := m.o.Store.Root()
		if err != nil {
			return nil, "", err
		}
		defer data.Close()
		if err := data.MkdirAll("models", 0o700); err != nil {
			return nil, "", err
		}
		dir = filepath.Join(m.o.Store.Dir, "models")
	}
	if !filepath.IsAbs(dir) {
		return nil, "", ErrBadFolder
	}
	root, err := os.OpenRoot(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, "", ErrFolderMissing
	}
	return root, dir, err
}

// sizeOf is 0 for anything that is not an ordinary file.
func sizeOf(root *os.Root, rel string) int64 {
	if st, err := root.Lstat(rel); err == nil && st.Mode().IsRegular() {
		return st.Size()
	}
	return 0
}

func remove(root *os.Root, rel string) error {
	if err := root.Remove(rel); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

type stoppable struct {
	ctx context.Context
	r   io.Reader
}

func (s stoppable) Read(p []byte) (int, error) {
	if err := s.ctx.Err(); err != nil {
		return 0, err
	}
	return s.r.Read(p)
}

// hashOf reads the file back from the disk, so that damage from an earlier run or a power cut is found too.
func hashOf(ctx context.Context, root *os.Root, rel string) (string, error) {
	f, err := root.Open(rel)
	if err != nil {
		return "", err
	}
	defer f.Close()
	sum := sha256.New()
	if _, err := io.Copy(sum, stoppable{ctx, f}); err != nil {
		return "", err
	}
	return hex.EncodeToString(sum.Sum(nil)), nil
}

// create starts an empty file in place of an old one.
func create(root *os.Root, rel string) (*os.File, error) {
	if err := root.MkdirAll(path.Dir(rel), 0o700); err != nil {
		return nil, err
	}
	if err := remove(root, rel); err != nil {
		return nil, err
	}
	return root.OpenFile(rel, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
}

// copyFile copies between folders and checks the copy when sha is given. seen gets the number of bytes copied so far. After an error there is no copy.
func copyFile(ctx context.Context, from *os.Root, src string, to *os.Root, dst, sha string, seen func(int64)) (err error) {
	r, err := from.Open(src)
	if err != nil {
		return err
	}
	defer r.Close()
	w, err := create(to, dst)
	if err != nil {
		return err
	}
	_, err = io.Copy(&counting{w: w, seen: seen}, stoppable{ctx, r})
	if err == nil {
		err = w.Sync()
	}
	err = errors.Join(err, w.Close())
	if err == nil && sha != "" {
		var got string
		if got, err = hashOf(ctx, to, dst); err == nil && got != sha {
			err = errors.New("the copy is not the same as the file")
		}
	}
	if err != nil {
		return errors.Join(err, remove(to, dst))
	}
	return nil
}

type counting struct {
	w    io.Writer
	n    int64
	seen func(int64)
}

func (c *counting) Write(p []byte) (int, error) {
	n, err := c.w.Write(p)
	c.n += int64(n)
	if c.seen != nil {
		c.seen(c.n)
	}
	return n, err
}
