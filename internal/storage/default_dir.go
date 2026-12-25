package storage

import (
	"os"
	"path/filepath"
	"runtime"

	"localai/internal/brand"
)

// DefaultDir is the data folder in the person's profile. Its name is the app's id, because a plain product name may belong to another program too.
func DefaultDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	name := brand.Current.ID
	switch runtime.GOOS {
	case "windows":
		if d := os.Getenv("LOCALAPPDATA"); d != "" {
			return filepath.Join(d, name), nil
		}
		return filepath.Join(home, "AppData", "Local", name), nil
	case "darwin":
		return filepath.Join(home, "Library", "Application Support", name), nil
	}
	if d := os.Getenv("XDG_DATA_HOME"); filepath.IsAbs(d) {
		return filepath.Join(d, name), nil
	}
	return filepath.Join(home, ".local", "share", name), nil
}
