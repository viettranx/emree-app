package downloads

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"localai/internal/catalogue"
	"localai/internal/netgate"
	"localai/internal/storage"
)

const (
	size   = 200 << 10
	origin = "https://origin.test/0123456789/a.gguf"
	mirror = "https://mirror.test/0123456789/a.gguf"
)

func content(seed uint64) []byte {
	b := make([]byte, size)
	r := rand.NewChaCha8([32]byte{byte(seed)})
	_, _ = r.Read(b)
	return b
}

func hash(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

// site is one address: what it serves and how it misbehaves.
type site struct {
	data   []byte
	tag    string
	status int // answer with this instead
	cut    int // drop the connection after this many bytes, once
	slow   bool
}

type request struct{ url, span, ifRange string }

// world is a test server that answers for all addresses, and the way to it.
type world struct {
	srv *httptest.Server
	mu  sync.Mutex
	at  map[string]*site
	got []request
}

func newWorld(t *testing.T) *world {
	w := &world{at: map[string]*site{}}
	w.srv = httptest.NewServer(http.HandlerFunc(w.serve))
	t.Cleanup(w.srv.Close)
	return w
}

func (w *world) serve(rw http.ResponseWriter, r *http.Request) {
	url := r.Header.Get("X-Address")
	w.mu.Lock()
	w.got = append(w.got, request{url, r.Header.Get("Range"), r.Header.Get("If-Range")})
	s := w.at[url]
	if s == nil {
		w.mu.Unlock()
		rw.WriteHeader(404)
		return
	}
	now := *s
	s.cut = 0
	w.mu.Unlock()
	switch {
	case now.status != 0:
		rw.WriteHeader(now.status)
		return
	case now.cut > 0:
		rw.Header().Set("ETag", now.tag)
		rw.Header().Set("Content-Length", fmt.Sprint(len(now.data)))
		_, _ = rw.Write(now.data[:now.cut])
		_ = http.NewResponseController(rw).Flush()
		panic(http.ErrAbortHandler)
	case now.slow:
		rw.Header().Set("ETag", now.tag)
		rw.Header().Set("Content-Length", fmt.Sprint(len(now.data)))
		_, _ = rw.Write(now.data[:size/2])
		_ = http.NewResponseController(rw).Flush()
		<-r.Context().Done()
		return
	}
	rw.Header().Set("ETag", now.tag)
	http.ServeContent(rw, r, "", time.Time{}, bytes.NewReader(now.data))
}

func (w *world) Get(ctx context.Context, p netgate.Purpose, url string, headers map[string]string) (int, map[string][]string, io.ReadCloser, error) {
	if p != netgate.Model {
		return 0, nil, nil, netgate.ErrRefused
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, w.srv.URL, nil)
	if err != nil {
		return 0, nil, nil, err
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	req.Header.Set("X-Address", url)
	res, err := w.srv.Client().Do(req)
	if err != nil {
		return 0, nil, nil, err
	}
	return res.StatusCode, res.Header, res.Body, nil
}

func (w *world) requests() []request {
	w.mu.Lock()
	defer w.mu.Unlock()
	return append([]request(nil), w.got...)
}

func model(id string, files ...catalogue.File) catalogue.Model {
	for i := range files {
		files[i].Revision = "0123456789"
		if files[i].Part == "" {
			files[i].Part = "main"
		}
	}
	return catalogue.Model{ID: id, Files: files, Status: catalogue.Provisional,
		Licence: catalogue.Licence{SPDX: "MIT", ReadFrom: "test", CheckedBy: "test", CheckedOn: "2026-01-01", CommercialUse: true}}
}

func file(name string, data []byte, url string, mirrors ...string) catalogue.File {
	return catalogue.File{Name: name, URL: url, Mirrors: mirrors, Size: int64(len(data)), SHA256: hash(data)}
}

type app struct {
	*Manager
	t      *testing.T
	store  *storage.Store
	events chan Progress
	folder string
}

func start(t *testing.T, dir string, w *world, models ...catalogue.Model) *app {
	st, err := storage.Open(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}
	a := &app{t: t, store: st, events: make(chan Progress, 1000)}
	a.Manager = New(Options{Store: st, Net: w, Catalogue: func() *catalogue.List { return &catalogue.List{Models: models} },
		Folder: func() string { return a.folder }, OriginFirst: func() bool { return false }, MinFree: func() int64 { return 0 },
		Emit: func(p Progress) { a.events <- p }, Retry: []time.Duration{time.Millisecond, time.Millisecond, time.Millisecond, time.Millisecond}, Tick: 5 * time.Millisecond})
	t.Cleanup(func() { _ = st.Close() })
	return a
}

// run works in the background and returns a function that stops it like a closing app.
func (a *app) run() (stop func()) {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { defer close(done); _ = a.Run(ctx) }()
	stop = sync.OnceFunc(func() { cancel(); <-done })
	a.t.Cleanup(stop)
	return stop
}

func (a *app) wait(id string, s State) Progress {
	a.t.Helper()
	limit := time.After(10 * time.Second)
	for {
		select {
		case p := <-a.events:
			if p.ID == id && p.State == s {
				return p
			}
			if p.State == Failed {
				a.t.Fatalf("waiting for %s: failed with %s", s, p.Code)
			}
		case <-limit:
			a.t.Fatalf("no %s", s)
		}
	}
}

func (a *app) check(id string, want []byte) {
	a.t.Helper()
	b, err := os.ReadFile(filepath.Join(a.store.Dir, "models", id, "a.gguf"))
	if err != nil || !bytes.Equal(b, want) {
		a.t.Fatalf("the file is wrong: %d bytes, %v", len(b), err)
	}
	if left, _ := filepath.Glob(filepath.Join(a.store.Dir, "models", "*", "*.part")); len(left) > 0 {
		a.t.Fatal("left behind:", left)
	}
	list, err := a.Installed(context.Background())
	if err != nil || len(list) != 1 || !list[0].Present || list[0].Model != id {
		a.t.Fatal(list, err)
	}
	if open, err := a.List(context.Background()); err != nil || len(open) != 0 {
		a.t.Fatal(open, err)
	}
}

func TestResumeAfterADroppedConnection(t *testing.T) {
	w, data := newWorld(t), content(1)
	w.at[origin] = &site{data: data, tag: `"one"`, cut: size / 2}
	a := start(t, t.TempDir(), w, model("m", file("a.gguf", data, origin)))
	a.run()
	if err := a.Start(t.Context(), "m"); err != nil {
		t.Fatal(err)
	}
	if p := a.wait("m", Done); p.Done != size || p.Total != size {
		t.Error(p)
	}
	a.check("m", data)
	got := w.requests()
	if len(got) != 2 || got[0].span != "" || !strings.HasPrefix(got[1].span, "bytes=") || got[1].span == "bytes=0-" || got[1].ifRange != `"one"` {
		t.Error(got)
	}
}

func TestAChangedFileIsNotJoinedToTheOldPart(t *testing.T) {
	w, old, data := newWorld(t), content(1), content(2)
	w.at[origin] = &site{data: old, tag: `"old"`, slow: true}
	a := start(t, t.TempDir(), w, model("m", file("a.gguf", data, origin)))
	a.run()
	if err := a.Start(t.Context(), "m"); err != nil {
		t.Fatal(err)
	}
	for a.wait("m", Running).Done < size/2 {
	}
	if err := a.Pause(t.Context(), "m"); err != nil {
		t.Fatal(err)
	}
	a.wait("m", Paused)
	w.mu.Lock()
	w.at[origin] = &site{data: data, tag: `"new"`}
	w.mu.Unlock()
	if err := a.Resume(t.Context(), "m"); err != nil {
		t.Fatal(err)
	}
	a.wait("m", Done)
	a.check("m", data)
	if got := w.requests(); len(got) != 2 || got[1].span == "" || got[1].ifRange != `"old"` {
		t.Error(got) // asked to go on, and the server sent the whole new file
	}
}

func TestAWrongHashTriesTheOtherSourceOnce(t *testing.T) {
	data, bad := content(1), content(2)
	t.Run("second is good", func(t *testing.T) {
		w := newWorld(t)
		w.at[mirror], w.at[origin] = &site{data: bad, tag: `"b"`}, &site{data: data, tag: `"g"`}
		a := start(t, t.TempDir(), w, model("m", file("a.gguf", data, origin, mirror)))
		a.run()
		if err := a.Start(t.Context(), "m"); err != nil {
			t.Fatal(err)
		}
		a.wait("m", Done)
		a.check("m", data)
		if got := w.requests(); len(got) != 2 || got[0].url != mirror || got[1].url != origin || got[1].span != "" {
			t.Error(got)
		}
	})
	t.Run("both are bad", func(t *testing.T) {
		w := newWorld(t)
		w.at[mirror], w.at[origin] = &site{data: bad, tag: `"b"`}, &site{data: bad, tag: `"b"`}
		a := start(t, t.TempDir(), w, model("m", file("a.gguf", data, origin, mirror)))
		a.run()
		if err := a.Start(t.Context(), "m"); err != nil {
			t.Fatal(err)
		}
		if p := a.wait("m", Failed); p.Code != HashMismatch {
			t.Error(p)
		}
		if left, _ := filepath.Glob(filepath.Join(a.store.Dir, "models", "m", "*")); len(left) > 0 {
			t.Error("a wrong file was kept:", left)
		}
		if got := w.requests(); len(got) != 2 {
			t.Error(got)
		}
	})
}

func TestSourceSwitchKeepsThePart(t *testing.T) {
	w, data := newWorld(t), content(1)
	w.at[mirror], w.at[origin] = &site{data: data, tag: `"m"`, cut: size / 2}, &site{data: data, tag: `"o"`}
	a := start(t, t.TempDir(), w, model("m", file("a.gguf", data, origin, mirror)))
	inner := a.o.Emit
	a.o.Emit = func(p Progress) {
		if p.State == Waiting { // the mirror goes down after the first half
			w.mu.Lock()
			w.at[mirror].status = 503
			w.mu.Unlock()
		}
		inner(p)
	}
	a.run()
	if err := a.Start(t.Context(), "m"); err != nil {
		t.Fatal(err)
	}
	a.wait("m", Done)
	a.check("m", data)
	got := w.requests()
	if last := got[len(got)-1]; last.url != origin || last.span == "" || last.span == "bytes=0-" || last.ifRange != "" {
		t.Error(got)
	}
}

func TestRetriesEnd(t *testing.T) {
	w, data := newWorld(t), content(1)
	w.at[origin] = &site{status: 503}
	a := start(t, t.TempDir(), w, model("m", file("a.gguf", data, origin)))
	a.run()
	if err := a.Start(t.Context(), "m"); err != nil {
		t.Fatal(err)
	}
	if p := a.wait("m", Failed); p.Code != ServerBusy {
		t.Error(p)
	}
	if got := w.requests(); len(got) != 5 {
		t.Errorf("%d tries", len(got))
	}
}

func TestResumeAfterReopening(t *testing.T) {
	w, data, dir := newWorld(t), content(1), t.TempDir()
	w.at[origin] = &site{data: data, tag: `"one"`, slow: true}
	mod := model("m", file("a.gguf", data, origin))
	a := start(t, dir, w, mod)
	stop := a.run()
	if err := a.Start(t.Context(), "m"); err != nil {
		t.Fatal(err)
	}
	for a.wait("m", Running).Done < size/2 {
	}
	stop()
	if err := a.store.Close(); err != nil {
		t.Fatal(err)
	}
	w.mu.Lock()
	w.at[origin].slow = false
	w.mu.Unlock()

	a = start(t, dir, w, mod)
	if list, err := a.List(t.Context()); err != nil || len(list) != 1 || list[0].State != Queued || list[0].Done != size/2 {
		t.Fatal(list, err)
	}
	a.run()
	a.wait("m", Done)
	a.check("m", data)
	if got := w.requests(); len(got) != 2 || got[1].span != fmt.Sprintf("bytes=%d-", size/2) {
		t.Error(got)
	}
}

func TestDiskTooSmall(t *testing.T) {
	w, data := newWorld(t), content(1)
	a := start(t, t.TempDir(), w, model("m", file("a.gguf", data, origin)))
	a.free = func(string) (int64, error) { return size + size/10 - 1, nil }
	var full *SpaceError
	if err := a.Start(t.Context(), "m"); !errors.As(err, &full) || !errors.Is(err, storage.ErrNoSpace) || full.Need != size+size/10 {
		t.Fatal(err)
	}
	if list, _ := a.List(t.Context()); len(list) != 0 || len(w.requests()) != 0 {
		t.Error("something was started", list)
	}
}

func TestOnlyCheckedEntriesAndSafeNames(t *testing.T) {
	w, data := newWorld(t), content(1)
	open := model("open", file("a.gguf", data, origin))
	open.Unverified = []string{"memory"}
	a := start(t, t.TempDir(), w, open, model("up", file("../../evil.gguf", data, origin)), model("..", file("a.gguf", data, origin)),
		model("abs", file("/tmp/evil.gguf", data, origin)), model("win", file(`..\evil.gguf`, data, origin)))
	for _, id := range []string{"open", "up", "..", "abs", "win", "none"} {
		if err := a.Start(t.Context(), id); !errors.Is(err, ErrNotListed) {
			t.Errorf("%s gave %v", id, err)
		}
	}
	// A link inside the models folder must not lead out either.
	out := t.TempDir()
	a = start(t, t.TempDir(), w, model("m", file("a.gguf", data, origin)))
	w.at[origin] = &site{data: data, tag: `"one"`}
	if err := os.MkdirAll(filepath.Join(a.store.Dir, "models"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(out, filepath.Join(a.store.Dir, "models", "m")); err != nil {
		t.Skip("no links on this system")
	}
	a.run()
	if err := a.Start(t.Context(), "m"); err != nil {
		t.Fatal(err)
	}
	if p := a.wait("m", Failed); p.Code != CannotWrite {
		t.Error(p)
	}
	if items, _ := os.ReadDir(out); len(items) != 0 {
		t.Error("written outside:", items)
	}
}

func TestImport(t *testing.T) {
	w, data, vision := newWorld(t), content(1), content(3)[:1000]
	v := file("v.gguf", vision, origin)
	v.Part = "vision"
	a := start(t, t.TempDir(), w, model("m-q4", file("a.gguf", data, origin), v), model("m-q8", file("a.gguf", content(4), origin), v))
	usb := t.TempDir()
	put := func(name string, b []byte) {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(usb, name)), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(usb, name), b, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	put("same size.gguf", content(9))
	put("other.gguf", []byte("x"))
	if res, err := a.ImportFolder(t.Context(), usb); !errors.Is(err, ErrNothingKnown) || res.Unknown != 2 {
		t.Fatal(res, err)
	}
	put("sub/any name.bin", data)
	put("sub/v.gguf", vision)
	res, err := a.ImportFolder(t.Context(), usb)
	if err != nil || len(res.Models) != 1 || res.Models[0] != "m-q4" || res.Unknown != 2 {
		t.Fatal(res, err)
	}
	list, err := a.Installed(t.Context())
	if err != nil || len(list) != 2 || !list[0].Present || !list[1].Present || list[0].Source != "import" {
		t.Fatal(list, err)
	}

	// The other level only needs its main file, and removing one model keeps the shared file.
	w.at[origin] = &site{data: content(4), tag: `"q8"`}
	a.run()
	if err := a.Start(t.Context(), "m-q8"); err != nil {
		t.Fatal(err)
	}
	a.wait("m-q8", Done)
	if got := w.requests(); len(got) != 1 {
		t.Error(got)
	}
	if err := a.Remove(t.Context(), "m-q4"); err != nil {
		t.Fatal(err)
	}
	if list, err := a.Installed(t.Context()); err != nil || len(list) != 2 || !list[0].Present || !list[1].Present {
		t.Error(list, err)
	}
}

func TestCancelAndMovingTheFolder(t *testing.T) {
	w, data := newWorld(t), content(1)
	w.at[origin] = &site{data: data, tag: `"one"`}
	w.at[mirror] = &site{data: content(2), tag: `"two"`, slow: true}
	a := start(t, t.TempDir(), w, model("m", file("a.gguf", data, origin)), model("n", file("a.gguf", content(2), mirror)))
	a.run()
	if err := a.Start(t.Context(), "m"); err != nil {
		t.Fatal(err)
	}
	a.wait("m", Done)
	if err := a.Start(t.Context(), "n"); err != nil {
		t.Fatal(err)
	}
	for a.wait("n", Running).Done < size/2 {
	}
	if err := a.Pause(t.Context(), "n"); err != nil {
		t.Fatal(err)
	}
	disk := t.TempDir()
	save := func(dir string) error { a.folder = dir; return nil }
	if err := a.UseFolder(t.Context(), filepath.Join(a.store.Dir, "logs"), save); err == nil {
		t.Error("a folder inside the data was taken")
	}
	if err := a.UseFolder(t.Context(), disk, save); err != nil {
		t.Fatal(err)
	}
	list, err := a.Installed(t.Context())
	if err != nil || len(list) != 1 || !list[0].Present || filepath.Dir(filepath.Dir(list[0].Path)) != disk {
		t.Fatal(list, err)
	}
	if st, err := os.Stat(filepath.Join(disk, "n", "a.gguf.part")); err != nil || st.Size() != size/2 {
		t.Error("the unfinished file did not come along:", err)
	}
	if left, _ := filepath.Glob(filepath.Join(a.store.Dir, "models", "*", "*")); len(left) != 0 {
		t.Error("left behind:", left)
	}
	if err := a.Cancel(t.Context(), "n"); err != nil {
		t.Fatal(err)
	}
	if left, _ := filepath.Glob(filepath.Join(disk, "n*")); len(left) != 0 {
		t.Error("left behind:", left)
	}
	// An unplugged disk is not replaced by an empty folder.
	a.folder = filepath.Join(disk, "gone")
	if err := a.Start(t.Context(), "n"); !errors.Is(err, ErrFolderMissing) {
		t.Error(err)
	}
}
