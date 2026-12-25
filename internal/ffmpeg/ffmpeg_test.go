package ffmpeg

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"

	"localai/internal/netgate"
	"localai/internal/storage"
)

type net struct {
	status int
	body   io.Reader
	err    error
}

func (n net) Get(_ context.Context, p netgate.Purpose, _ string, _ map[string]string) (int, map[string][]string, io.ReadCloser, error) {
	if p != netgate.Tool {
		return 0, nil, nil, netgate.ErrRefused
	}
	if n.err != nil {
		return 0, nil, nil, n.err
	}
	return n.status, nil, io.NopCloser(n.body), nil
}

func TestFetch(t *testing.T) {
	old, oldPatterns := places, patterns
	places, patterns = nil, nil
	defer func() { places, patterns = old, oldPatterns }()
	var b bytes.Buffer
	z := gzip.NewWriter(&b)
	_, _ = z.Write([]byte("a program"))
	_ = z.Close()
	good := b.Bytes()
	sum := sha256.Sum256(good)
	other := bytes.Clone(good)
	other[len(other)-1]++
	fetch := func(n net) (*Tool, error) {
		st, err := storage.Open(t.Context(), t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { st.Close() })
		tool := New(st, n)
		tool.b = build{"x.gz", int64(len(good)), hex.EncodeToString(sum[:])}
		return tool, tool.Fetch(t.Context(), func(Status) {})
	}
	tool, err := fetch(net{status: 200, body: bytes.NewReader(good)})
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(tool.Path()); string(got) != "a program" || !tool.Status().Ready || tool.Status().Fetching {
		t.Errorf("%q %+v", got, tool.Status())
	}
	for name, c := range map[string]struct {
		n    net
		want error
	}{
		"another file": {net{status: 200, body: bytes.NewReader(other)}, ErrFetch},
		"cut short":    {net{status: 200, body: bytes.NewReader(good[:9])}, ErrFetch},
		"too long":     {net{status: 200, body: io.MultiReader(bytes.NewReader(good), bytes.NewReader(good))}, ErrFetch},
		"not there":    {net{status: 404, body: bytes.NewReader(nil)}, ErrFetch},
		"offline":      {net{err: netgate.ErrOffline}, netgate.ErrOffline},
	} {
		tool, err := fetch(c.n)
		if !errors.Is(err, c.want) || tool.Path() != "" {
			t.Error(name, err, tool.Path())
		}
		if left, _ := os.ReadDir(filepath.Join(tool.store.Dir, filepath.Dir(tool.rel))); len(left) != 0 {
			t.Error(name, "left", left)
		}
	}
}

func TestFindsAnInstalledOneThatCameLater(t *testing.T) {
	old, oldPatterns := places, patterns
	defer func() { places, patterns = old, oldPatterns }()
	dir := t.TempDir()
	places, patterns = nil, []string{filepath.Join(dir, "*.FFmpeg*_Source", "*", "bin", "ffmpeg.exe")}
	want := filepath.Join(dir, "Some.FFmpeg.Essentials_Source", "ffmpeg-9.1", "bin", "ffmpeg.exe")
	if err := os.MkdirAll(want, 0o700); err != nil {
		t.Fatal(err)
	}
	if got := Installed(); got != "" {
		t.Error("took a folder", got)
	}
	if err := errors.Join(os.Remove(want), os.WriteFile(want, []byte("x"), 0o700)); err != nil {
		t.Fatal(err)
	}
	if got := Installed(); got != want {
		t.Errorf("%q, want %q", got, want)
	}
}

func TestEveryBuildIsComplete(t *testing.T) {
	for on, b := range known.Builds {
		if b.File == "" || b.Size < 10<<20 || len(b.SHA256) != 64 {
			t.Error(on, b)
		}
	}
}
