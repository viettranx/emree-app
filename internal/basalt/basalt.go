// Package basalt puts Basalt together, a second engine that is faster on NVIDIA Blackwell cards. Its parts arrive with the model that needs it.
package basalt

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"

	"localai/internal/catalogue"
	"localai/internal/hardware"
	"localai/internal/storage"
	"localai/internal/unpack"
)

const (
	folder     = "engines/basalt" // in the data folder
	maxContent = 4 << 30          // bytes of all parts unpacked; they have about 1.2 GB
	leastCard  = 15 << 30         // a card sold with 16 GB shows a little less
)

// The name is the only thing every source tells about the generation of a card.
var blackwell = regexp.MustCompile(`(?i)\bblackwell\b|\brtx 50[5-9]0\b`)

// Suits says whether an engine pack is made for the card in use. Basalt itself has the last word, once it is here.
func Suits(p hardware.Profile, e *catalogue.Engine) bool {
	if e == nil || e.Kind != "basalt" || e.Requires.OS != p.OS.System || e.Requires.Arch != p.Arch {
		return false
	}
	i := slices.IndexFunc(p.GPUs, func(g hardware.GPU) bool { return g.ID == p.GPU })
	if p.GPU == "" || i < 0 {
		return false
	}
	g := p.GPUs[i]
	have := numbers(g.Driver)
	// The first drivers of the 615 branch make every reply repeat itself without end.
	looping := slices.Compare(have, []int{615}) >= 0 && slices.Compare(have, []int{615, 71, 9}) < 0
	return g.Vendor == hardware.NVIDIA && blackwell.MatchString(g.Name) && g.Memory.Total >= leastCard &&
		len(have) > 0 && slices.Compare(have, numbers(e.Requires.MinDriver)) >= 0 && !looping
}

// numbers reads 580.95.05. Anything else gives nothing.
func numbers(version string) []int {
	var out []int
	for s := range strings.SplitSeq(version, ".") {
		n, err := strconv.Atoi(s)
		if err != nil {
			return nil
		}
		out = append(out, n)
	}
	return out
}

// layout says where the parts go. Basalt looks for them in other places on Windows.
type layout struct{ program, python, packages, library string }

func layoutOf(e *catalogue.Engine) layout {
	if e.Requires.OS == "windows" {
		return layout{"bin/basalt.exe", ".venv/Scripts", ".venv/Scripts/Lib/site-packages", "bin"}
	}
	return layout{"bin/basalt", ".venv", ".venv/lib/python3.*/site-packages", "lib"}
}

// Kit unpacks the engine once and remembers where it is.
type Kit struct {
	store *storage.Store
	open  func(ctx context.Context, model, file string) (*os.File, error)
	check func(ctx context.Context, binary string) error
	mu    sync.Mutex
}

// New takes the way to open an installed file and the last test before the engine is used.
func New(store *storage.Store, open func(ctx context.Context, model, file string) (*os.File, error), check func(ctx context.Context, binary string) error) *Kit {
	return &Kit{store: store, open: open, check: check}
}

// Binary returns the program. The first time it unpacks the parts that came with the model, which takes some seconds.
func (k *Kit) Binary(ctx context.Context, e *catalogue.Engine, model string) (string, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	root, err := k.store.Root()
	if err != nil {
		return "", err
	}
	defer root.Close()
	home := path.Join(folder, e.ID)
	program := layoutOf(e).program
	binary := filepath.Join(k.store.Dir, filepath.FromSlash(path.Join(home, program)))
	if st, err := root.Stat(path.Join(home, program)); err == nil && st.Mode().IsRegular() {
		return binary, nil
	}
	if err := root.RemoveAll(folder); err != nil { // an older version, or one that was not finished
		return "", err
	}
	part := home + ".part"
	if err := k.unpack(ctx, root, part, e, model); err != nil {
		return "", errors.Join(err, root.RemoveAll(folder))
	}
	if err := k.check(ctx, filepath.Join(k.store.Dir, filepath.FromSlash(path.Join(part, program)))); err != nil {
		return "", errors.Join(err, root.RemoveAll(folder))
	}
	return binary, root.Rename(part, home)
}

// Remove deletes the unpacked engine.
func (k *Kit) Remove() error {
	k.mu.Lock()
	defer k.mu.Unlock()
	root, err := k.store.Root()
	if err != nil {
		return err
	}
	defer root.Close()
	return root.RemoveAll(folder)
}

func (k *Kit) unpack(ctx context.Context, data *os.Root, dir string, e *catalogue.Engine, model string) error {
	if err := data.MkdirAll(path.Join(dir, "home"), 0o700); err != nil {
		return err
	}
	root, err := data.OpenRoot(dir) // nothing in a part can reach further than this folder
	if err != nil {
		return err
	}
	defer root.Close()
	left := int64(maxContent)
	// Python first: the packages go into it.
	for _, kind := range []string{"engine", "python", "library", "package"} {
		for _, f := range e.Files {
			if f.Part != kind {
				continue
			}
			if err := k.part(ctx, root, layoutOf(e), f, model, &left); err != nil {
				return fmt.Errorf("%s: %w", f.Name, err)
			}
		}
	}
	return nil
}

func (k *Kit) part(ctx context.Context, root *os.Root, at layout, f catalogue.File, model string, left *int64) error {
	in, err := k.open(ctx, model, f.Name)
	if err != nil {
		return err
	}
	defer in.Close()
	switch f.Part {
	case "engine":
		if strings.HasSuffix(f.Name, ".zip") {
			return unpack.Zip(ctx, root, in, f.Size, left, func(name string) string {
				_, rest, _ := strings.Cut(name, "/") // the first folder only holds the version
				return rest
			})
		}
		return unpack.Tar(ctx, root, in, ".", left)
	case "python":
		return unpack.Tar(ctx, root, in, at.python, left)
	case "library":
		return unpack.Zip(ctx, root, in, f.Size, left, func(name string) string {
			switch base := path.Base(name); {
			case base == "License.txt", base == "LICENSE": // newer packages call it so
				return path.Join(at.library, "License.txt")
			case strings.HasPrefix(base, "libcublas"), strings.HasPrefix(base, "cublas") && strings.HasSuffix(base, ".dll"):
				return path.Join(at.library, base)
			}
			return ""
		})
	default:
		found, err := fs.Glob(root.FS(), at.packages)
		if err != nil || len(found) != 1 {
			return unpack.ErrDamaged
		}
		return unpack.Zip(ctx, root, in, f.Size, left, func(name string) string { return path.Join(found[0], name) })
	}
}
