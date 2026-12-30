package basalt

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"

	"localai/internal/catalogue"
	"localai/internal/hardware"
	"localai/internal/storage"
)

func TestSuits(t *testing.T) {
	pack := &catalogue.Engine{Kind: "basalt", Requires: catalogue.Requires{OS: "linux", Arch: "amd64", MinDriver: "580.95.05"}}
	card := func(name, driver string, gib int64) hardware.Profile {
		return hardware.Profile{OS: hardware.OS{System: "linux"}, Arch: "amd64", GPU: "a",
			GPUs: []hardware.GPU{{ID: "a", Vendor: hardware.NVIDIA, Name: name, Driver: driver, Memory: hardware.Memory{Total: gib << 30}}}}
	}
	for _, c := range []struct {
		name, driver string
		gib          int64
		want         bool
	}{
		{"NVIDIA GeForce RTX 5090", "580.95.05", 31, true},
		{"NVIDIA GeForce RTX 5060 Ti", "620.73.04", 15, true},
		{"NVIDIA RTX PRO 6000 Blackwell Workstation Edition", "620.73.04", 95, true},
		{"NVIDIA GeForce RTX 5070", "620.73.04", 12, false},
		{"NVIDIA GeForce RTX 4090", "620.73.04", 24, false},
		{"NVIDIA RTX 5000 Ada Generation", "620.73.04", 32, false},
		{"NVIDIA GeForce RTX 5090", "580.65", 31, false},
		{"NVIDIA GeForce RTX 5090", "615.40", 31, false},
		{"NVIDIA GeForce RTX 5090", "615.71.09", 31, true},
		{"NVIDIA GeForce RTX 5090", "", 31, false},
	} {
		if got := Suits(card(c.name, c.driver, c.gib), pack); got != c.want {
			t.Error(c, got)
		}
	}
	mac := card("NVIDIA GeForce RTX 5090", "620.1", 31)
	mac.OS.System = "windows"
	if Suits(mac, pack) || Suits(hardware.Profile{}, pack) || Suits(mac, nil) {
		t.Error("another system, no card or no pack")
	}
}

func tarball(t *testing.T, files map[string]string, link string) []byte {
	var b bytes.Buffer
	z := gzip.NewWriter(&b)
	w := tar.NewWriter(z)
	for name, text := range files {
		if err := w.WriteHeader(&tar.Header{Name: "top/" + name, Size: int64(len(text)), Mode: 0o755, Typeflag: tar.TypeReg}); err != nil {
			t.Fatal(err)
		}
		_, _ = io.WriteString(w, text)
	}
	if link != "" {
		_ = w.WriteHeader(&tar.Header{Name: "top/bin/python", Linkname: link, Typeflag: tar.TypeSymlink})
	}
	_ = w.Close()
	_ = z.Close()
	return b.Bytes()
}

func wheel(files map[string]string) []byte {
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for name, text := range files {
		w, _ := z.Create(name)
		_, _ = io.WriteString(w, text)
	}
	_ = z.Close()
	return b.Bytes()
}

