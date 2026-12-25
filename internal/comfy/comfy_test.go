package comfy

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"localai/internal/catalogue"
	"localai/internal/downloads"
	"localai/internal/llm"
	"localai/internal/pykit"
	"localai/internal/storage"
)

type shelf struct {
	dir  string
	list []downloads.Installed
}

func (s *shelf) Installed(context.Context) ([]downloads.Installed, error) { return s.list, nil }
func (s *shelf) Open(_ context.Context, _, file string) (*os.File, error) {
	return os.Open(filepath.Join(s.dir, file))
}

func tarball(t *testing.T, name, text string) []byte {
	t.Helper()
	var b bytes.Buffer
	z := gzip.NewWriter(&b)
	w := tar.NewWriter(z)
	if err := w.WriteHeader(&tar.Header{Name: name, Mode: 0o755, Size: int64(len(text)), Typeflag: tar.TypeReg}); err != nil {
		t.Fatal(err)
	}
	_, _ = w.Write([]byte(text))
	if err := errors.Join(w.Close(), z.Close()); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func wheel(t *testing.T, name string) []byte {
	t.Helper()
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	w, err := z.Create(name)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = w.Write([]byte("x"))
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestKit(t *testing.T) {
	st, err := storage.Open(t.Context(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	s := &shelf{dir: t.TempDir()}
	m := &catalogue.Model{ID: "h3", Engine: "comfy-1"}
	add := func(part string, data []byte) {
		m.Files = append(m.Files, catalogue.File{Name: part, Part: part, Size: int64(len(data))})
		if err := os.WriteFile(filepath.Join(s.dir, part), data, 0o600); err != nil {
			t.Fatal(err)
		}
		s.list = append(s.list, downloads.Installed{Model: m.ID, File: part, Path: filepath.Join(s.dir, part), Present: true})
	}
	add("engine", tarball(t, "ComfyUI-abc/main.py", "main"))
	add("python", tarball(t, "python/lib/python3.13/site-packages/README", "x"))
	add("package", wheel(t, "torch/__init__.py"))
	add("main", []byte("model"))
	kit := New(st, s)

	if _, err := kit.Launch(t.Context(), []*catalogue.Model{m}); !errors.Is(err, llm.ErrNoEngine) {
		t.Error("started before it was unpacked", err)
	}
	if err := kit.Unpack(t.Context(), m); err != nil {
		t.Fatal(err)
	}
	l, err := kit.Launch(t.Context(), []*catalogue.Model{m})
	if err != nil {
		t.Fatal(err)
	}
	var places map[string]map[string]string
	if b, _ := os.ReadFile(filepath.Join(l.Home, "extra_model_paths.yaml")); json.Unmarshal(b, &places) != nil || places["app"]["vae"] != s.dir {
		t.Errorf("the engine does not find the models: %s", b)
	}
	if _, err := os.Stat(filepath.Join(l.Home, "../python/lib/python3.13/site-packages/torch/__init__.py")); err != nil {
		t.Error(err)
	}
	s.list[3].Present = false
	if _, err := kit.Launch(t.Context(), []*catalogue.Model{m}); !errors.Is(err, llm.ErrNoEngine) {
		t.Error("started without a model", err)
	}
	if err := kit.Remove(); err != nil || kit.Ready(m) {
		t.Error("still there", err)
	}

	add("package", wheel(t, "../../../../../../../escaped"))
	m.Files = append(m.Files[:2], m.Files[4])
	if err := kit.Unpack(t.Context(), m); err == nil || kit.Ready(m) {
		t.Error("it wrote outside", err)
	}
}

func TestListed(t *testing.T) {
	b, err := os.ReadFile("../../catalogue/catalogue.json")
	if err != nil {
		t.Fatal(err)
	}
	l, err := catalogue.Parse(b, "9.9.9")
	if err != nil {
		t.Fatal(err)
	}
	for _, system := range []string{"linux", "windows"} {
		for _, role := range []string{"fashion", "image_gen"} {
			if n := len(pykit.Find(l, Kind, role, pykit.System{OS: system, Arch: "amd64"})); n != 1 {
				t.Error(role, "is offered", n, "times on", system)
			}
		}
		if n := len(pykit.Find(l, Kind, "image_edit", pykit.System{OS: system, Arch: "amd64"})); n != 2 { // alone and with the outfits
			t.Error("editing is offered", n, "times on", system)
		}
	}
	if pykit.Find(l, Kind, "", pykit.System{OS: "darwin", Arch: "arm64"}) != nil {
		t.Error("offered on the wrong system")
	}
	if text, err := Terms(); err != nil || strings.Count(text, "MiniMax H3") < 2 {
		t.Error("the terms are missing", err)
	}
}
