package catalogue

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"testing"

	bundled "localai/catalogue"
	"localai/internal/netgate"
	"localai/internal/storage"
)

const app = "0.2.0"

// edit returns the built-in list as JSON after a change.
func edit(t *testing.T, change func(*List)) []byte {
	t.Helper()
	l := &List{} // not through Parse, which puts the files of an engine into the models
	if err := json.Unmarshal(bundled.List, l); err != nil {
		t.Fatal(err)
	}
	change(l)
	b, err := json.Marshal(l)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func serial(n int64) func(*List) { return func(l *List) { l.Serial = n } }

type server struct {
	files map[string][]byte
	asked int
}

func (s *server) Get(_ context.Context, p netgate.Purpose, url string, _ map[string]string) (int, map[string][]string, io.ReadCloser, error) {
	s.asked++
	b, ok := s.files[url]
	if p != netgate.Catalogue || !ok {
		return 404, nil, io.NopCloser(strings.NewReader("")), nil
	}
	return 200, nil, io.NopCloser(bytes.NewReader(b)), nil
}

func TestAcceptance(t *testing.T) {
	public, private, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	_, stranger, _ := ed25519.GenerateKey(nil)
	other, _, _ := ed25519.GenerateKey(nil)
	st, err := storage.Open(t.Context(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	web, auto := &server{files: map[string][]byte{}}, true
	o := Options{DB: st.DB, Net: web, Keys: []ed25519.PublicKey{other, public}, AppVersion: app, Source: "https://list.test/catalogue.json", AutoCheck: func() bool { return auto }}
	c, err := Open(t.Context(), o)
	if err != nil || c.List().Serial != 5 {
		t.Fatal(c, err)
	}
	take := func(data, sig []byte) (bool, error) {
		return c.Import(t.Context(), bytes.NewReader(data), bytes.NewReader(sig))
	}

	good := edit(t, serial(6))
	if _, err := take(good, Sign(stranger, good)); !errors.Is(err, ErrSignature) {
		t.Error("another key:", err)
	}
	if _, err := take(append(bytes.Clone(good), ' '), Sign(private, good)); !errors.Is(err, ErrSignature) {
		t.Error("changed bytes:", err)
	}
	// A list for a newer app may have fields this app does not know.
	newer := bytes.Replace(edit(t, func(l *List) { l.Serial, l.MinAppVersion = 9, "0.3.0" }), []byte(`{`), []byte(`{"new_field":1,`), 1)
	if _, err := take(newer, Sign(private, newer)); !errors.Is(err, ErrAppTooOld) {
		t.Error("newer app needed:", err)
	}
	if c.List().Serial != 5 {
		t.Fatal("a refused list is in use")
	}

	web.files[o.Source], web.files[o.Source+".sig"] = good, Sign(private, good)
	auto = false
	if _, err := c.Refresh(t.Context(), WithUpdateCheck); !errors.Is(err, ErrNotAllowed) || web.asked != 0 {
		t.Error("the automatic check is off:", err, web.asked)
	}
	if changed, err := c.Refresh(t.Context(), ByPerson); err != nil || !changed || c.List().Serial != 6 {
		t.Fatal("good list:", changed, err)
	}
	if changed, err := take(good, Sign(private, good)); err != nil || changed {
		t.Error("same list again:", changed, err)
	}
	old := edit(t, serial(5))
	if _, err := take(old, Sign(private, old)); !errors.Is(err, ErrOlder) {
		t.Error("older list:", err)
	}

	if c, err = Open(t.Context(), o); err != nil || c.List().Serial != 6 {
		t.Fatal("after opening again:", err)
	}
	// A damaged copy falls back to the built-in list, but an older one is still refused.
	if _, err := st.DB.Exec(`UPDATE catalogue_state SET list = x'00'`); err != nil {
		t.Fatal(err)
	}
	if c, err = Open(t.Context(), o); err != nil || c.List().Serial != 5 {
		t.Fatal("damaged copy:", err)
	}
	if _, err := take(old, Sign(private, old)); !errors.Is(err, ErrOlder) {
		t.Error("older list after damage:", err)
	}
	if changed, err := take(good, Sign(private, good)); err != nil || !changed {
		t.Error("the same serial repairs the copy:", err)
	}

	// Without keys nothing from outside is trusted or even asked for.
	o.Keys, web.asked = nil, 0
	if c, err = Open(t.Context(), o); err != nil || c.List().Serial != 5 {
		t.Fatal("no keys:", err)
	}
	if _, err := c.Refresh(t.Context(), ByPerson); !errors.Is(err, ErrNoKeys) || web.asked != 0 {
		t.Error("no keys:", err, web.asked)
	}
	if _, err := take(good, Sign(private, good)); !errors.Is(err, ErrNoKeys) {
		t.Error("no keys:", err)
	}
}

func TestStrictFormat(t *testing.T) {
	for name, change := range map[string]func(*List){
		"path in a name":        func(l *List) { l.Models[0].Files[0].Name = "../x.gguf" },
		"backslash in a name":   func(l *List) { l.Models[0].Files[0].Name = `a\x.gguf` },
		"device name":           func(l *List) { l.Models[0].Files[0].Name = "nul.gguf" },
		"id with a path":        func(l *List) { l.Models[0].ID = "../a" },
		"id twice":              func(l *List) { l.Models[1].ID = l.Models[0].ID },
		"no https":              func(l *List) { l.Models[0].Files[0].URL = "http://huggingface.co/x" },
		"gap that is not named": func(l *List) { l.Models[0].Files[0].SHA256 = "" },
		"size of another file":  func(l *List) { l.Models[0].Files[0].Size = 5 },
		"no commercial use":     func(l *List) { l.Models[0].Licence.CommercialUse = false },
		"default without gate":  func(l *List) { l.Models[0].Status = Default },
		"experts, no size":      func(l *List) { l.Models[0].Memory.ExpertLayers = 4 },
		"no serial":             serial(0),
	} {
		if _, err := Parse(edit(t, change), app); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s gave %v", name, err)
		}
	}
	for name, data := range map[string][]byte{
		"unknown field": bytes.Replace(bundled.List, []byte(`{`), []byte(`{"extra":1,`), 1),
		"text after":    append(bytes.Clone(bundled.List), "{}"...),
		"too large":     bytes.Repeat([]byte(" "), MaxSize+1),
	} {
		if _, err := Parse(data, app); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s gave %v", name, err)
		}
	}
	for v, ok := range map[string]bool{"0.1.1": true, "0.1.1-beta.1": false, "0.1.0": false, "1.0.0-rc1": true, "x": false} {
		if _, err := Parse(bundled.List, v); (err == nil) != ok {
			t.Errorf("app %s gave %v", v, err)
		}
	}
}

func TestBuiltInList(t *testing.T) {
	l, err := Parse(bundled.List, app)
	if err != nil {
		t.Fatal(err)
	}
	ready := 0
	for _, m := range l.Models {
		if m.Downloadable() != (len(m.Unverified) == 0) {
			t.Errorf("%s: downloadable %v with gaps %v", m.ID, m.Downloadable(), m.Unverified)
		}
		if m.Downloadable() {
			ready++
		}
	}
	if m := l.Find("silero-vad"); m == nil || m.Downloadable() {
		t.Error("an entry without checked files can be downloaded")
	}
	if ready == 0 {
		t.Error("nothing can be downloaded")
	}
	// The licence records still wait for a person, so the list must not be signed as it is.
	if err := l.ReadyToSign(); !errors.Is(err, ErrInvalid) {
		t.Error("signing gave", err)
	}
}

func TestReleaseKeysAreEmptyOrValid(t *testing.T) {
	n := 0
	for _, s := range releaseKeys {
		if s != "" {
			n++
		}
	}
	if len(Keys()) != n {
		t.Error("a key built into the app cannot be read")
	}
}

func TestAnEngineIsPartOfTheModelThatNeedsIt(t *testing.T) {
	l, err := Parse(bundled.List, app)
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range l.Models {
		if e := l.Engine(m.Engine); e != nil {
			if m.Files[0].Name != e.Files[0].Name || len(m.Files) != len(e.Files)+1 || !m.Downloadable() {
				t.Errorf("%+v", m)
			}
			return
		}
	}
	t.Fatal("no model brings an engine")
}
