// Package pykit puts a Python program together from parts that arrive with the models that need it.
package pykit

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"

	"localai/internal/catalogue"
	"localai/internal/downloads"
	"localai/internal/hardware"
	"localai/internal/storage"
	"localai/internal/unpack"
)

// Files is what the kit needs from the downloads.
type Files interface {
	Installed(ctx context.Context) ([]downloads.Installed, error)
	Open(ctx context.Context, model, file string) (*os.File, error)
}

// Kit unpacks a program once for all models that share it.
type Kit struct {
	Store *storage.Store
	Files Files
	// Folder is where the program goes, in the data folder.
	Folder string
	// Mark is a file that is there once the program is complete.
	Mark string
	// Most is how many bytes all parts may have unpacked.
	Most int64

	mu sync.Mutex
}

// Here says whether every file that comes with a model is on the disk.
func (k *Kit) Here(ctx context.Context, m *catalogue.Model) (bool, error) {
	dirs, err := k.Dirs(ctx, m)
	return dirs != nil, err
}

// Dirs returns the folders with the files of a model, or nothing while one is missing. There may be several, because models share files.
func (k *Kit) Dirs(ctx context.Context, m *catalogue.Model) (dirs []string, err error) {
	list, err := k.Files.Installed(ctx)
	if err != nil {
		return nil, err
	}
	have := map[string]string{}
	for _, i := range list {
		if i.Model == m.ID && i.Present {
			have[i.File] = i.Path
		}
	}
	for _, f := range m.Files {
		if have[f.Name] == "" {
			return nil, nil
		}
		if dir := filepath.Dir(have[f.Name]); !isProgram(f.Part) && !slices.Contains(dirs, dir) {
			dirs = append(dirs, dir)
		}
	}
	return dirs, nil
}

func isProgram(part string) bool { return slices.Contains(parts, part) }

// Python comes before the packages, which go into it.
var parts = []string{"engine", "python", "package"}

// Home is the folder of the program in the data folder.
func (k *Kit) Home(m *catalogue.Model) string { return path.Join(k.Folder, m.Engine) }

// Dir is the same as a full path.
func (k *Kit) Dir(m *catalogue.Model) string {
	return filepath.Join(k.Store.Dir, filepath.FromSlash(k.Home(m)))
}

// Python is the full path of the interpreter.
func (k *Kit) Python(m *catalogue.Model) string {
	return filepath.Join(k.Dir(m), filepath.FromSlash(Interpreter))
}

// Ready says whether the program is unpacked.
func (k *Kit) Ready(m *catalogue.Model) bool {
	st, err := os.Stat(filepath.Join(k.Dir(m), filepath.FromSlash(k.Mark)))
	return err == nil && st.Mode().IsRegular()
}

// Unpack puts the program together. It does nothing when that was done before.
func (k *Kit) Unpack(ctx context.Context, m *catalogue.Model) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.Ready(m) {
		return nil
	}
	root, err := k.Store.Root()
	if err != nil {
		return err
	}
	defer root.Close()
	if err := root.RemoveAll(k.Folder); err != nil { // an older version, or one that was not finished
		return err
	}
	part := k.Home(m) + ".part"
	if err := k.unpack(ctx, root, part, m); err != nil {
		return errors.Join(err, root.RemoveAll(k.Folder))
	}
	return root.Rename(part, k.Home(m))
}

func (k *Kit) unpack(ctx context.Context, data *os.Root, dir string, m *catalogue.Model) error {
	if err := data.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	root, err := data.OpenRoot(dir) // nothing in a part can reach further than this folder
	if err != nil {
		return err
	}
	defer root.Close()
	left := k.Most
	packages := ""
	for _, kind := range parts {
		for _, f := range m.Files {
			if f.Part != kind {
				continue
			}
			if err := k.part(ctx, root, f, m.ID, packages, &left); err != nil {
				return fmt.Errorf("%s: %w", f.Name, err)
			}
		}
		if kind == "python" {
			found, err := fs.Glob(root.FS(), "python/lib/python3.*/site-packages")
			if len(found) == 0 && err == nil { // as Python for Windows has it
				found, err = fs.Glob(root.FS(), "python/Lib/site-packages")
			}
			if err != nil || len(found) != 1 {
				return unpack.ErrDamaged
			}
			packages = found[0]
		}
	}
	return nil
}

func (k *Kit) part(ctx context.Context, root *os.Root, f catalogue.File, model, packages string, left *int64) error {
	in, err := k.Files.Open(ctx, model, f.Name)
	if err != nil {
		return err
	}
	defer in.Close()
	switch f.Part {
	case "engine":
		return unpack.Tar(ctx, root, in, "app", left)
	case "python":
		return unpack.Tar(ctx, root, in, "python", left)
	default:
		return unpack.Zip(ctx, root, in, f.Size, left, func(name string) string { return path.Join(packages, name) })
	}
}

// Remove deletes the unpacked program. The caller makes sure that it does not run.
func (k *Kit) Remove() error {
	k.mu.Lock()
	defer k.mu.Unlock()
	root, err := k.Store.Root()
	if err != nil {
		return err
	}
	defer root.Close()
	return root.RemoveAll(k.Folder)
}

// System is what a program has to fit.
type System struct{ OS, Version, Arch string }

// Here is the system that the app runs on.
func Here() System { return System{runtime.GOOS, hardware.SystemVersion(), runtime.GOARCH} }

func (s System) runs(r catalogue.Requires) bool {
	return r.OS == s.OS && r.Arch == s.Arch && (r.MinOS == "" || slices.Compare(numbers(s.Version), numbers(r.MinOS)) >= 0)
}

// numbers reads 14.6.1. Whatever is not a number counts as 0.
func numbers(version string) (out []int) {
	for _, part := range strings.Split(version, ".") {
		n, _ := strconv.Atoi(part)
		out = append(out, n)
	}
	return out
}

// Find returns the models for a system whose program is of a kind and that do the work, or all of the kind when role is empty.
func Find(l *catalogue.List, kind, role string, on System) (out []*catalogue.Model) {
	for i := range l.Models {
		m := &l.Models[i]
		if e := l.Engine(m.Engine); e != nil && e.Kind == kind && on.runs(e.Requires) && m.Downloadable() && (role == "" || slices.Contains(m.Roles, role)) {
			out = append(out, m)
		}
	}
	return out
}
