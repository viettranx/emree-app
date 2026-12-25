// Package unpack writes the parts of an engine that the app fetched into a folder of their own.
package unpack

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path"
	"strings"
)

// ErrDamaged means a part does not hold what it should.
var ErrDamaged = errors.New("a part of the engine is damaged")

// Tar writes a .tar.gz below into. It leaves out the first folder of every name, which only holds the version.
func Tar(ctx context.Context, root *os.Root, in io.Reader, into string, left *int64) error {
	z, err := gzip.NewReader(in)
	if err != nil {
		return ErrDamaged
	}
	t := tar.NewReader(z)
	for {
		h, err := t.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return errors.Join(ErrDamaged, err)
		}
		_, name, _ := strings.Cut(strings.TrimPrefix(h.Name, "./"), "/")
		if name == "" {
			continue
		}
		name = path.Join(into, name)
		switch h.Typeflag {
		case tar.TypeDir:
			err = root.MkdirAll(name, 0o700)
		case tar.TypeReg:
			err = write(ctx, root, name, t, h.FileInfo().Mode(), left)
		case tar.TypeLink:
			_, old, _ := strings.Cut(strings.TrimPrefix(h.Linkname, "./"), "/")
			err = root.Link(path.Join(into, old), name)
		case tar.TypeSymlink: // the root does not follow one that leads out
			if err = root.MkdirAll(path.Dir(name), 0o700); err == nil {
				err = root.Symlink(h.Linkname, name)
			}
		}
		if err != nil {
			return err
		}
	}
}

// Zip writes the files that place gives a name.
func Zip(ctx context.Context, root *os.Root, in io.ReaderAt, size int64, left *int64, place func(string) string) error {
	z, err := zip.NewReader(in, size)
	if err != nil {
		return ErrDamaged
	}
	for _, f := range z.File {
		to := place(f.Name)
		if to == "" || strings.HasSuffix(f.Name, "/") {
			continue
		}
		r, err := f.Open()
		if err != nil {
			return ErrDamaged
		}
		err = errors.Join(write(ctx, root, to, r, f.Mode(), left), r.Close())
		if err != nil {
			return err
		}
	}
	return nil
}

func write(ctx context.Context, root *os.Root, name string, from io.Reader, mode fs.FileMode, left *int64) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := root.MkdirAll(path.Dir(name), 0o700); err != nil {
		return err
	}
	perm := fs.FileMode(0o600)
	if mode&0o100 != 0 {
		perm = 0o700
	}
	out, err := root.OpenFile(name, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, perm)
	if err != nil {
		return err
	}
	n, err := io.Copy(out, io.LimitReader(from, *left+1))
	if *left -= n; err == nil && *left < 0 {
		err = ErrDamaged
	}
	return errors.Join(err, out.Close())
}
