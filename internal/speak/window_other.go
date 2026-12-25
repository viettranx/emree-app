//go:build !windows

package speak

import "os/exec"

func hideWindow(*exec.Cmd) {}
