// Package vcruntime looks after the Visual C++ libraries of Windows. The engines need them, and a fresh Windows may not have them.
// Microsoft's own installer puts them there; Windows asks the person first.
package vcruntime

import (
	"context"
	"errors"
	"path"
	"path/filepath"
	"runtime"
	"sync"
	"time"

	"localai/internal/fetch"
	"localai/internal/storage"
)

var (
	// ErrFetch means the installer did not arrive whole.
	ErrFetch = errors.New("the Visual C++ installer could not be fetched")
	// ErrInstall means that the libraries are still not there.
	ErrInstall = errors.New("the Visual C++ libraries were not installed")
)

// least is the version of the compiler that the engines were built with. Older libraries can end them without a word.
const least = 14<<16 | 44

const tick = 200 * time.Millisecond

// installerFor returns that of version 14.52, which Microsoft signed. The one for ARM brings libraries that x64 programs can use too.
func installerFor(arch string) fetch.File {
	const from = "https://download.visualstudio.microsoft.com/download/pr/c5d455ba-0384-409f-a5c4-c8faba4b0205/"
	if arch == "arm64" {
		return fetch.File{
			Address: from + "D7396DB95BE3A5F0BC93E02BD915C856081DD5FED9F231A7065F26C57F60ADAC/VC_redist.arm64.exe",
			Size:    11967216,
			SHA256:  "d7396db95be3a5f0bc93e02bd915c856081dd5fed9f231a7065f26c57f60adac",
		}
	}
	return fetch.File{
		Address: from + "7ACA0477C32519E54D888102ECF02495C8C05F83D61858A73BF75958DDC29835/VC_redist.x64.exe",
		Size:    18863152,
		SHA256:  "7aca0477c32519e54d888102ecf02495c8c05f83d61858a73bf75958ddc29835",
	}
}

// State is where the installation is.
type State string

const (
	Idle       State = ""
	Fetching   State = "fetching"
	Installing State = "installing"
	Failed     State = "failed"
	Refused    State = "refused" // the person or the system said no
	Restart    State = "restart" // in use after the next start of the computer
)

// Status is what the page shows.
type Status struct {
	Missing bool  `json:"missing"` // never on other systems
	State   State `json:"state"`
	Size    int64 `json:"size"` // of the download in bytes
	Done    int64 `json:"done"`
}

// Tool finds and installs the libraries.
type Tool struct {
	store *storage.Store
	net   fetch.Getter
	file  fetch.File
	// have returns the version of the oldest of the libraries as major<<16 | minor, and 0 when one is not there.
	have func() uint32
	// run starts the installer and returns its exit code.
	run func(program string) (int, error)

	mu    sync.Mutex
	state State
	done  int64
}

func New(store *storage.Store, net fetch.Getter) *Tool {
	return &Tool{store: store, net: net, file: installerFor(runtime.GOARCH), have: installed, run: install}
}

// Missing says whether the engines cannot run because of the libraries.
func (t *Tool) Missing() bool { return t.have() < least }

func (t *Tool) Status() Status {
	missing := t.Missing()
	t.mu.Lock()
	defer t.mu.Unlock()
	return Status{Missing: missing, State: t.state, Size: t.file.Size, Done: t.done}
}

const program = "engines/vcruntime/vc_redist.exe"

// Fetch gets the installer. It returns false when there is nothing to do or it is under way already. seen is called a few times a second.
func (t *Tool) Fetch(ctx context.Context, seen func(Status)) (bool, error) {
	if !t.Missing() {
		return false, nil
	}
	t.mu.Lock()
	if t.state == Fetching || t.state == Installing {
		t.mu.Unlock()
		return false, nil
	}
	t.state, t.done = Fetching, 0
	t.mu.Unlock()
	err := t.fetch(ctx, seen)
	if err != nil {
		t.to(Failed)
		if errors.Is(err, fetch.Err) {
			err = errors.Join(ErrFetch, err)
		}
		return false, err
	}
	t.to(Installing)
	return true, nil
}

func (t *Tool) fetch(ctx context.Context, seen func(Status)) error {
	root, err := t.store.Root()
	if err != nil {
		return err
	}
	defer root.Close()
	if err := root.MkdirAll(path.Dir(program), 0o700); err != nil {
		return err
	}
	last := time.Now()
	err = t.file.To(ctx, t.net, root, program, func(n int) {
		t.mu.Lock()
		t.done += int64(n)
		t.mu.Unlock()
		if time.Since(last) >= tick {
			last = time.Now()
			seen(t.Status())
		}
	})
	if err != nil {
		_ = root.RemoveAll(path.Dir(program))
	}
	return err
}

func (t *Tool) to(s State) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.state = s
}

// Run starts the installer that Fetch got, and returns when it has ended. It has no way to stop: an installer that is cut off leaves a broken system.
func (t *Tool) Run() error {
	code, err := t.run(filepath.Join(t.store.Dir, filepath.FromSlash(program)))
	if root, err := t.store.Root(); err == nil {
		_ = root.RemoveAll(path.Dir(program))
		_ = root.Close()
	}
	state := Failed
	switch {
	case !t.Missing(): // whatever it said
		state = Idle
	case err != nil:
	case code == 3010: // files were in use
		state = Restart
	case code == 1602 || code == 1223 || code == 5:
		state = Refused
	}
	t.to(state)
	if state == Failed || state == Refused {
		return errors.Join(ErrInstall, err)
	}
	return nil
}
