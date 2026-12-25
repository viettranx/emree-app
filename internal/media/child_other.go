//go:build !windows

package media

import (
	"io"
	"os/exec"
)

func hideWindow(*exec.Cmd) {}

func pourSystem(string, io.Writer) error { return ErrFormat }
