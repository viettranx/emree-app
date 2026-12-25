package driver

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestInstall(t *testing.T) {
	if _, err := os.Stat("/bin/sh"); err != nil {
		t.Skip("needs a shell")
	}
	version := filepath.Join(t.TempDir(), "version")
	with := func(script string) *Installer {
		_ = os.Remove(version)
		return &Installer{install: []string{"/bin/sh", "-c", script, version}, version: []string{"/bin/cat", version}}
	}
	for name, c := range map[string]struct {
		script string
		want   error
		state  State
	}{
		"works":                       {`echo 580.95.05 > "$0"`, nil, Restart},
		"too old":                     {`echo 535.1 > "$0"`, ErrFailed, Failed},
		"says it worked, did nothing": {`true`, ErrFailed, Failed},
		"password not given":          {`exit 126`, nil, Idle},
		"not allowed":                 {`exit 127`, ErrFailed, Refused},
	} {
		i := with(c.script)
		if err := i.Install(); !errors.Is(err, c.want) || i.Status(t.Context(), true).State != c.state {
			t.Error(name, err, i.Status(t.Context(), true))
		}
	}
	if (&Installer{}).Install() != ErrNoTool || (&Installer{}).Status(t.Context(), true).CanInstall {
		t.Error("a system without a tool")
	}
}

func TestOneMoreStartIsNotAlwaysTheAnswer(t *testing.T) {
	if _, err := os.Stat("/bin/sh"); err != nil {
		t.Skip("needs a shell")
	}
	sh := func(script string) []string { return []string{"/bin/sh", "-c", script} }
	const starts, on, off = "echo KernelTimestamp=@2000", "echo SecureBoot enabled", "echo SecureBoot disabled"
	for name, c := range map[string]struct {
		placed, starts, secure string
		state                  State
		blocks                 bool
	}{
		"installed after the start":  {"echo 3000", starts, on, Restart, false},
		"started since, Secure Boot": {"echo 1000", starts, on, Blocked, true},
		"started since":              {"echo 1000", starts, off, Blocked, false},
		"started since, no firmware": {"echo 1000", starts, "exit 1", Blocked, false},
		"time of the file unknown":   {"exit 1", starts, on, Restart, false},
		"time of the start unknown":  {"echo 1000", "exit 1", on, Restart, false},
	} {
		i := &Installer{install: []string{"true"}, version: []string{"/bin/echo", "580.95.05"}, placed: sh(c.placed), starts: sh(c.starts), secure: sh(c.secure)}
		if got := i.Status(t.Context(), true); got.State != c.state || got.SecureBoot != c.blocks {
			t.Error(name, got)
		}
		if got := i.Status(t.Context(), false); got.State != Idle {
			t.Error(name, "the card is in use", got)
		}
	}
}
