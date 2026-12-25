package storage

import (
	"crypto/rand"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// Scratch is a file in the cache for work that is not finished. Other programs of the system may write it by its Path.
type Scratch struct{ Path string }

var (
	scratchShape = regexp.MustCompile(`^sound-[0-9A-Za-z]+\.wav$`)
	namedShape   = regexp.MustCompile(`^named-[0-9A-Za-z]+\.[0-9a-z]{1,8}$`)
)

// Scratch names the unfinished sound of a job. The file does not have to exist.
func (s *Store) Scratch(id string) (Scratch, error) {
	name := "sound-" + id + ".wav"
	if !scratchShape.MatchString(name) {
		return Scratch{}, wrap("name a scratch file", os.ErrInvalid)
	}
	dir := CacheDir(s.Dir)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return Scratch{}, err
	}
	return Scratch{filepath.Join(dir, name)}, nil
}

// Open opens the file for reading.
func (s Scratch) Open() (*os.File, error) { return os.Open(s.Path) }

// Write puts what comes from r into the file.
func (s Scratch) Write(r io.Reader) error {
	f, err := os.OpenFile(s.Path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	_, err = io.Copy(f, r)
	return errors.Join(err, f.Close())
}

// Remove deletes the file, if there is one.
func (s Scratch) Remove() { _ = os.Remove(s.Path) }

// Named gives a file of the data folder a second name with an ending such as ".mov" until done is called: the decoders of the system go by the ending. The content is there only once where the disk allows that.
func (s *Store) Named(rel, ending string) (p string, done func(), err error) {
	name := "named-" + rand.Text() + strings.ToLower(ending)
	if !namedShape.MatchString(name) || !filepath.IsLocal(filepath.FromSlash(rel)) {
		return "", nil, wrap("name a file", os.ErrInvalid)
	}
	dir := CacheDir(s.Dir)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", nil, err
	}
	from, to := filepath.Join(s.Dir, filepath.FromSlash(rel)), Scratch{filepath.Join(dir, name)}
	if os.Link(from, to.Path) != nil {
		f, err := os.Open(from)
		if err != nil {
			return "", nil, err
		}
		defer f.Close()
		if err := to.Write(f); err != nil {
			to.Remove()
			return "", nil, err
		}
	}
	return to.Path, to.Remove, nil
}

// SweepScratch deletes the scratch files of all jobs but the given ones, and all second names. Call it when no job runs.
func (s *Store) SweepScratch(keep []string) {
	items, _ := os.ReadDir(CacheDir(s.Dir))
	for _, it := range items {
		if n := it.Name(); namedShape.MatchString(n) || scratchShape.MatchString(n) && !slices.Contains(keep, strings.TrimSuffix(strings.TrimPrefix(n, "sound-"), ".wav")) {
			_ = os.Remove(filepath.Join(CacheDir(s.Dir), n))
		}
	}
}
