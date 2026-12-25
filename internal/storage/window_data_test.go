package storage

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func TestEraseWindow(t *testing.T) {
	data := filepath.Join(t.TempDir(), "data")
	put(t, filepath.Join(data, "app.db"))
	dir := WindowDir(data)
	held := filepath.Join(dir, "EBWebView", "Local State")
	put(t, held)
	put(t, filepath.Join(dir+leaving, "from an earlier try"))
	if runtime.GOOS == "windows" { // elsewhere an open file holds nothing up
		f, err := os.Open(held)
		if err != nil {
			t.Fatal(err)
		}
		if err := EraseWindow(dir, 0); err == nil || !exists(held) {
			t.Error("a window that is there lost its files", err)
		}
		time.AfterFunc(300*time.Millisecond, func() { f.Close() })
	}
	if err := EraseWindow(dir, 10*time.Second); err != nil || exists(dir) || exists(dir+leaving) {
		t.Error("left something", err)
	}
	if err := EraseWindow(data, 0); !errors.Is(err, ErrNotWindow) || !exists(filepath.Join(data, "app.db")) {
		t.Error("took another folder", err)
	}
	if err := EraseWindow(dir, 0); err != nil {
		t.Error("nothing to remove is no error", err)
	}
}
