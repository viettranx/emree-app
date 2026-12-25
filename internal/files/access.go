package files

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"localai/internal/clock"
	"localai/internal/lang"
)

const (
	oldFolder    = "Bản cũ" // found under its name in both languages
	keepVersions = 5
	stampFormat  = "20060102-150405.000"
)

// Entry is one item of a folder listing.
type Entry struct {
	Name    string `json:"name"`
	Dir     bool   `json:"dir"`
	Size    int64  `json:"size"`
	Outside bool   `json:"outside"` // a link that leads out of the granted folder, or nowhere
}

// Open opens a file in a granted folder for reading. The caller closes it.
func (f *Files) Open(ctx context.Context, grant, rel string) (*os.File, error) {
	root, rel, err := f.enter(ctx, grant, rel, false)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	// Look before opening: opening a pipe would wait forever.
	st, err := root.Stat(rel)
	if err != nil {
		return nil, err
	}
	if !st.Mode().IsRegular() {
		return nil, ErrBadName
	}
	return root.Open(rel)
}

// ReadDir lists a folder without hidden files and without the folder of old versions.
func (f *Files) ReadDir(ctx context.Context, grant, rel string) ([]Entry, error) {
	root, rel, err := f.enter(ctx, grant, rel, false)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	items, err := fs.ReadDir(root.FS(), filepath.ToSlash(rel))
	if err != nil {
		return nil, err
	}
	out := []Entry{}
	for _, it := range items {
		if strings.HasPrefix(it.Name(), ".") || lang.Same(it.Name(), oldFolder) {
			continue
		}
		e := Entry{Name: it.Name(), Dir: it.IsDir()}
		if st, err := root.Stat(filepath.Join(rel, it.Name())); err != nil {
			e.Outside = true
		} else {
			e.Dir, e.Size = st.IsDir(), st.Size()
		}
		out = append(out, e)
	}
	return out, nil
}

// Create writes a new file and returns the path it got: a number is added when the name is taken, so nothing is replaced.
func (f *Files) Create(ctx context.Context, grant, rel string, from io.Reader) (string, error) {
	root, rel, err := f.enter(ctx, grant, rel, true)
	if err != nil {
		return "", err
	}
	defer root.Close()
	return createIn(root, rel, from)
}

func createIn(root *os.Root, rel string, from io.Reader) (string, error) {
	tmp, err := writeTemp(root, rel, from)
	if err != nil {
		return "", err
	}
	defer func() { _ = root.Remove(tmp) }()
	ext := filepath.Ext(rel)
	stem := strings.TrimSuffix(rel, ext)
	for n := 1; n < 10_000; n++ {
		name := rel
		if n > 1 {
			name = fmt.Sprintf("%s (%d)%s", stem, n, ext)
		}
		// Taking the name first makes sure no other program's file is replaced by the rename.
		hold, err := root.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
		if errors.Is(err, fs.ErrExist) {
			continue
		}
		if err != nil {
			return "", err
		}
		_ = hold.Close()
		if err := root.Rename(tmp, name); err != nil {
			_ = root.Remove(name)
			return "", err
		}
		return name, nil
	}
	return "", ErrExists
}

// Replace writes over a file and moves the previous one to the folder of old versions, where the last few are kept.
// The name is taken exactly as it is: a cleaned one could be another file.
func (f *Files) Replace(ctx context.Context, grant, rel string, from io.Reader) error {
	rel, err := cleanPath(rel)
	if err != nil {
		return err
	}
	root, err := f.root(ctx, grant, true)
	if err != nil {
		return err
	}
	defer root.Close()
	st, err := root.Lstat(rel)
	if err != nil {
		return err
	}
	if !st.Mode().IsRegular() { // also a link: replacing it would change a file somewhere else
		return ErrBadName
	}
	tmp, err := writeTemp(root, rel, from)
	if err != nil {
		return err
	}
	defer func() { _ = root.Remove(tmp) }()
	dir, name := filepath.Join(filepath.Dir(rel), lang.T(oldFolder)), filepath.Base(rel)
	if err := root.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	ext := filepath.Ext(name)
	stem := strings.TrimSuffix(name, ext)
	at := func() string { return filepath.Join(dir, stem+"."+clock.Now().Format(stampFormat)+ext) }
	old := at()
	for n := 0; ; n++ { // a fast computer replaces a file twice in one millisecond
		if _, err := root.Lstat(old); err != nil {
			break
		}
		if n == 10 {
			return ErrExists
		}
		time.Sleep(time.Millisecond)
		old = at()
	}
	if err := root.Rename(rel, old); err != nil {
		return err
	}
	if err := root.Rename(tmp, rel); err != nil {
		return errors.Join(err, root.Rename(old, rel))
	}
	pruneOld(root, dir, stem, ext)
	return nil
}

func pruneOld(root *os.Root, dir, stem, ext string) {
	items, err := fs.ReadDir(root.FS(), filepath.ToSlash(dir))
	if err != nil {
		return
	}
	version := regexp.MustCompile(`^` + regexp.QuoteMeta(stem) + `\.\d{8}-\d{6}\.\d{3}` + regexp.QuoteMeta(ext) + `$`)
	var names []string
	for _, it := range items {
		if version.MatchString(it.Name()) {
			names = append(names, it.Name())
		}
	}
	slices.Sort(names)
	for ; len(names) > keepVersions; names = names[1:] {
		_ = root.Remove(filepath.Join(dir, names[0]))
	}
}

// enter opens the grant and checks the path. For writing, the last part becomes a clean file name.
func (f *Files) enter(ctx context.Context, grant, rel string, write bool) (*os.Root, string, error) {
	rel, err := cleanPath(rel)
	if err != nil {
		return nil, "", err
	}
	if write {
		name, err := CleanName(filepath.Base(rel))
		if err != nil {
			return nil, "", err
		}
		rel = filepath.Join(filepath.Dir(rel), name)
	}
	root, err := f.root(ctx, grant, write)
	return root, rel, err
}

// writeTemp writes beside the target, so that the final rename stays on one disk and a crash never leaves half a file under the real name.
func writeTemp(root *os.Root, rel string, from io.Reader) (string, error) {
	tmp := filepath.Join(filepath.Dir(rel), ".localai-"+rand.Text()+".tmp")
	w, err := root.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		return "", err
	}
	_, err = io.Copy(w, from)
	if err == nil {
		err = w.Sync()
	}
	if err = errors.Join(err, w.Close()); err != nil {
		return "", errors.Join(err, root.Remove(tmp))
	}
	return tmp, nil
}

// Locate returns the full path of an existing file in a granted folder, for the system to open it.
func (f *Files) Locate(ctx context.Context, grant, rel string) (string, error) {
	file, err := f.Open(ctx, grant, rel) // checks the grant, and that no link leads outside
	if err != nil {
		return "", err
	}
	defer file.Close()
	return file.Name(), nil
}
