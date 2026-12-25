// Package update finds a newer version of the app, fetches it and hands it to the system. Nothing is trusted that the release key did not sign.
package update

import (
	"context"
	"errors"
	"io"
	"path"
	"path/filepath"
	"runtime"
	"sync"
	"time"

	"localai/internal/fetch"
	"localai/internal/netgate"
	"localai/internal/storage"
)

var (
	// ErrBusy means a download or an installation is under way.
	ErrBusy = errors.New("an update is under way already")
	// ErrCheck means that it is not known whether there is a newer version.
	ErrCheck = errors.New("the newest version could not be looked up")
	// ErrFetch means the update did not arrive whole.
	ErrFetch = errors.New("the update could not be fetched")
	// ErrInstall means the app is still the old one.
	ErrInstall = errors.New("the update was not installed")
	// ErrNothing means there is no update to fetch or to install.
	ErrNothing = errors.New("there is no update")
)

// State is where the update is.
type State string

const (
	Idle       State = ""
	Fetching   State = "fetching"
	Ready      State = "ready" // fetched and checked; the app has to start again
	Installing State = "installing"
)

// Status is what the page shows.
type Status struct {
	Version string `json:"version"`
	// Newest is empty as long as no newer version is known.
	Newest string `json:"newest"`
	State  State  `json:"state"`
	Size   int64  `json:"size"` // of the download in bytes
	Done   int64  `json:"done"`
	// Itself is false where the person has to fetch the app from its page: in a trial build, or in a folder the app may not change.
	Itself bool `json:"itself"`
	// Trial is a build without a version, which never looks by itself.
	Trial bool `json:"trial"`
}

// Source says where the updates of this app are.
type Source struct {
	Home    string // the page of the project on GitHub, with a slash at the end
	Key     string // the public key, in base64
	Version string // of the running app
}

// Installer puts a fetched file in the place of the running app and starts it once this one has ended.
type Installer interface {
	// Can says whether this copy of the app can be replaced.
	Can() bool
	// Install returns when the app may quit.
	Install(ctx context.Context, file string) error
}

const (
	folder   = "engines/update"
	listMost = 64 << 10
	lookTime = 30 * time.Second
	tick     = 200 * time.Millisecond
)

// Updater does one thing at a time.
type Updater struct {
	source Source
	store  *storage.Store
	net    fetch.Getter
	place  Installer
	system string

	mu     sync.Mutex
	state  State
	newest string
	file   File
	done   int64
	stop   context.CancelFunc
}

// New returns the updater, and removes what an earlier update left.
func New(source Source, store *storage.Store, net fetch.Getter, place Installer) *Updater {
	u := &Updater{source: source, store: store, net: net, place: place, system: runtime.GOOS + "-" + runtime.GOARCH}
	u.clear()
	return u
}

func (u *Updater) clear() {
	if root, err := u.store.Root(); err == nil {
		_ = root.RemoveAll(folder)
		_ = root.Close()
	}
}

func (u *Updater) trial() bool { return !valid(u.source.Version) || u.source.Home == "" }

func (u *Updater) Status() Status {
	trial := u.trial()
	itself := !trial && u.place.Can()
	u.mu.Lock()
	defer u.mu.Unlock()
	return Status{Version: u.source.Version, Newest: u.newest, State: u.state, Size: u.file.Size, Done: u.done, Itself: itself, Trial: trial}
}

// Check looks for a newer version. A list without a good signature counts as no answer.
func (u *Updater) Check(ctx context.Context) error {
	if u.trial() {
		return nil
	}
	u.mu.Lock()
	busy := u.state != Idle
	u.mu.Unlock()
	if busy {
		return nil // what is being fetched is new enough
	}
	ctx, stop := context.WithTimeout(ctx, lookTime)
	defer stop()
	list, err := u.get(ctx, ListName)
	if err != nil {
		return err
	}
	signature, err := u.get(ctx, SignatureName)
	if err != nil {
		return err
	}
	l, err := Read(list, signature, u.source.Key)
	if err != nil {
		return errors.Join(ErrCheck, err)
	}
	file, has := l.Files[u.system]
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.state != Idle {
		return nil
	}
	u.newest, u.file, u.done = "", File{}, 0
	if has && newer(l.Version, u.source.Version) {
		u.newest, u.file = l.Version, file
	}
	return nil
}

