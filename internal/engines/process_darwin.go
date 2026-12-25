package engines

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"slices"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

func tieChildren() error { return nil }

// A group of its own keeps Ctrl-C in a terminal from reaching the supervisor before the app has closed.
func supervisorAttr() *syscall.SysProcAttr { return &syscall.SysProcAttr{Setpgid: true} }
func engineAttr() *syscall.SysProcAttr     { return nil }

// stopLeftovers ends engines whose supervisor was killed, which macOS does not do by itself. It returns when their memory is free.
func stopLeftovers(engine string) {
	for range 40 {
		found := leftovers(engine)
		if len(found) == 0 {
			return
		}
		for _, pid := range found {
			_ = unix.Kill(pid, unix.SIGKILL)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// leftovers lists processes that are proven to be ours: this user's, without a parent, running exactly our engine file, and with our tag.
// The engine of another running copy of the app still has its supervisor as parent.
func leftovers(engine string) []int {
	all, err := unix.SysctlKinfoProcSlice("kern.proc.uid", os.Getuid())
	if err != nil {
		return nil
	}
	short := filepath.Base(engine)
	short = short[:min(len(short), 15)]
	var out []int
	for _, p := range all {
		pid := int(p.Proc.P_pid)
		if p.Eproc.Ppid == 1 && bytes.HasPrefix(p.Proc.P_comm[:], []byte(short)) && isOurs(pid, engine) {
			out = append(out, pid)
		}
	}
	return out
}

func isOurs(pid int, engine string) bool {
	raw, err := unix.SysctlRaw("kern.procargs2", pid)
	if err != nil || len(raw) < 4 {
		return false
	}
	path, args := parseArgs(raw)
	i := slices.Index(args, tag[0])
	return path == engine && i >= 0 && i+1 < len(args) && args[i+1] == tag[1]
}

// parseArgs reads the number of arguments, the path of the program, padding, and then the arguments.
func parseArgs(raw []byte) (path string, args []string) {
	n := int(binary.LittleEndian.Uint32(raw))
	first, rest, _ := bytes.Cut(raw[4:], []byte{0})
	rest = bytes.TrimLeft(rest, "\x00")
	for range n {
		arg, after, ok := bytes.Cut(rest, []byte{0})
		if !ok {
			break
		}
		args = append(args, string(arg))
		rest = after
	}
	return string(first), args
}
