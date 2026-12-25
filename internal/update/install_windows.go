package update

import (
	"context"
	"os/exec"
	"path/filepath"
	"syscall"

	"golang.org/x/sys/windows"
)

// place runs the installer of the new version. It waits for the end of this app, replaces the files and starts the app again.
type place struct{ self string }

// NewInstaller returns the way of this system. self is the path of the running program.
func NewInstaller(self string, _ func(ctx context.Context, file string) error) Installer {
	return place{self}
}

// Can is true for an app that the installer put there: only that one has a program to remove it.
func (p place) Can() bool {
	name, err := windows.UTF16PtrFromString(filepath.Join(filepath.Dir(p.self), "uninstall.exe"))
	if err != nil {
		return false
	}
	_, err = windows.GetFileAttributes(name)
	return err == nil
}

func (p place) Install(_ context.Context, file string) error {
	// It always installs to the same place, which is where this app runs.
	c := exec.Command(file, "/S", "/UPDATE")
	c.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.DETACHED_PROCESS | windows.CREATE_NEW_PROCESS_GROUP}
	return c.Start()
}
