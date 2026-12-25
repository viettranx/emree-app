package vcruntime

import (
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows"
)

func TestOldest(t *testing.T) {
	if got := oldest(t.TempDir()); got != 0 {
		t.Errorf("an empty folder has %x", got)
	}
	dir, err := windows.GetSystemDirectory()
	if err != nil {
		t.Fatal(err)
	}
	if got := versionOf(filepath.Join(dir, "kernel32.dll")); got == 0 {
		t.Error("the version of a file of Windows is not read")
	}
}
