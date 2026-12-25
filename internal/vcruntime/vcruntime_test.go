package vcruntime

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"

	"localai/internal/fetch"
	"localai/internal/netgate"
	"localai/internal/storage"
)

type net []byte

func (n net) Get(context.Context, netgate.Purpose, string, map[string]string) (int, map[string][]string, io.ReadCloser, error) {
	return 200, nil, io.NopCloser(bytes.NewReader(n)), nil
}

func TestInstall(t *testing.T) {
	sum := sha256.Sum256([]byte("installer"))
	for name, c := range map[string]struct {
		sent    string
		before  uint32
		after   uint32
		code    int
		started bool
		want    error
		state   State
	}{
		"there already":      {"installer", least, least, 0, false, nil, Idle},
		"works":              {"installer", 0, least + 8, 0, true, nil, Idle},
		"too old":            {"installer", 14<<16 | 38, least, 0, true, nil, Idle},
		"after a restart":    {"installer", 0, 0, 3010, true, nil, Restart},
		"the person says no": {"installer", 0, 0, 1602, true, ErrInstall, Refused},
		"did nothing":        {"installer", 0, 0, 0, true, ErrInstall, Failed},
		"another file":       {"INSTALLER", 0, 0, 0, false, ErrFetch, Failed},
	} {
		st, err := storage.Open(t.Context(), t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		have, started := c.before, false
		tool := New(st, net(c.sent))
		tool.file = fetch.File{Address: "x", Size: 9, SHA256: hex.EncodeToString(sum[:])}
		tool.have = func() uint32 { return have }
		tool.run = func(program string) (int, error) {
			b, _ := os.ReadFile(program)
			started, have = string(b) == "installer", c.after
			return c.code, nil
		}
		ready, err := tool.Fetch(t.Context(), func(Status) {})
		if ready {
			err = tool.Run()
		}
		if !errors.Is(err, c.want) || started != c.started || tool.Status().State != c.state {
			t.Error(name, err, started, tool.Status())
		}
		if _, err := os.Stat(filepath.Join(st.Dir, filepath.FromSlash(program))); err == nil {
			t.Error(name, "the installer is left")
		}
		_ = st.Close()
	}
}
