package update

import (
	"context"
	"path/filepath"
	"strings"

	"golang.org/x/sys/unix"
)

// place replaces the whole app with the help of the desktop library, which puts the old one back when the new one does not start.
type place struct {
	self string
	swap func(ctx context.Context, file string) error
}

// NewInstaller returns the way of this system. self is the path of the running program. swap unpacks an archive, and replaces and restarts the app when it quits.
func NewInstaller(self string, swap func(ctx context.Context, file string) error) Installer {
	return place{self, swap}
}

// bundle is the folder of the app, or empty when the program does not run from one.
func (p place) bundle() string {
	dir := filepath.Dir(filepath.Dir(filepath.Dir(p.self)))
	if filepath.Ext(dir) != ".app" {
		return ""
	}
	return dir
}

// Can is false for an app that was started from the disk image or the downloads: macOS then runs a copy that nobody can change.
func (p place) Can() bool {
	app := p.bundle()
	return app != "" && !strings.Contains(app, "/AppTranslocation/") && unix.Access(app, unix.W_OK) == nil && unix.Access(filepath.Dir(app), unix.W_OK) == nil
}

func (p place) Install(ctx context.Context, file string) error { return p.swap(ctx, file) }
