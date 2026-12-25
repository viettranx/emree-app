// Package ffmpeg finds the FFmpeg of this computer, or fetches one when the person asks for it. It reads the recordings that the decoder of the system does not know.
package ffmpeg

import (
	"compress/gzip"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"sync"
	"time"

	"localai/internal/fetch"
	"localai/internal/storage"
)

var (
	// ErrBusy means it is being fetched already.
	ErrBusy = errors.New("ffmpeg is being fetched already")
	// ErrNoBuild means there is none for this kind of computer.
	ErrNoBuild = errors.New("no ffmpeg for this kind of computer")
	// ErrFetch means it did not arrive whole.
	ErrFetch = errors.New("ffmpeg could not be fetched")
)

const (
	maxProgram = 256 << 20 // bytes; the biggest build has about 80 MB
	tick       = 200 * time.Millisecond
)

type build struct {
	File   string `json:"file"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
}

//go:embed builds.json
var buildsJSON []byte

var known = func() (k struct {
	Version string           `json:"version"`
	From    string           `json:"from"`
	Builds  map[string]build `json:"builds"`
}) {
	if err := json.Unmarshal(buildsJSON, &k); err != nil {
		panic(err)
	}
	return k
}()

// places are where the package managers of a system put FFmpeg. The folders of PATH are not searched: any program could stand there.
var places = map[string][]string{
	"darwin": {"/opt/homebrew/bin/ffmpeg", "/usr/local/bin/ffmpeg"},
	"linux":  {"/usr/bin/ffmpeg", "/usr/local/bin/ffmpeg"},
}[runtime.GOOS]

// patterns are such places with a version or a source in the name of a folder. They are looked up each time, because the person may install FFmpeg while the app runs.
var patterns = func() (all []string) {
	if runtime.GOOS != "windows" {
		return nil
	}
	add := func(base string, below ...string) {
		if filepath.IsAbs(base) {
			all = append(all, filepath.Join(append([]string{base}, below...)...))
		}
	}
	const winget = "*.FFmpeg*_Microsoft.Winget.Source_*"
	local, _ := os.UserCacheDir()
	home, _ := os.UserHomeDir()
	add(local, "Microsoft", "WinGet", "Packages", winget, "*", "bin", "ffmpeg.exe")
	add(os.Getenv("ProgramFiles"), "WinGet", "Packages", winget, "*", "bin", "ffmpeg.exe")
	// The program itself and not the small one in the folder bin of Chocolatey: that one only starts it, and ending it could leave FFmpeg running.
	add(os.Getenv("ProgramData"), "chocolatey", "lib", "ffmpeg*", "tools", "*", "bin", "ffmpeg.exe")
	add(home, "scoop", "apps", "ffmpeg*", "current", "bin", "ffmpeg.exe")
	add(os.Getenv("ProgramData"), "scoop", "apps", "ffmpeg*", "current", "bin", "ffmpeg.exe")
	return all
}()

// Status is what the page shows about FFmpeg.
type Status struct {
	Ready    bool  `json:"ready"`
	Fetching bool  `json:"fetching"`
	Size     int64 `json:"size"` // of the download in bytes; 0 when there is none for this computer
	Done     int64 `json:"done"`
}

// Tool is the FFmpeg of the app.
type Tool struct {
	store *storage.Store
	rel   string // in the data folder, with "/"
	net   fetch.Getter
	b     build

	mu   sync.Mutex
	stop context.CancelFunc // nil while nothing is fetched
	done int64
}

// New keeps a fetched program in the folder engines of the data folder.
func New(store *storage.Store, net fetch.Getter) *Tool {
	name := "ffmpeg"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	return &Tool{store: store, rel: path.Join("engines", "ffmpeg", known.Version, name), net: net, b: known.Builds[runtime.GOOS+"/"+runtime.GOARCH]}
}

// Path is the program to run, or empty when there is none. The one the app fetched and checked goes first.
func (t *Tool) Path() string {
	if own := first([]string{filepath.Join(t.store.Dir, filepath.FromSlash(t.rel))}); own != "" {
		return own
	}
	return Installed()
}

// Installed is the program that a package manager put on this computer, or empty.
func Installed() string {
	all := slices.Clone(places)
	for _, p := range patterns {
		found, _ := filepath.Glob(p) // it only fails for a broken pattern
		all = append(all, found...)
	}
	return first(all)
}

func first(all []string) string {
	if i := slices.IndexFunc(all, func(p string) bool {
		st, err := os.Stat(p)
		return err == nil && st.Mode().IsRegular()
	}); i >= 0 {
		return all[i]
	}
	return ""
}

func (t *Tool) Status() Status {
	t.mu.Lock()
	defer t.mu.Unlock()
	return Status{Ready: t.Path() != "", Fetching: t.stop != nil, Size: t.b.Size, Done: t.done}
}

// Stop ends a fetch in progress. Nothing of it stays.
func (t *Tool) Stop() {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.stop != nil {
		t.stop()
	}
}

// Fetch downloads the program for this computer and puts it in its place after the check. seen is called a few times a second.
func (t *Tool) Fetch(ctx context.Context, seen func(Status)) error {
	if t.b.File == "" {
		return ErrNoBuild
	}
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	t.mu.Lock()
	if t.stop != nil {
		t.mu.Unlock()
		return ErrBusy
	}
	t.stop, t.done = stop, 0
	t.mu.Unlock()
	defer func() {
		t.mu.Lock()
		t.stop, t.done = nil, 0
		t.mu.Unlock()
	}()
	root, err := t.store.Root()
	if err != nil {
		return err
	}
	defer root.Close()
	if err := root.MkdirAll(path.Dir(t.rel), 0o700); err != nil {
		return err
	}
	if free, err := storage.FreeSpace(t.store.Dir); err == nil && free < 5*t.b.Size { // the packed one, and the program in it
		return storage.ErrNoSpace
	}
	packed, program := t.rel+".gz.part", t.rel+".part"
	defer root.Remove(packed)
	defer root.Remove(program)
	if err := t.download(ctx, root, packed, seen); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return err
	}
	if err := unpack(root, packed, program); err != nil {
		return err
	}
	return root.Rename(program, t.rel)
}

func (t *Tool) download(ctx context.Context, root *os.Root, to string, seen func(Status)) error {
	last := time.Now()
	err := fetch.File{Address: known.From + t.b.File, Size: t.b.Size, SHA256: t.b.SHA256}.To(ctx, t.net, root, to, func(n int) {
		t.mu.Lock()
		t.done += int64(n)
		t.mu.Unlock()
		if time.Since(last) >= tick {
			last = time.Now()
			seen(t.Status())
		}
	})
	if errors.Is(err, fetch.Err) {
		return errors.Join(ErrFetch, err)
	}
	return err
}

func unpack(root *os.Root, from, to string) error {
	in, err := root.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	z, err := gzip.NewReader(in)
	if err != nil {
		return errors.Join(ErrFetch, err)
	}
	out, err := root.OpenFile(to, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o700)
	if err != nil {
		return err
	}
	n, err := io.Copy(out, io.LimitReader(z, maxProgram+1))
	if err == nil && n > maxProgram {
		err = ErrFetch
	}
	return errors.Join(err, out.Sync(), out.Close())
}