func TestKit(t *testing.T) {
	st, err := storage.Open(t.Context(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	parts := map[string][]byte{
		"engine":  tarball(t, map[string]string{"bin/basalt": "program"}, ""),
		"python":  tarball(t, map[string]string{"bin/python3.13": "python", "lib/python3.13/site-packages/README": "x"}, "python3.13"),
		"library": wheel(map[string]string{"nvidia/cu13/lib/libcublas.so.13": "blas", "nvidia/cu13/lib/libnvblas.so.13": "not needed"}),
		"package": wheel(map[string]string{"numpy/__init__.py": "np"}),
	}
	from := t.TempDir()
	pack := &catalogue.Engine{ID: "basalt-1"}
	for kind, data := range parts {
		pack.Files = append(pack.Files, catalogue.File{Name: kind, Part: kind, Size: int64(len(data))})
		if err := os.WriteFile(filepath.Join(from, kind), data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	var verdict error
	checked := 0
	kit := New(st, func(_ context.Context, _, file string) (*os.File, error) { return os.Open(filepath.Join(from, file)) },
		func(context.Context, string) error { checked++; return verdict })
	here := filepath.Join(st.Dir, "engines", "basalt")

	verdict = errors.New("no such card")
	if _, err := kit.Binary(t.Context(), pack, "m"); !errors.Is(err, verdict) {
		t.Fatal(err)
	}
	if _, err := os.Stat(here); !os.IsNotExist(err) {
		t.Error("something stayed behind", err)
	}
	verdict = nil
	for range 2 {
		got, err := kit.Binary(t.Context(), pack, "m")
		if text, _ := os.ReadFile(got); err != nil || string(text) != "program" {
			t.Fatal(got, err)
		}
	}
	if checked != 2 {
		t.Error("unpacked again", checked)
	}
	for name, want := range map[string]string{".venv/bin/python": "python", "lib/libcublas.so.13": "blas", ".venv/lib/python3.13/site-packages/numpy/__init__.py": "np", "lib/libnvblas.so.13": ""} {
		if got, _ := os.ReadFile(filepath.Join(here, "basalt-1", name)); string(got) != want {
			t.Errorf("%s: %q", name, got)
		}
	}
	if err := kit.Remove(); err != nil {
		t.Fatal(err)
	}

	// A part must not write outside of its folder.
	evil := wheel(map[string]string{"../../../../../../escaped": "x"})
	pack.Files = []catalogue.File{{Name: "engine", Part: "engine"}, {Name: "python", Part: "python"}, {Name: "evil", Part: "package", Size: int64(len(evil))}}
	_ = os.WriteFile(filepath.Join(from, "evil"), evil, 0o600)
	if _, err := kit.Binary(t.Context(), pack, "m"); err == nil {
		t.Error("it wrote outside")
	}
}

func TestKitForWindows(t *testing.T) {
	st, err := storage.Open(t.Context(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	from := t.TempDir()
	pack := &catalogue.Engine{ID: "basalt-2", Requires: catalogue.Requires{OS: "windows", Arch: "arm64"}}
	for name, part := range map[string]struct {
		kind string
		data []byte
	}{
		"engine.zip":    {"engine", wheel(map[string]string{"top/bin/basalt.exe": "program", "top/serve/server.py": "server"})},
		"python.tar.gz": {"python", tarball(t, map[string]string{"python.exe": "python", "Lib/site-packages/README": "x"}, "")},
		"cublas.whl":    {"library", wheel(map[string]string{"nvidia/cu13/bin/arm64/cublas64_13.dll": "blas", "nvidia/cu13/bin/arm64/nvblas64_13.dll": "not needed", "nvidia_cublas.dist-info/licenses/LICENSE": "terms"})},
		"numpy.whl":     {"package", wheel(map[string]string{"numpy/__init__.py": "np"})},
	} {
		pack.Files = append(pack.Files, catalogue.File{Name: name, Part: part.kind, Size: int64(len(part.data))})
		if err := os.WriteFile(filepath.Join(from, name), part.data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	kit := New(st, func(_ context.Context, _, file string) (*os.File, error) { return os.Open(filepath.Join(from, file)) }, func(context.Context, string) error { return nil })
	got, err := kit.Binary(t.Context(), pack, "m")
	if err != nil || filepath.Base(got) != "basalt.exe" {
		t.Fatal(got, err)
	}
	for name, want := range map[string]string{"bin/basalt.exe": "program", "serve/server.py": "server", ".venv/Scripts/python.exe": "python", "bin/cublas64_13.dll": "blas", "bin/nvblas64_13.dll": "", "bin/License.txt": "terms",
		".venv/Scripts/Lib/site-packages/numpy/__init__.py": "np"} {
		if text, _ := os.ReadFile(filepath.Join(st.Dir, "engines", "basalt", "basalt-2", name)); string(text) != want {
			t.Errorf("%s: %q", name, text)
		}
	}
}
