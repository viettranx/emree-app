package engines

import (
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"
)

// An engine must never outlive the app, even when the app is killed. So the app starts a small copy of itself, the supervisor,
// which starts the engine and watches a pipe from the app. The end of the pipe means that the app is gone.
const superviseArg = "supervise"

// Exit codes of the supervisor that are not the engine's fault.
const (
	exitMissing = 3
	exitUnsafe  = 4
)

const stopTime = 5 * time.Second

// inputKey is the variable whose value the supervisor hands to the engine as its input, for one that takes its key in no other hidden way.
const inputKey = "LOCALAI_ENGINE_INPUT"

// tag marks the command line of our engines, so that one left behind can be told from a llama-server of the person.
var tag = []string{"--tags", "localai-supervised"}

// Supervise must be the first call in main. It does nothing in the app itself; in the supervisor it never returns.
func Supervise() {
	if len(os.Args) > 2 && os.Args[1] == superviseArg {
		os.Exit(supervise(os.Args[2], os.Args[3:]))
	}
}

func supervise(binary string, args []string) int {
	runtime.LockOSThread() // Linux ends the engine with the thread that started it
	if tieChildren() != nil {
		return exitUnsafe
	}
	asked := make(chan os.Signal, 1)
	signal.Notify(asked, os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	gone := make(chan struct{})
	go func() {
		_, _ = io.Copy(io.Discard, os.Stdin)
		close(gone)
	}()

	c := exec.Command(binary, args...)
	c.Dir = filepath.Dir(binary) // engines look for their libraries in the current folder too
	c.Stdout, c.Stderr = os.Stdout, os.Stderr
	c.SysProcAttr = engineAttr()
	if key := os.Getenv(inputKey); key != "" {
		_ = os.Unsetenv(inputKey)
		c.Stdin = strings.NewReader(key + "\n")
	}
	if c.Start() != nil {
		return exitMissing
	}
	go func() {
		select {
		case <-gone:
		case <-asked:
		}
		_ = c.Process.Kill() // the engine keeps nothing on disk, so there is nothing to save
	}()
	if c.Wait() != nil {
		return 1
	}
	return 0
}

// process is a supervisor and its engine.
type process struct {
	cmd  *exec.Cmd
	pipe io.Closer
	done chan struct{} // closed when both are gone
}

func startProcess(binary string, args, env []string, out io.Writer) (*process, error) {
	self, err := os.Executable()
	if err != nil {
		return nil, err
	}
	stopLeftovers(binary)
	c := exec.Command(self, append([]string{superviseArg, binary}, args...)...)
	c.Env = env
	c.Stdout, c.Stderr = out, out
	c.SysProcAttr = supervisorAttr()
	c.WaitDelay = time.Second // an engine that lost its supervisor keeps the output open
	pipe, err := c.StdinPipe()
	if err != nil {
		return nil, err
	}
	if err := c.Start(); err != nil {
		return nil, err
	}
	p := &process{c, pipe, make(chan struct{})}
	go func() {
		_ = c.Wait()
		stopLeftovers(binary) // only finds something when the supervisor itself was killed
		close(p.done)
	}()
	return p, nil
}

func (p *process) alive() bool {
	select {
	case <-p.done:
		return false
	default:
		return true
	}
}

func (p *process) stop() {
	_ = p.pipe.Close()
	select {
	case <-p.done:
	case <-time.After(stopTime):
		_ = p.cmd.Process.Kill()
		<-p.done
	}
}

// why explains the end of a process that never became ready.
func (p *process) why(o *output) string {
	switch p.cmd.ProcessState.ExitCode() {
	case exitMissing:
		return whyMissing
	case exitUnsafe:
		return whyUnsafe
	}
	return o.why()
}
