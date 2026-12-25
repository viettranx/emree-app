package engines

import "syscall"

func tieChildren() error { return nil }

// A group of its own keeps Ctrl-C in a terminal from reaching the supervisor before the app has closed.
func supervisorAttr() *syscall.SysProcAttr { return &syscall.SysProcAttr{Setpgid: true} }

// The kernel ends the engine when its supervisor dies.
func engineAttr() *syscall.SysProcAttr { return &syscall.SysProcAttr{Pdeathsig: syscall.SIGKILL} }

func stopLeftovers(string) {} // Pdeathsig leaves none
