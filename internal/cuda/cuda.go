// Package cuda brings the CUDA build of the usual engine to computers with an NVIDIA card. The packages of the app only hold the Vulkan one,
// which is small and runs on cards of every maker, and which does the work until this one is there.
package cuda

import (
	"context"
	"errors"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"localai/internal/fetch"
	"localai/internal/hardware"
	"localai/internal/netgate"
	"localai/internal/storage"
	"localai/internal/unpack"
)

const (
	folder      = "engines/cuda" // in the data folder
	leastDriver = 580            // for every CUDA 13
	leastCard   = 0x1e00         // the first Turing card on the PCI bus. CUDA 13 dropped what came before, and NVIDIA's numbers only go up
	maxContent  = 3 << 30        // bytes of all parts unpacked; they have about 900 MB
	tick        = 200 * time.Millisecond
)

// State is where the engine is on its way.
type State string

const (
	None      State = ""
	Fetching  State = "fetching"
	Preparing State = "preparing"
	Ready     State = "ready"
	Failed    State = "failed"
	NoRoom    State = "no_room" // on the disk
)

// Status is what the page shows.
type Status struct {
	State State `json:"state"`
	Size  int64 `json:"size"` // of the download in bytes
	Done  int64 `json:"done"`
}

// Kit fetches the engine once and knows where it is.
type Kit struct {
	store *storage.Store
	net   fetch.Getter
	files []fetch.File
	// check is the last test before the engine is used: whether it lists an NVIDIA card.
	check func(ctx context.Context, binary string) error

	mu    sync.Mutex
	state State
	done  int64
	off   bool // see Refuse
}

// New looks whether the engine is there already.
func New(store *storage.Store, net fetch.Getter, check func(ctx context.Context, binary string) error) *Kit {
	k := &Kit{store: store, net: net, files: builds[runtime.GOOS+"/"+runtime.GOARCH], check: check}
	if st, err := os.Stat(k.binary()); len(k.files) > 0 && err == nil && st.Mode().IsRegular() {
		k.state = Ready
	}
	return k
}

func (k *Kit) binary() string {
	return filepath.Join(k.store.Dir, filepath.FromSlash(path.Join(folder, version, program)))
}

// Suits says whether the card in use is an NVIDIA one that this engine is made for.
func (k *Kit) Suits(p hardware.Profile) bool {
	i := slices.IndexFunc(p.GPUs, func(g hardware.GPU) bool { return g.ID == p.GPU })
	if len(k.files) == 0 || p.GPU == "" || i < 0 || p.GPUs[i].Vendor != hardware.NVIDIA {
		return false
	}
	major, _, _ := strings.Cut(p.GPUs[i].Driver, ".")
	driver, _ := strconv.Atoi(major)
	parts := strings.Split(p.GPUs[i].ID, "-") // 10de-2684-0
	if len(parts) < 2 {
		return false
	}
	card, err := strconv.ParseUint(parts[1], 16, 32)
	return err == nil && card >= leastCard && driver >= leastDriver
}

// Refuse gives the work back to the engine in the package until the app starts again, for example when the card was taken out.
func (k *Kit) Refuse() {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.off = true
}

// Path is the program to run, or empty while the one in the package has to do the work.
func (k *Kit) Path() string {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.state != Ready || k.off {
		return ""
	}
	return k.binary()
}

func (k *Kit) Status() Status {
	k.mu.Lock()
	defer k.mu.Unlock()
	s := Status{State: k.state, Done: k.done}
	if k.off {
		s.State = None
	}
	for _, f := range k.files {
		s.Size += f.Size
	}
	return s
}

func (k *Kit) to(s State) {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.state = s
}

