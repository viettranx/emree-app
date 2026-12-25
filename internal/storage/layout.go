package storage

import (
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
)

// Kind groups the app's own files the way the person sees them.
type Kind string

const (
	Models     Kind = "models"
	Recordings Kind = "recordings"
	Pictures   Kind = "pictures"
	Results    Kind = "results"
	Database   Kind = "database"
	Logs       Kind = "logs"
	Others     Kind = "others"
)

const cacheName = "cache"

// CacheDir is where things are kept that can be made again at any time.
func CacheDir(dir string) string { return filepath.Join(dir, cacheName) }

// layout is every file the app makes in the data folder. Measuring and deleting look at nothing else, so a new kind of file must be added here.
// A key that ends in "/" is a folder, and the pattern says which files inside it are the app's.
var layout = map[string]struct {
	kind   Kind
	inside *regexp.Regexp
}{
	dbName:              {Database, nil},
	dbName + "-wal":     {Database, nil},
	dbName + "-shm":     {Database, nil},
	dbName + "-journal": {Database, nil},
	dbName + ".restore": {Database, nil},
	"backups/":          {Database, regexp.MustCompile(`^app-\d{4}-[0-9.-]+\.db(-wal|-shm|-journal)?$`)},
	"models/":           {Models, regexp.MustCompile(`^[^/]+/.+`)},
	"recordings/":       {Recordings, regexp.MustCompile(`^[^/]+/(mic|system)\.wav$`)},
	"images/":           {Pictures, regexp.MustCompile(`^\d{4}-\d{2}/[^/]+$`)},
	"fashion/":          {Pictures, regexp.MustCompile(`^(assets|outfits|renders|clips)/.+`)},
	"speak/":            {Results, regexp.MustCompile(`^[0-9A-Z]+(-\d+)*\.wav$`)},
	"runs/":             {Results, regexp.MustCompile(`^[^/]+/(input|work|output)/.+`)},
	"flows/":            {Results, regexp.MustCompile(`^[0-9a-f]{2}/[0-9a-f]{64}(\.tmp)?$`)},
	"logs/":             {Logs, regexp.MustCompile(`^app\.log(\.\d+)?$`)},
	"support/":          {Logs, regexp.MustCompile(`^support-[0-9-]+\.zip$`)},
	"engines/":          {Others, regexp.MustCompile(`^[^/]+/[^/]+/.+`)},
	"bots/":             {Others, regexp.MustCompile(`^[^/]+/avatar\.png$`)},
	cacheName + "/":     {Others, regexp.MustCompile(`^(wazero-[^/]+/[0-9a-f]+|sound-[0-9A-Za-z]+\.wav)$`)},
	"catalogue/":        {Others, regexp.MustCompile(`.`)},
	"lan/":              {Others, regexp.MustCompile(`.`)},
}

type ownFile struct {
	rel  string // with "/"
	kind Kind
	st   fs.FileInfo
}

// contents is what a data folder holds. Links are listed and never followed.
type contents struct {
	files   []ownFile
	dirs    []string // a folder comes before the ones inside it
	foreign []string // not made by the app
	links   []string // links and other things that are neither a file nor a folder
	unread  []string
}

func scan(root *os.Root) (contents, error) {
	var c contents
	items, err := fs.ReadDir(root.FS(), ".")
	if err != nil {
		return c, err
	}
	for _, it := range items {
		name := it.Name()
		if name == erasing {
			continue // looked after by Erase
		}
		file, isFile := layout[name]
		dir, isDir := layout[name+"/"]
		if !isFile && !isDir {
			c.foreign = append(c.foreign, name)
			continue
		}
		st, err := root.Lstat(name)
		switch {
		case errors.Is(err, fs.ErrNotExist): // gone since the listing
		case err != nil:
			c.unread = append(c.unread, name)
		case isDir && st.IsDir():
			c.walk(root, name, name, dir.kind, dir.inside)
		case isFile && st.Mode().IsRegular():
			c.files = append(c.files, ownFile{name, file.kind, st})
		case !st.IsDir() && !st.Mode().IsRegular():
			c.links = append(c.links, name)
		default:
			c.foreign = append(c.foreign, name)
		}
	}
	return c, nil
}

func (c *contents) walk(root *os.Root, top, dir string, kind Kind, inside *regexp.Regexp) {
	items, err := fs.ReadDir(root.FS(), dir)
	if err != nil {
		c.unread = append(c.unread, dir)
		return
	}
	c.dirs = append(c.dirs, dir)
	for _, it := range items {
		rel := path.Join(dir, it.Name())
		st, err := root.Lstat(rel)
		switch {
		case errors.Is(err, fs.ErrNotExist):
		case err != nil:
			c.unread = append(c.unread, rel)
		case st.IsDir():
			c.walk(root, top, rel, kind, inside)
		case !st.Mode().IsRegular():
			c.links = append(c.links, rel)
		case inside.MatchString(strings.TrimPrefix(rel, top+"/")):
			c.files = append(c.files, ownFile{rel, kind, st})
		default:
			c.foreign = append(c.foreign, rel)
		}
	}
}

// Sizes returns the bytes of each kind in a data folder.
func Sizes(dir string) (map[Kind]int64, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	c, err := scan(root)
	if err != nil {
		return nil, err
	}
	if len(c.unread) > 0 {
		return nil, wrap("measure the data folder", fs.ErrPermission)
	}
	out := map[Kind]int64{}
	for _, f := range c.files {
		out[f.kind] += f.st.Size()
	}
	return out, nil
}
