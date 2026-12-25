package hardware

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"runtime"
	"slices"
	"sync"
	"time"

	"localai/internal/storage"
)

// Child probes in a process of its own, because the library of a graphics driver may crash or hang and would take the app with it.
type Child struct {
	Program string
	Args    []string

	mu   sync.Mutex
	skip []string // parts that crashed or hung; they are left out until the app starts again
}

type childRequest struct {
	Folder   string        `json:"folder"`
	Override Override      `json:"override"`
	Time     time.Duration `json:"time"`
	Skip     []string      `json:"skip"`
}

const (
	childOutput = 1 << 20
	startTime   = 500 * time.Millisecond // for starting the process, taken from the time there is
	usualTime   = 5 * time.Second
)

// risky lists the parts that run code of a driver, the most likely one to fail first.
var risky = []string{PartGPUDriver, PartGPU}

// NewChild uses the app's own program with "worker hardware".
func NewChild() (*Child, error) {
	self, err := os.Executable()
	if err != nil {
		return nil, err
	}
	return &Child{Program: self, Args: []string{"worker", "hardware"}}, nil
}

// RunChild does one probe. The app calls it in a process of its own.
func RunChild(stdin io.Reader, stdout io.Writer) error {
	var q childRequest
	if err := json.NewDecoder(io.LimitReader(stdin, childOutput)).Decode(&q); err != nil {
		return err
	}
	ctx, stop := context.WithTimeout(context.Background(), q.Time)
	defer stop()
	return json.NewEncoder(stdout).Encode(probe(ctx, Options{Folder: q.Folder, Override: q.Override, System: storage.MachineFacts()}, q.Skip))
}

// Probe does what the function Probe does. After a crash it tries again without the part that is the likely cause.
func (c *Child) Probe(ctx context.Context, o Options) Profile {
	for {
		c.mu.Lock()
		skip := slices.Clone(c.skip)
		c.mu.Unlock()
		p, err := c.once(ctx, o, skip)
		if err == nil {
			// A driver library that hangs would cost the whole time again at every look.
			if slices.ContainsFunc(p.Unknown, func(m Missing) bool { return m.Part == PartGPUDriver && m.Reason == Timeout }) {
				c.leaveOut(len(skip), PartGPUDriver)
			}
			return p
		}
		if ctx.Err() != nil || len(skip) >= len(risky) {
			// The rest needs no driver, so it is safe here. Without it the app would not even know its memory.
			p := probe(ctx, o, risky)
			for i := range p.Unknown {
				if p.Unknown[i].Reason == Skipped {
					p.Unknown[i].Detail = err.Error()
				}
			}
			return p
		}
		c.leaveOut(len(skip), risky[len(skip)])
	}
}

// leaveOut adds a part, unless another call has added one since.
func (c *Child) leaveOut(had int, part string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.skip) == had && !slices.Contains(c.skip, part) {
		c.skip = append(c.skip, part)
	}
}

func (c *Child) once(ctx context.Context, o Options, skip []string) (Profile, error) {
	left := usualTime
	if end, ok := ctx.Deadline(); ok {
		left = time.Until(end)
	}
	q, err := json.Marshal(childRequest{Folder: o.Folder, Override: o.Override, Time: max(left-startTime, startTime), Skip: skip})
	if err != nil {
		return Profile{}, err
	}
	ctx, stop := context.WithTimeout(ctx, left)
	defer stop()
	cmd := exec.CommandContext(ctx, c.Program, c.Args...)
	cmd.WaitDelay = startTime
	cmd.Stdin = bytes.NewReader(q)
	out := &limited{}
	cmd.Stdout = out
	if err := cmd.Run(); err != nil {
		return Profile{}, err
	}
	var p Profile
	if err := json.Unmarshal(out.Bytes(), &p); err != nil {
		return Profile{}, err
	}
	if p.OS.System != runtime.GOOS {
		return Profile{}, io.ErrUnexpectedEOF
	}
	return p, nil
}

type limited struct{ b []byte }

func (l *limited) Bytes() []byte { return l.b }

func (l *limited) Write(b []byte) (int, error) {
	if len(l.b)+len(b) > childOutput {
		return 0, io.ErrShortWrite
	}
	l.b = append(l.b, b...)
	return len(b), nil
}
