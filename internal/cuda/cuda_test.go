package cuda

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"localai/internal/fetch"
	"localai/internal/hardware"
	"localai/internal/netgate"
	"localai/internal/storage"
)

func TestSuits(t *testing.T) {
	k := &Kit{files: []fetch.File{{}}}
	card := func(vendor, id, driver string) hardware.Profile {
		return hardware.Profile{GPU: id, GPUs: []hardware.GPU{{ID: "8086-1-0", Vendor: hardware.Intel}, {ID: id, Vendor: vendor, Driver: driver}}}
	}
	for _, c := range []struct {
		name, vendor, id, driver string
		want                     bool
	}{
		{"RTX 4090", hardware.NVIDIA, "10de-2684-0", "591.44", true},
		{"RTX 2060", hardware.NVIDIA, "10de-1f08-0", "580.95.05", true},
		{"GTX 1650", hardware.NVIDIA, "10de-1f82-0", "580.65", true},
		{"GTX 1080 Ti", hardware.NVIDIA, "10de-1b06-0", "580.65", false},
		{"TITAN V", hardware.NVIDIA, "10de-1d81-0", "580.65", false},
		{"an old driver", hardware.NVIDIA, "10de-2684-0", "572.83", false},
		{"no driver", hardware.NVIDIA, "10de-2684-0", "", false},
		{"another maker", hardware.AMD, "1002-744c-0", "600", false},
	} {
		if got := k.Suits(card(c.vendor, c.id, c.driver)); got != c.want {
			t.Error(c.name, got)
		}
	}
	if k.Suits(hardware.Profile{}) || (&Kit{}).Suits(card(hardware.NVIDIA, "10de-2684-0", "591.44")) {
		t.Error("no card, or no build for this system")
	}
}

type net map[string][]byte

func (n net) Get(_ context.Context, _ netgate.Purpose, url string, _ map[string]string) (int, map[string][]string, io.ReadCloser, error) {
	b, ok := n[url]
	if !ok {
		return 0, nil, nil, errors.New("no network")
	}
	n[url+" asked"] = nil
	return 200, nil, io.NopCloser(bytes.NewReader(b)), nil
}

func packed(t *testing.T, names ...string) []byte {
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for _, n := range names {
		w, err := z.Create(n)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write([]byte(n))
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestFetch(t *testing.T) {
	st, err := storage.Open(t.Context(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	engine, library := packed(t, program, "ggml-cuda.dll", "ggml-rpc.dll"), packed(t, "cublas64_13.dll")
	file := func(url string, b []byte) fetch.File {
		sum := sha256.Sum256(b)
		return fetch.File{Address: url, Size: int64(len(b)), SHA256: hex.EncodeToString(sum[:])}
	}
	files := []fetch.File{file("https://x/engine.zip", engine), file("https://x/library.zip", library)}
	old := filepath.Join(st.Dir, filepath.FromSlash(folder), "b1", program)
	if err := os.MkdirAll(filepath.Dir(old), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(old, nil, 0o700); err != nil {
		t.Fatal(err)
	}

	web := net{"https://x/engine.zip": engine}
	var fits error
	k := New(st, web, func(context.Context, string) error { return fits })
	k.files, k.state = files, None
	var states []State
	seen := func(s Status) {
		if len(states) == 0 || states[len(states)-1] != s.State {
			states = append(states, s.State)
		}
	}
	if err := k.Fetch(t.Context(), seen); !errors.Is(err, fetch.Err) || k.Status().State != Failed || k.Path() != "" {
		t.Fatal(err, k.Status())
	}
	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Error("an old version stays", err)
	}

	// The part that arrived is not fetched again. An engine that does not see the card is not used.
	web["https://x/library.zip"] = library
	delete(web, "https://x/engine.zip")
	fits = errors.New("no card")
	if err := k.Fetch(t.Context(), seen); !errors.Is(err, fits) || k.Path() != "" {
		t.Fatal(err)
	}
	fits = nil
	if err := k.Fetch(t.Context(), seen); err != nil {
		t.Fatal(err)
	}
	if want := []State{Fetching, Failed, Fetching, Preparing, Failed, Fetching, Preparing, Ready}; !slices.Equal(states, want) {
		t.Error(states)
	}
	if s := k.Status(); s.Done != s.Size {
		t.Error(s)
	}
	here := filepath.Dir(k.Path())
	for name, want := range map[string]bool{program: true, "ggml-cuda.dll": true, "cublas64_13.dll": true, "ggml-rpc.dll": false} {
		if _, err := os.Stat(filepath.Join(here, name)); (err == nil) != want {
			t.Error(name, err)
		}
	}
	if left, _ := os.ReadDir(filepath.Dir(here)); len(left) != 1 {
		t.Error("something is left", left)
	}
	k.Refuse()
	if k.Path() != "" || k.Status().State != None {
		t.Error("it is still used")
	}
}

// Both engines have to be the same release: the arguments and the model files are tried with that one.
func TestSameReleaseAsThePackages(t *testing.T) {
	list, err := os.ReadFile(filepath.Join("..", "..", "scripts", "engines.txt"))
	if err != nil {
		t.Fatal(err)
	}
	for line := range strings.Lines(string(list)) {
		if strings.Contains(line, "/llama.cpp/") && !strings.Contains(line, "/"+version+"/") {
			t.Error(line)
		}
	}
	for system, files := range builds {
		for _, f := range files {
			if f.Size == 0 || len(f.SHA256) != 64 || !strings.HasPrefix(path.Base(f.Address), "llama-") && !strings.HasPrefix(path.Base(f.Address), "cudart-") {
				t.Error(system, f)
			}
		}
	}
}

// The real files have several hundred megabytes, so this only runs when it is asked for.
func TestTheRealFiles(t *testing.T) {
	dir := os.Getenv("LOCALAI_TRY_CUDA")
	if dir == "" {
		t.Skip("set LOCALAI_TRY_CUDA to an empty folder")
	}
	st, err := storage.Open(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	k := New(st, netgate.New(st.DB, func() bool { return false }, netgate.Known), func(context.Context, string) error { return nil })
	if err := k.Fetch(t.Context(), func(Status) {}); err != nil || k.Path() == "" {
		t.Fatal(err, k.Status())
	}
	t.Log(k.Path())
}
