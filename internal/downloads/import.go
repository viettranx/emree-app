package downloads

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"slices"
	"strings"
	"time"

	"localai/internal/catalogue"
)

// Limits for looking through a folder the person picked, which may be a whole disk.
const (
	importDepth = 4
	importItems = 20000
)

// ErrNothingKnown means no file in the folder is in the catalogue.
var ErrNothingKnown = errors.New("no file in this folder is in the catalogue")

// Imported says what an import did.
type Imported struct {
	Models  []string `json:"models"`  // the ones that got files
	Unknown int      `json:"unknown"` // model files that are not in the catalogue and were left alone
}

type wanted struct {
	mod  *catalogue.Model
	file catalogue.File
}

// ImportFolder copies model files from a folder or USB stick. Names do not matter: a file is taken only when its hash is in the catalogue.
func (m *Manager) ImportFolder(ctx context.Context, dir string) (Imported, error) {
	res := Imported{Models: []string{}}
	from, err := os.OpenRoot(dir)
	if err != nil {
		return res, ErrFolderMissing
	}
	defer from.Close()
	found, unknown, err := m.search(ctx, from)
	res.Unknown = unknown
	if err != nil {
		return res, err
	}
	if len(found) == 0 {
		return res, ErrNothingKnown
	}

	defer m.exclusive()()
	root, target, err := m.open()
	if err != nil {
		return res, err
	}
	defer root.Close()
	var todo []wanted
	need := int64(0)
	for _, w := range m.choose(found) {
		have, err := m.installed(ctx, root, w.mod.ID, w.file)
		if err != nil {
			return res, err
		}
		if !have {
			todo = append(todo, w)
			need += w.file.Size
		}
		if !slices.Contains(res.Models, w.mod.ID) {
			res.Models = append(res.Models, w.mod.ID)
		}
	}
	if need > 0 {
		if err := m.room(target, need, need); err != nil {
			return res, err
		}
	}
	for _, w := range todo {
		if err := m.importOne(ctx, from, found[w.file.SHA256], root, w); err != nil {
			return res, err
		}
	}
	for _, id := range res.Models {
		if rows, err := m.rows(ctx, id); err == nil && len(rows) == 0 {
			size := m.o.Catalogue().Find(id).Size()
			m.o.Emit(Progress{ID: id, Done: size, Total: size, State: Done})
		} else {
			m.report(ctx, id)
		}
	}
	return res, nil
}

func (m *Manager) importOne(ctx context.Context, from *os.Root, src string, root *os.Root, w wanted) error {
	if same, err := m.sameFile(ctx, root, w.file); err != nil {
		return err
	} else if same != "" {
		return m.record(ctx, w.mod.ID, w.file, same, "import")
	}
	var last time.Time
	part, final := partOf(w.mod.ID, w.file.Name), path.Join(w.mod.ID, w.file.Name)
	err := copyFile(ctx, from, src, root, part, w.file.SHA256, func(n int64) {
		if time.Since(last) >= m.o.Tick {
			last = time.Now()
			m.o.Emit(Progress{ID: w.mod.ID, Done: n, Total: w.file.Size, State: Importing})
		}
	})
	if err != nil {
		return fmt.Errorf("copy a model file: %w", err)
	}
	if err := root.Rename(part, final); err != nil {
		return err
	}
	return m.record(ctx, w.mod.ID, w.file, final, "import")
}

// search returns the path of each listed file by its hash. Links are not followed.
func (m *Manager) search(ctx context.Context, from *os.Root) (found map[string]string, unknown int, err error) {
	listed := map[string]int64{}
	l := m.o.Catalogue()
	for i := range l.Models {
		if mod := m.model(l.Models[i].ID); mod != nil {
			for _, f := range mod.Files {
				listed[f.SHA256] = f.Size
			}
		}
	}
	found, seen := map[string]string{}, 0
	err = fs.WalkDir(from.FS(), ".", func(p string, d fs.DirEntry, err error) error {
		if cerr := ctx.Err(); cerr != nil {
			return cerr
		}
		if err != nil {
			if p == "." {
				return err
			}
			return fs.SkipDir // a folder that cannot be read does not spoil the rest
		}
		if seen++; seen > importItems {
			return fs.SkipAll
		}
		if d.IsDir() {
			if p != "." && strings.Count(p, "/") >= importDepth-1 {
				return fs.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		// Hashing is slow, so only files with a listed size are read.
		size := sizeOf(from, p)
		for _, s := range listed {
			if s != size {
				continue
			}
			sum, err := hashOf(ctx, from, p)
			if err != nil {
				return err
			}
			if listed[sum] == size {
				found[sum] = p
				return nil
			}
			break
		}
		if slices.Contains([]string{".gguf", ".onnx", ".safetensors"}, strings.ToLower(path.Ext(p))) {
			unknown++
		}
		return nil
	})
	return found, unknown, err
}

// choose says which models get the found files. A file that several models share goes to those whose main file is there as well.
func (m *Manager) choose(found map[string]string) []wanted {
	var out, rest []wanted
	used := map[string]bool{}
	l := m.o.Catalogue()
	for i := range l.Models {
		mod := m.model(l.Models[i].ID)
		if mod == nil {
			continue
		}
		main := slices.ContainsFunc(mod.Files, func(f catalogue.File) bool { return f.Part == "main" && found[f.SHA256] != "" })
		for _, f := range mod.Files {
			switch {
			case found[f.SHA256] == "":
			case main:
				out = append(out, wanted{mod, f})
				used[f.SHA256] = true
			default:
				rest = append(rest, wanted{mod, f})
			}
		}
	}
	for _, w := range rest {
		if !used[w.file.SHA256] {
			used[w.file.SHA256] = true
			out = append(out, w)
		}
	}
	return out
}
