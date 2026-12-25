package storage

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	windowSuffix = ".window"
	leaving      = ".leaving" // after windowSuffix, while it is removed
)

// ErrNotWindow means a folder is not one that WindowDir named.
var ErrNotWindow = errors.New("this is not the folder of the window")

// WindowDir is where the browser part of Windows keeps the files of the window. It lies next to the data folder and not in it, because these files cannot be removed while the window is there.
func WindowDir(dir string) string { return filepath.Clean(dir) + windowSuffix }

// EraseWindow removes the folder of the window. It waits for the window to go, but not longer than most.
func EraseWindow(dir string, most time.Duration) error {
	if !filepath.IsAbs(dir) || !strings.HasSuffix(dir, windowSuffix) {
		return ErrNotWindow
	}
	old := dir + leaving
	for end := time.Now().Add(most); ; time.Sleep(200 * time.Millisecond) {
		err := os.RemoveAll(old)
		if err == nil {
			// Windows renames no folder with an open file in it, so a window that is still there, or there again, loses nothing.
			if err = os.Rename(dir, old); errors.Is(err, fs.ErrNotExist) {
				return nil
			}
		}
		if err != nil && time.Now().After(end) {
			return err
		}
	}
}
