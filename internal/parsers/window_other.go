//go:build !windows

package parsers

import "os/exec"

func hideWindow(*exec.Cmd) {}
