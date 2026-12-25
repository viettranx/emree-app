package update

import (
	"context"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"

	"golang.org/x/sys/unix"
)

const (
	asker  = "/usr/bin/pkexec"
	keeper = "/usr/bin/apt-get"
)

// place installs the package with the tool of the system, which asks for the password. The app never sees it.
type place struct{ self string }

// NewInstaller returns the way of this system. self is the path of the running program.
func NewInstaller(self string, _ func(ctx context.Context, file string) error) Installer {
	return place{self}
}

// Can is false for a build in a folder of its own: only a package can be replaced by a package.
func (p place) Can() bool {
	return strings.HasPrefix(p.self, "/usr/lib/") && unix.Access(asker, unix.X_OK) == nil && unix.Access(keeper, unix.X_OK) == nil
}

// Install does not stop when the caller does: a package manager that is cut off leaves a broken system.
func (p place) Install(_ context.Context, file string) error {
	if err := exec.Command(asker, keeper, "install", "-y", "--", file).Run(); err != nil {
		return err
	}
	// The new one has to wait until this one is gone, because only one copy of the app may run.
	c := exec.Command("/bin/sh", "-c", `while kill -0 "$1" 2>/dev/null; do sleep 0.2; done; exec "$2"`, "sh", strconv.Itoa(os.Getpid()), p.self)
	c.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	return c.Start()
}
