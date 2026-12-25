package privacy

import (
	"archive/zip"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"localai/internal/files"
	"localai/internal/logging"
	"localai/internal/storage"
)

func TestSupportFileHoldsNothingPrivate(t *testing.T) {
	base := t.TempDir()
	st, err := storage.Open(t.Context(), filepath.Join(base, "data"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	work := filepath.Join(base, "HopDongMat")
	if err := os.Mkdir(work, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := files.New(st.DB, st.Dir).Allow(t.Context(), work, files.Read); err != nil {
		t.Fatal(err)
	}
	if _, err := st.DB.Exec(`INSERT INTO settings VALUES ('tts.voice', '"GiongRieng"', 1); INSERT INTO net_ledger (at, purpose, host, status) VALUES (1, 'model', 'mayrieng.example', '200')`); err != nil {
		t.Fatal(err)
	}
	log, err := logging.Open(filepath.Join(st.Dir, "logs"))
	if err != nil {
		t.Fatal(err)
	}
	// These have the shape of an id, so the log itself lets them through.
	log.Info("run.started", logging.ID("run", "R4ND0M"), logging.Num("bytes", 12), logging.ID("folder", "HopDongMat"), logging.ID("voice", "giongrieng"))
	_ = log.Close()
	f, err := os.OpenFile(filepath.Join(st.Dir, "logs", "app.log"), os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.WriteString("panic at /Users/x/HopDongMat\n" + `{"msg":"Lời bí mật","hopdongmat":1,"more":{"a":"GiongRieng"},"host":"mayrieng.example"}` + "\n")
	if err := errors.Join(err, f.Close(), os.WriteFile(filepath.Join(st.Dir, "logs", "diary.txt"), []byte("Lời bí mật"), 0o600)); err != nil {
		t.Fatal(err)
	}

	got, err := CreateSupportFile(t.Context(), st, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	full, err := st.Path(got.Path)
	if err != nil {
		t.Fatal(err)
	}
	z, err := zip.OpenReader(full)
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	all := ""
	for i, f := range z.File {
		r, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		b, err := io.ReadAll(r)
		if err != nil || f.Name != got.Items[i].Name || int64(len(b)) != got.Items[i].Bytes {
			t.Errorf("%s does not match the list %+v, %v", f.Name, got.Items, err)
		}
		all += f.Name + "\n" + string(b)
	}
	host, _ := os.Hostname()
	for _, bad := range []string{"hopdongmat", "giongrieng", "mayrieng", "bí mật", "diary", "panic", strings.ToLower(base), strings.ToLower(host)} {
		if bad != "" && strings.Contains(strings.ToLower(all), bad) {
			t.Errorf("%q is in the support file:\n%s", bad, all)
		}
	}
	if v, err := st.SchemaVersion(t.Context()); err != nil || v == 0 || got.About.SchemaVersion != v {
		t.Error(got.About.SchemaVersion, v, err)
	}
	for _, good := range []string{`"run":"R4ND0M"`, `"bytes":12`, `"schema_version": `, `"folders_allowed": 1`, `"settings_changed": 1`} {
		if !strings.Contains(all, good) {
			t.Errorf("%s is missing:\n%s", good, all)
		}
	}
}