func (u *Updater) get(ctx context.Context, name string) ([]byte, error) {
	status, _, body, err := u.net.Get(ctx, netgate.Update, u.source.Home+"releases/latest/download/"+name, nil)
	if errors.Is(err, netgate.ErrOffline) {
		return nil, err
	}
	if err != nil {
		return nil, errors.Join(ErrCheck, err)
	}
	defer body.Close()
	b, err := io.ReadAll(io.LimitReader(body, listMost+1))
	if err != nil || status != 200 || len(b) > listMost {
		return nil, errors.Join(ErrCheck, err)
	}
	return b, nil
}

// Fetch gets the update and checks it. It returns when the update is ready or has failed. seen is called a few times a second.
func (u *Updater) Fetch(ctx context.Context, seen func(Status)) error {
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	u.mu.Lock()
	switch {
	case u.state == Ready:
		u.mu.Unlock()
		return nil
	case u.state != Idle:
		u.mu.Unlock()
		return ErrBusy
	case u.newest == "":
		u.mu.Unlock()
		return ErrNothing
	}
	u.state, u.done, u.stop = Fetching, 0, stop
	file, version := u.file, u.newest
	u.mu.Unlock()

	err := u.fetch(ctx, version, file, seen)
	u.mu.Lock()
	defer u.mu.Unlock()
	u.stop = nil
	u.state = Ready
	if err != nil {
		u.state, u.done = Idle, 0
		if ctx.Err() != nil {
			return context.Canceled
		}
		if errors.Is(err, fetch.Err) {
			err = errors.Join(ErrFetch, err)
		}
	}
	return err
}

func (u *Updater) fetch(ctx context.Context, version string, file File, seen func(Status)) error {
	// The file holds the app packed; next to it there has to be room for the unpacked one and for the old one.
	if free, err := storage.FreeSpace(u.store.Dir); err == nil && free < 5*file.Size {
		return storage.ErrNoSpace
	}
	root, err := u.store.Root()
	if err != nil {
		return err
	}
	defer root.Close()
	if err := root.MkdirAll(folder, 0o700); err != nil {
		return err
	}
	last := time.Now()
	// Of this very version, because another one may have come out since the check.
	from := fetch.File{Address: u.source.Home + "releases/download/v" + version + "/" + file.Name, Size: file.Size, SHA256: file.SHA256, Purpose: netgate.Update}
	err = from.To(ctx, u.net, root, path.Join(folder, file.Name), func(n int) {
		u.mu.Lock()
		u.done += int64(n)
		u.mu.Unlock()
		if time.Since(last) >= tick {
			last = time.Now()
			seen(u.Status())
		}
	})
	if err != nil {
		_ = root.RemoveAll(folder)
	}
	return err
}

// Stop ends the download.
func (u *Updater) Stop() {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.stop != nil {
		u.stop()
	}
}

// Install hands the fetched update to the system. After nil the app has to quit.
func (u *Updater) Install(ctx context.Context) error {
	u.mu.Lock()
	if u.state != Ready {
		u.mu.Unlock()
		return ErrNothing
	}
	u.state = Installing
	name := u.file.Name
	u.mu.Unlock()
	err := u.place.Install(ctx, filepath.Join(u.store.Dir, filepath.FromSlash(folder), name))
	if err != nil {
		u.mu.Lock()
		u.state = Ready
		u.mu.Unlock()
		return errors.Join(ErrInstall, err)
	}
	return nil
}
