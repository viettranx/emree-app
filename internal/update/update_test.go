package update

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"testing"

	"localai/internal/netgate"
	"localai/internal/storage"
)

const last = "https://x/releases/latest/download/"

type net map[string][]byte

func (n net) Get(_ context.Context, p netgate.Purpose, url string, _ map[string]string) (int, map[string][]string, io.ReadCloser, error) {
	if p != netgate.Update {
		return 0, nil, nil, netgate.ErrRefused
	}
	b, ok := n[url]
	if !ok {
		return 404, nil, io.NopCloser(strings.NewReader("")), nil
	}
	return 200, nil, io.NopCloser(bytes.NewReader(b)), nil
}

type hands struct {
	got string
	err error
}

func (h *hands) Can() bool { return true }
func (h *hands) Install(_ context.Context, file string) error {
	h.got = file
	return h.err
}

func setup(t *testing.T, running, newest string) (*Updater, net, *hands) {
	public, private, _ := ed25519.GenerateKey(nil)
	app := []byte("the new app")
	sum := sha256.Sum256(app)
	list, _ := json.Marshal(List{Version: newest, Files: map[string]File{"here": {"app.zip", int64(len(app)), hex.EncodeToString(sum[:])}}})
	n := net{last + ListName: list, last + SignatureName: []byte(base64.StdEncoding.EncodeToString(ed25519.Sign(private, list))), "https://x/releases/download/v" + newest + "/app.zip": app}
	st, err := storage.Open(t.Context(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	h := &hands{}
	u := New(Source{"https://x/", base64.StdEncoding.EncodeToString(public), running}, st, n, h)
	u.system = "here"
	return u, n, h
}

func TestUpdate(t *testing.T) {
	u, _, h := setup(t, "0.9.0", "0.10.0")
	if err := u.Install(t.Context()); !errors.Is(err, ErrNothing) {
		t.Fatal("installed before anything was fetched", err)
	}
	if err := u.Check(t.Context()); err != nil {
		t.Fatal(err)
	}
	if now := u.Status(); now.Newest != "0.10.0" || now.Size != 11 || now.State != Idle {
		t.Fatalf("%+v", now)
	}
	if err := u.Fetch(t.Context(), func(Status) {}); err != nil || u.Status().State != Ready {
		t.Fatal(err, u.Status())
	}
	h.err = errors.New("the password was wrong")
	if err := u.Install(t.Context()); !errors.Is(err, ErrInstall) || u.Status().State != Ready {
		t.Fatal("it must be possible to try again", err, u.Status())
	}
	h.err = nil
	if err := u.Install(t.Context()); err != nil || !strings.HasSuffix(h.got, "app.zip") {
		t.Fatal(err, h.got)
	}
}

func TestOnlyNewer(t *testing.T) {
	for _, one := range []struct {
		running, newest, want string
	}{{"1.0.0", "1.0.0", ""}, {"1.0.1", "1.0.0", ""}, {"1.9.9", "2.0.0", "2.0.0"}, {"0.0.0-dev", "2.0.0", ""}} {
		u, _, _ := setup(t, one.running, one.newest)
		if err := u.Check(t.Context()); err != nil || u.Status().Newest != one.want {
			t.Errorf("%+v: %v %+v", one, err, u.Status())
		}
	}
}

func TestNothingUnsigned(t *testing.T) {
	u, n, _ := setup(t, "1.0.0", "2.0.0")
	n[last+ListName] = bytes.Replace(n[last+ListName], []byte("2.0.0"), []byte("3.0.0"), 1)
	if err := u.Check(t.Context()); !errors.Is(err, ErrCheck) || u.Status().Newest != "" {
		t.Fatal("a changed list was taken", err)
	}
	u, n, _ = setup(t, "1.0.0", "2.0.0")
	delete(n, last+SignatureName)
	if err := u.Check(t.Context()); !errors.Is(err, ErrCheck) {
		t.Fatal("a list without a signature was taken", err)
	}
	u, n, _ = setup(t, "1.0.0", "2.0.0")
	n["https://x/releases/download/v2.0.0/app.zip"] = []byte("another app")
	_ = u.Check(t.Context())
	if err := u.Fetch(t.Context(), func(Status) {}); !errors.Is(err, ErrFetch) || u.Status().State != Idle {
		t.Fatal("a changed package was taken", err)
	}
}

func TestNamesStayInTheFolder(t *testing.T) {
	public, private, _ := ed25519.GenerateKey(nil)
	for _, name := range []string{"../app.zip", "/app.zip", `..\app.exe`, "", ".", "a:b"} {
		list, _ := json.Marshal(List{Version: "1.0.0", Files: map[string]File{"here": {name, 1, strings.Repeat("0", 64)}}})
		sig := []byte(base64.StdEncoding.EncodeToString(ed25519.Sign(private, list)))
		if _, err := Read(list, sig, base64.StdEncoding.EncodeToString(public)); err == nil {
			t.Errorf("%q was taken", name)
		}
	}
}