// Fetch downloads the engine, checks it and puts it in its place. It does nothing when it is there or on its way.
// A part that arrived whole is kept when the next one fails. seen is called a few times a second, and once at the end.
func (k *Kit) Fetch(ctx context.Context, seen func(Status)) error {
	k.mu.Lock()
	if len(k.files) == 0 || k.state == Fetching || k.state == Preparing || k.state == Ready {
		k.mu.Unlock()
		return nil
	}
	k.state, k.done = Fetching, 0
	k.mu.Unlock()
	seen(k.Status())
	err := k.fetch(ctx, seen)
	switch {
	case err == nil:
		k.to(Ready)
	case ctx.Err() != nil, errors.Is(err, netgate.ErrOffline): // the person wants it so
		k.to(None)
	case errors.Is(err, storage.ErrNoSpace):
		k.to(NoRoom)
	default:
		k.to(Failed)
	}
	seen(k.Status())
	return err
}

func (k *Kit) fetch(ctx context.Context, seen func(Status)) error {
	root, err := k.store.Root()
	if err != nil {
		return err
	}
	defer root.Close()
	parts, made := path.Join(folder, "parts-"+version), path.Join(folder, version+".part")
	if err := k.tidy(root, path.Base(parts)); err != nil {
		return err
	}
	if err := root.MkdirAll(parts, 0o700); err != nil {
		return err
	}
	if free, err := storage.FreeSpace(k.store.Dir); err == nil && free < 4*k.Status().Size { // the packed parts, what is in them, and some room for the person
		return storage.ErrNoSpace
	}
	last := time.Now()
	for _, f := range k.files {
		name := path.Join(parts, path.Base(f.Address))
		if st, err := root.Stat(name); err == nil && st.Size() == f.Size { // it was checked before it got this name
			k.arrived(f.Size)
			continue
		}
		err := f.To(ctx, k.net, root, name+".part", func(n int) {
			k.arrived(int64(n))
			if time.Since(last) >= tick {
				last = time.Now()
				seen(k.Status())
			}
		})
		if err == nil {
			err = root.Rename(name+".part", name)
		}
		if err != nil {
			return errors.Join(err, root.RemoveAll(name+".part"))
		}
	}
	k.to(Preparing)
	seen(k.Status())
	if err := k.unpack(ctx, root, parts, made); err != nil {
		if ctx.Err() == nil {
			err = errors.Join(err, root.RemoveAll(folder))
		}
		return err
	}
	if err := k.check(ctx, filepath.Join(k.store.Dir, filepath.FromSlash(path.Join(made, program)))); err != nil {
		if ctx.Err() == nil {
			err = errors.Join(err, root.RemoveAll(made)) // the parts stay, for after a new driver
		}
		return err
	}
	if err := root.Rename(made, path.Join(folder, version)); err != nil {
		return err
	}
	_ = root.RemoveAll(parts) // what is left goes with the next version
	return nil
}

func (k *Kit) arrived(n int64) {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.done += n
}

// tidy removes older versions and what was not finished.
func (k *Kit) tidy(root *os.Root, keep string) error {
	dir, err := root.Open(folder)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}
	names, err := dir.Readdirnames(-1)
	err = errors.Join(err, dir.Close())
	for _, n := range names {
		if n != keep {
			err = errors.Join(err, root.RemoveAll(path.Join(folder, n)))
		}
	}
	return err
}

func (k *Kit) unpack(ctx context.Context, data *os.Root, parts, to string) error {
	if err := data.MkdirAll(to, 0o700); err != nil {
		return err
	}
	root, err := data.OpenRoot(to) // nothing in a part can reach further than this folder
	if err != nil {
		return err
	}
	defer root.Close()
	left := int64(maxContent)
	for _, f := range k.files {
		name := path.Base(f.Address)
		in, err := data.Open(path.Join(parts, name))
		if err != nil {
			return err
		}
		if strings.HasSuffix(name, ".zip") {
			err = unpack.Zip(ctx, root, in, f.Size, &left, path.Base)
		} else {
			err = unpack.Tar(ctx, root, in, ".", &left)
		}
		if err = errors.Join(err, in.Close()); err != nil {
			return err
		}
	}
	// The part that shares a model over the network stays out: it has a known flaw, and the app does not use it.
	for _, name := range []string{"ggml-rpc.dll", "libggml-rpc.so"} {
		if err := root.RemoveAll(name); err != nil {
			return err
		}
	}
	return nil
}
