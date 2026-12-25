package speak

import (
	"bufio"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

var (
	// ErrEngine means that the engine does not start or has ended.
	ErrEngine = errors.New("the voice engine does not work")
	errLine   = errors.New("the engine cannot read this sentence")
)

const (
	threads  = "4" // more are not faster
	maxStart = 2 * time.Minute
	maxRead  = 3 * time.Minute // for one sentence, also on a slow computer
)

//go:embed reader.py
var program string

// Engine says sentences.
type Engine interface {
	// Say writes a WAV of 48,000 samples a second to a file.
	Say(ctx context.Context, text, voice, to string) error
	Close()
}

type python struct {
	cmd *exec.Cmd
	in  io.WriteCloser
	out *bufio.Reader
	end context.CancelFunc
	one sync.Once
}

// Open starts the engine. models is the folder with its files. It ends by itself when the app is gone, because its input ends then.
func Open(ctx context.Context, interpreter, models string) (Engine, error) {
	life, end := context.WithCancel(context.Background())
	c := exec.CommandContext(life, interpreter, "-I", "-B", "-X", "utf8", "-c", program, models, threads)
	c.Env = environment()
	c.WaitDelay = time.Second
	hideWindow(c)
	in, err := c.StdinPipe()
	if err != nil {
		end()
		return nil, err
	}
	out, err := c.StdoutPipe()
	if err != nil {
		end()
		return nil, err
	}
	if err := c.Start(); err != nil {
		end()
		return nil, errors.Join(ErrEngine, err)
	}
	p := &python{cmd: c, in: in, out: bufio.NewReader(out), end: end}
	if a, err := p.answer(ctx, maxStart); err != nil || !a.Ready {
		p.Close()
		return nil, errors.Join(ErrEngine, err)
	}
	return p, nil
}

// passed are the names of what the engine may see of the environment. The second line is for Windows.
var passed = []string{"HOME", "PATH", "LANG", "TMPDIR",
	"USERPROFILE", "SYSTEMDRIVE", "SYSTEMROOT", "TEMP", "TMP", "APPDATA", "LOCALAPPDATA", "PROGRAMDATA"}

// environment leaves out what could make Python load other files or reach the network.
func environment() []string {
	out := []string{"HF_HUB_OFFLINE=1"}
	for _, v := range os.Environ() {
		if name, _, _ := strings.Cut(v, "="); slices.Contains(passed, strings.ToUpper(name)) {
			out = append(out, v)
		}
	}
	return out
}

type reply struct {
	Ready bool `json:"ready"`
	OK    bool `json:"ok"`
}

// answer waits for one line. The engine cannot stop in the middle, so the end of ctx ends it.
func (p *python) answer(ctx context.Context, most time.Duration) (a reply, err error) {
	ctx, stop := context.WithTimeout(ctx, most)
	defer stop()
	defer context.AfterFunc(ctx, p.end)()
	line, err := p.out.ReadBytes('\n')
	if err != nil {
		if ctx.Err() != nil {
			return a, context.Cause(ctx)
		}
		return a, errors.Join(ErrEngine, err)
	}
	return a, json.Unmarshal(line, &a)
}

func (p *python) Say(ctx context.Context, text, voice, to string) error {
	b, err := json.Marshal(map[string]string{"text": text, "voice": voice, "out": to})
	if err != nil {
		return err
	}
	if _, err := p.in.Write(append(b, '\n')); err != nil {
		return errors.Join(ErrEngine, err)
	}
	a, err := p.answer(ctx, maxRead)
	if err == nil && !a.OK {
		return errLine
	}
	return err
}

func (p *python) Close() {
	p.one.Do(func() {
		p.end()
		_ = p.cmd.Wait()
	})
}

func fileName(id string, numbers ...int) string {
	for _, n := range numbers {
		id += "-" + strconv.Itoa(n)
	}
	return "speak/" + id + ".wav"
}
