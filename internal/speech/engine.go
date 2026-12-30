package speech

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Launch says what to load.
type Launch struct {
	Library string // folder with the engine
	Model   string // full path of the model
	CPU     bool   // do not use the graphics device
}

// Engine is one loaded model in its own process. It answers one question at a time.
type Engine struct {
	// Device is what the engine calculates on, such as "metal" or "cpu".
	Device string

	mu   sync.Mutex
	cmd  *exec.Cmd
	in   io.WriteCloser
	out  *bufio.Reader
	gone bool
	once sync.Once
	end  context.CancelFunc
}

// Program is what starts the process: usually the app itself with "worker speech". Tests replace it.
type Program struct {
	Path string
	Args []string
}

// worker lies next to the engine where the engine is made for another processor than the app: a process cannot load such a library.
const worker = "speech-worker.exe"

// For returns the program for the engine in a folder: the worker that lies there, or else the app itself.
func For(library string) (Program, error) {
	if info, err := os.Stat(filepath.Join(library, worker)); err == nil && info.Mode().IsRegular() {
		return Program{Path: filepath.Join(library, worker)}, nil
	}
	self, err := os.Executable()
	return Program{Path: self, Args: []string{"worker", "speech"}}, err
}

// Installed reports whether the engine is in the folder.
func Installed(library string) bool {
	info, err := os.Stat(filepath.Join(library, libraryName()))
	return err == nil && info.Mode().IsRegular()
}

// Open starts the engine and loads the model. When the graphics device refuses, it tries once more on the processor.
func Open(ctx context.Context, p Program, l Launch) (*Engine, error) {
	if !filepath.IsAbs(l.Library) || !filepath.IsAbs(l.Model) || !Installed(l.Library) {
		return nil, &Error{CodeMissing}
	}
	e, err := open(ctx, p, l)
	if err != nil && !l.CPU && ctx.Err() == nil && fromDevice(err) {
		l.CPU = true
		return open(ctx, p, l)
	}
	return e, err
}

func fromDevice(err error) bool {
	e, ok := err.(*Error)
	return ok && (e.Code == CodeDevice || e.Code == CodeMemory || e.Code == CodeCrashed)
}

func open(ctx context.Context, p Program, l Launch) (*Engine, error) {
	life, end := context.WithCancel(context.Background())
	cmd := exec.CommandContext(life, p.Path, p.Args...)
	cmd.Env = environment()
	cmd.Dir = l.Library
	cmd.WaitDelay = time.Second
	hideWindow(cmd)
	in, err := cmd.StdinPipe()
	if err != nil {
		end()
		return nil, err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		end()
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		end()
		return nil, err
	}
	e := &Engine{cmd: cmd, in: in, out: bufio.NewReader(out), end: end}
	a, err := e.ask(ctx, question{Load: &load{Library: l.Library, Model: l.Model, CPU: l.CPU}}, nil, maxLoad)
	if err != nil {
		e.Close()
		return nil, err
	}
	e.Device = strings.ToLower(a.Device)
	return e, nil
}

// Hear returns what is said in at most a minute of sound. The times count from the beginning of the sound.
// Ending ctx also ends the engine, because it cannot stop in the middle of a piece.
func (e *Engine) Hear(ctx context.Context, sound []byte, o Options) (Heard, error) {
	if len(sound)%2 != 0 || len(sound) > maxSound || len(o.Words) > maxWords {
		return Heard{}, &Error{CodeSound}
	}
	a, err := e.ask(ctx, question{Sound: len(sound), Options: o}, sound, maxHear)
	if err != nil || a.Heard == nil {
		return Heard{}, err
	}
	return *a.Heard, nil
}

func (e *Engine) ask(ctx context.Context, q question, sound []byte, most time.Duration) (reply, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.gone {
		return reply{}, ErrClosed
	}
	if err := ctx.Err(); err != nil {
		return reply{}, err
	}
	limited, cancel := context.WithTimeout(ctx, most)
	defer cancel()
	forget := context.AfterFunc(limited, e.end) // ends the process, which ends the reading below
	defer forget()
	head, err := json.Marshal(q)
	if err != nil {
		return reply{}, err
	}
	if len(head) >= maxHead {
		return reply{}, &Error{CodeSound}
	}
	var a reply
	if _, err = e.in.Write(append(head, '\n')); err == nil {
		_, err = e.in.Write(sound)
	}
	if err == nil {
		var line []byte
		if line, err = readLine(e.out, maxReply); err == nil {
			err = json.Unmarshal(line, &a)
		}
	}
	switch {
	case limited.Err() != nil || err != nil:
		e.gone = true
		e.end()
		if ctx.Err() != nil {
			return reply{}, ctx.Err()
		}
		if limited.Err() != nil {
			return reply{}, &Error{CodeTime}
		}
		return reply{}, &Error{CodeCrashed}
	case a.Error != "":
		return reply{}, &Error{a.Error}
	}
	return a, nil
}

// Close ends the engine and frees its memory. It may be called more than once, also while a question is open.
func (e *Engine) Close() {
	e.once.Do(func() {
		e.end()
		e.mu.Lock()
		defer e.mu.Unlock()
		e.gone = true
		_ = e.in.Close()
		_ = e.cmd.Wait()
	})
}

// environment passes only what the system's own libraries need. Everything else may hold secrets or change the engine.
func environment() []string {
	var out []string
	for _, k := range []string{"HOME", "TMPDIR", "SystemRoot", "windir", "TEMP", "TMP", "LOCALAPPDATA", "ProgramFiles", "ProgramData"} {
		if v, ok := os.LookupEnv(k); ok {
			out = append(out, k+"="+v)
		}
	}
	return out
}
