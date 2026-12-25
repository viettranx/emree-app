package storage

import (
	"errors"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"golang.org/x/text/unicode/norm"
)

var (
	// ErrNotOurs means a folder does not hold this app's database, so nothing in it may be removed.
	ErrNotOurs = errors.New("this is not a data folder of the app")
	// ErrShared means a folder the person allowed lies in, around or at the data folder.
	ErrShared = errors.New("an allowed folder overlaps the data folder")
)

// ourTables exist since the first version of the database. Together they tell our database from any other file called app.db.
var ourTables = []string{"schema_migration", "settings", "folder_grant", "net_ledger", "run", "run_step", "artifact"}

// erasing is an empty file that exists from the first removal to the last. It lets the next start finish what was cut off.
const erasing = "erasing"

// Erased says what is still in the data folder after erasing it. Names are relative to it.
type Erased struct {
	Failed []string // the app's own, but could not be removed
	Kept   []string // not made by the app, so left alone
}

// CheckErasable refuses a folder that is not ours or that overlaps a folder the person allowed.
func CheckErasable(dir string, granted []string) error {
	real, err := realDir(dir)
	if err != nil {
		return err
	}
	for _, g := range granted {
		if Overlap(real, g) {
			return ErrShared
		}
	}
	file := filepath.Join(real, dbName)
	if st, err := os.Lstat(file); err != nil || !st.Mode().IsRegular() {
		return errors.Join(ErrNotOurs, err)
	}
	// "immutable" reads the file alone: a stranger's database gets no side files and is not changed.
	db, err := openDB(file, url.Values{"mode": {"ro"}, "immutable": {"1"}})
	if err != nil {
		return err
	}
	defer db.Close()
	for _, t := range ourTables {
		var n int
		if err := db.QueryRow(`SELECT count(*) FROM sqlite_master WHERE type = 'table' AND name = ?`, t).Scan(&n); err != nil || n == 0 {
			return errors.Join(ErrNotOurs, err)
		}
	}
	return nil
}

// Erase removes the app's own files from a closed data folder. Anything else in it stays.
// An error means nothing was removed. When Failed is not empty, FinishErase can be tried again.
func Erase(dir string, granted []string) (Erased, error) {
	if err := CheckErasable(dir, granted); err != nil {
		return Erased{}, err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return Erased{}, err
	}
	defer root.Close()
	f, err := root.OpenFile(erasing, os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return Erased{}, err
	}
	if err := errors.Join(f.Sync(), f.Close()); err != nil {
		return Erased{}, err
	}
	return erase(root, dir)
}

// FinishErase goes on with an erase that was cut off. It does nothing when there is none.
func FinishErase(dir string) (Erased, error) {
	root, err := os.OpenRoot(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return Erased{}, nil
	}
	if err != nil {
		return Erased{}, err
	}
	defer root.Close()
	if st, err := root.Lstat(erasing); errors.Is(err, fs.ErrNotExist) || err == nil && !st.Mode().IsRegular() {
		return Erased{}, nil
	} else if err != nil {
		return Erased{}, err
	}
	return erase(root, dir)
}

func erase(root *os.Root, dir string) (Erased, error) {
	c, err := scan(root)
	if err != nil {
		return Erased{}, err
	}
	out := Erased{Failed: c.unread, Kept: append(c.foreign, c.links...)}
	remove := func(rel string) {
		if err := root.Remove(rel); err != nil && !errors.Is(err, fs.ErrNotExist) {
			out.Failed = append(out.Failed, rel)
		}
	}
	for _, f := range c.files {
		remove(f.rel)
	}
	for _, d := range slices.Backward(c.dirs) {
		stays := func(rel string) bool { return strings.HasPrefix(rel, d+"/") }
		if !slices.ContainsFunc(out.Kept, stays) && !slices.ContainsFunc(out.Failed, stays) {
			remove(d)
		}
	}
	if len(out.Failed) == 0 {
		remove(erasing)
		_ = root.Close()   // Windows removes no folder that is open; closing twice does no harm
		_ = os.Remove(dir) // the system refuses when the folder is not empty
	}
	return out, nil
}

func realDir(dir string) (string, error) {
	if !filepath.IsAbs(dir) {
		return "", ErrOutside
	}
	return filepath.EvalSymlinks(dir)
}

// Overlap reports whether two folders are the same or one lies inside the other.
// Letter case and the way accents are stored are ignored, because most Mac and Windows disks ignore them.
func Overlap(a, b string) bool {
	plain := func(p string) string {
		if real, err := filepath.EvalSymlinks(p); err == nil {
			p = real
		}
		return strings.ToLower(norm.NFC.String(filepath.Clean(p)))
	}
	a, b = plain(a), plain(b)
	in := func(p, dir string) bool {
		rel, err := filepath.Rel(dir, p)
		return err == nil && filepath.IsLocal(rel)
	}
	return in(a, b) || in(b, a)
}
