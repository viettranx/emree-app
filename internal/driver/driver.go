// Package driver installs the driver of an NVIDIA card with the tool that Ubuntu brings for it. The system asks for the password; the app never sees it.
package driver

import (
	"context"
	"errors"
	"os/exec"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Least is the oldest branch the AI engine works with.
const Least = 580

const askTime = 10 * time.Second

var (
	// ErrNoTool means this system has no tool that the app knows how to use.
	ErrNoTool = errors.New("no tool to install a driver")
	// ErrFailed means that no driver that would do is there after the installation.
	ErrFailed = errors.New("the driver was not installed")
	// ErrRestart means the system refused to restart.
	ErrRestart = errors.New("the computer was not restarted")
)

// State is where the installation is.
type State string

const (
	Idle       State = ""
	Installing State = "installing"
	Restart    State = "restart" // installed, and used after the next start of the computer
	Failed     State = "failed"
	Refused    State = "refused" // the system did not let this person install anything
	Blocked    State = "blocked" // it was there before the last start and is still not used, so one more start changes nothing
)

// Status is what the page shows.
type Status struct {
	State State `json:"state"`
	// CanInstall is false on systems where the person has to do it.
	CanInstall bool `json:"can_install"`
	Least      int  `json:"least"`
	// SecureBoot is a likely reason for Blocked: it keeps out a driver without a known signature.
	SecureBoot bool `json:"secure_boot"`
}

// Installer runs one installation at a time.
type Installer struct {
	needs                     []string // programs that must be there
	install, version, restart []string // command lines
	// These tell when the driver came to the disk and when the system started, both in seconds since 1970, and whether Secure Boot is on.
	placed, starts, secure []string

	mu    sync.Mutex
	state State
}

// New returns the installer for this computer.
func New() *Installer {
	i := &Installer{}
	if runtime.GOOS == "linux" {
		i.needs = []string{"/usr/bin/pkexec", "/usr/bin/ubuntu-drivers"}
		i.install = append(slices.Clone(i.needs), "install")
		i.version = []string{"/usr/sbin/modinfo", "-F", "version", "nvidia"}
		i.restart = []string{"/usr/bin/systemctl", "reboot"}
		// The time of the last change of the entry: the file itself carries the day on which Ubuntu built it.
		i.placed = []string{"/bin/sh", "-c", `stat -c %Z "$(/usr/sbin/modinfo -F filename nvidia)"`}
		i.starts = []string{"/usr/bin/systemctl", "show", "-p", "KernelTimestamp", "--timestamp=unix"}
		i.secure = []string{"/usr/bin/mokutil", "--sb-state"}
	}
	return i
}

func (i *Installer) canInstall() bool {
	return len(i.install) > 0 && !slices.ContainsFunc(i.needs, func(program string) bool {
		_, err := exec.LookPath(program)
		return err != nil
	})
}

// Status also notices a driver that was installed before the app started, or outside of it. waiting says that the card is not used yet.
func (i *Installer) Status(ctx context.Context, waiting bool) Status {
	i.mu.Lock()
	state := i.state
	i.mu.Unlock()
	out := Status{State: state, CanInstall: i.canInstall(), Least: Least}
	if waiting && state != Installing && out.CanInstall && i.there(ctx) {
		out.State = Restart
		if i.started(ctx) {
			out.State, out.SecureBoot = Blocked, strings.Contains(ask(ctx, i.secure), "SecureBoot enabled")
		}
	}
	return out
}

// started says whether the computer has started since the driver came to the disk. When that is not known, a restart is still worth a try.
func (i *Installer) started(ctx context.Context) bool {
	placed, err := strconv.ParseInt(ask(ctx, i.placed), 10, 64)
	_, at, _ := strings.Cut(ask(ctx, i.starts), "@")
	start, wrong := strconv.ParseInt(at, 10, 64)
	return err == nil && wrong == nil && placed < start
}

// ask returns what a program of the system says, or nothing.
func ask(ctx context.Context, line []string) string {
	if len(line) == 0 {
		return ""
	}
	ctx, stop := context.WithTimeout(ctx, askTime)
	defer stop()
	out, err := exec.CommandContext(ctx, line[0], line[1:]...).Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// there says whether a driver that would do is on the disk for the kernel that runs now.
func (i *Installer) there(ctx context.Context) bool {
	return Major(ask(ctx, i.version)) >= Least
}

// Major is the branch of a version such as 580.95.05, or 0.
func Major(version string) int {
	first, _, _ := strings.Cut(version, ".")
	n, _ := strconv.Atoi(first)
	return n
}

// Install returns when the tool is done. It has no way to stop: a package manager that is cut off leaves a broken system.
func (i *Installer) Install() error {
	if !i.canInstall() {
		return ErrNoTool
	}
	i.mu.Lock()
	if i.state == Installing {
		i.mu.Unlock()
		return nil
	}
	i.state = Installing
	i.mu.Unlock()

	err := exec.Command(i.install[0], i.install[1:]...).Run()
	var exit *exec.ExitError
	code := 0
	if errors.As(err, &exit) {
		code = exit.ExitCode()
	}
	state := Failed
	switch {
	case code == 126: // the person closed the question for the password
		state = Idle
	case code == 127: // a wrong password, an account that may not do this, or nothing that could ask
		state = Refused
	case i.there(context.Background()): // the tool reports success also when it did nothing
		state = Restart
	}
	i.mu.Lock()
	i.state = state
	i.mu.Unlock()
	if state == Failed || state == Refused {
		return ErrFailed
	}
	return nil
}

// Reboot restarts the computer.
func (i *Installer) Reboot() error {
	if len(i.restart) == 0 || exec.Command(i.restart[0], i.restart[1:]...).Run() != nil {
		return ErrRestart
	}
	return nil
}
