package engines

import (
	"bufio"
	"context"
	"errors"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"localai/internal/llm"
	"localai/internal/logging"
)

func openLog(dir string) *logging.Log {
	l, err := logging.Open(filepath.Join(dir, "logs"))
	if err != nil {
		panic(err)
	}
	return l
}

func fakeLaunch(file string) Launch {
	self, _ := os.Executable()
	return Launch{Model: filepath.Base(file), Binary: self, File: file, Window: 32768, Layers: AllLayers}
}

type bench struct {
	*Manager
	dir string

	mu     sync.Mutex
	launch map[llm.Role]Launch
	idle   time.Duration
	states []State
	speeds []Speed
}

// newBench has a manager whose roles run the named fake engines.
func newBench(t *testing.T, chat, translate string) *bench {
	b := &bench{dir: t.TempDir(), idle: time.Minute, launch: map[llm.Role]Launch{}}
	b.launch[llm.Chat] = fakeLaunch(filepath.Join(b.dir, chat))
	b.launch[llm.Translate] = fakeLaunch(filepath.Join(b.dir, translate))
	log := openLog(b.dir)
	b.Manager = New(Config{
		Resolve: func(_ context.Context, r llm.Role) (Launch, error) {
			b.mu.Lock()
			defer b.mu.Unlock()
			return b.launch[r], nil
		},
		Idle: func() time.Duration { return b.idle },
		OnState: func(s State) {
			b.mu.Lock()
			defer b.mu.Unlock()
			b.states = append(b.states, s)
		},
		OnSpeed: func(s Speed) {
			b.mu.Lock()
			defer b.mu.Unlock()
			b.speeds = append(b.speeds, s)
		},
		Log: log,
	})
	b.limits.poll = 10 * time.Millisecond
	b.limits.backoff = []time.Duration{time.Millisecond, 2 * time.Millisecond, 3 * time.Millisecond}
	t.Cleanup(func() {
		b.Close()
		_ = log.Close()
		for _, f := range []string{chat, translate} {
			for _, s := range starts(t, filepath.Join(b.dir, f)) {
				if answers(s.Addr) {
					t.Error("an engine is still running", s.Addr)
				}
			}
		}
		text, _ := os.ReadFile(filepath.Join(b.dir, "logs", "app.log"))
		if strings.Contains(string(text), "SECRET") || strings.Contains(string(text), b.dir) {
			t.Error("the log holds a prompt or a path")
		}
	})
	return b
}

func (b *bench) use(t *testing.T, r llm.Role) (llm.Model, func()) {
	t.Helper()
	m, release, err := b.Use(t.Context(), r)
	if err != nil {
		t.Fatal(err)
	}
	return m, release
}

func (b *bench) lastState() State {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.states[len(b.states)-1]
}

func (b *bench) started(t *testing.T, name string) []start {
	return starts(t, filepath.Join(b.dir, name))
}

func answers(addr string) bool {
	c, err := net.DialTimeout("tcp", addr, time.Second)
	if err == nil {
		_ = c.Close()
	}
	return err == nil
}

func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		if ok() {
			return
		}
	}
	t.Fatal("never happened:", what)
}

func say(text string) llm.Request {
	return llm.Request{Messages: []llm.Message{{Role: "user", Content: text}}, MaxTokens: 100}
}

func TestAnswerAndSharing(t *testing.T) {
	t.Setenv("LLAMA_ARG_HOST", "0.0.0.0")
	b := newBench(t, "slow", "slow")
	m, release := b.use(t, llm.Chat)
	_, release2 := b.use(t, llm.Translate)
	defer release()
	defer release2()

	if n, err := m.Count(t.Context(), say("một hai ba")); n != 3 || err != nil || m.Window() != 32768 || m.ID() != "slow" {
		t.Fatal(n, err, m.Window(), m.ID())
	}
	call := say("tool")
	call.Tools, call.NoCall = []llm.Tool{{Name: "look", Parameters: []byte(`{}`)}}, true
	call.Messages = append([]llm.Message{{Role: "assistant", Calls: []llm.Call{{ID: "a", Name: "look", Args: "{broken"}}}, {Role: "tool", CallID: "a", Content: "x"}}, call.Messages...)
	if a, err := m.Generate(t.Context(), call, nil); err != nil || a.Stop != llm.StopCall || !slices.Equal(a.Calls, []llm.Call{{ID: "b", Name: "look", Args: `{"path":1}`}}) {
		t.Fatal(a, err)
	}
	q := say("một hai")
	q.Think = true
	var got []llm.Piece
	a, err := m.Generate(t.Context(), q, func(p llm.Piece) { got = append(got, p) })
	want := llm.Answer{Text: "xin chào", Thinking: "hm", Stop: llm.StopDone, PromptTokens: 2, AnswerTokens: 2, Speed: 40}
	if err != nil || !reflect.DeepEqual(a, want) || !slices.Equal(got, []llm.Piece{{Thinking: "hm"}, {Text: "xin "}, {Text: "chào"}}) {
		t.Fatal(a, got, err)
	}

	s := b.started(t, "slow")
	if len(s) != 1 {
		t.Fatal("two roles with one model must share it", len(s))
	}
	if s[0].Leaked {
		t.Error("the environment of the machine reached the engine")
	}
	e := b.engines[0]
	if key := e.run.c.key; len(key) != 64 || strings.Contains(strings.Join(s[0].Args, " "), key) || strings.Contains(strings.Join(e.run.p.cmd.Args, " "), key) {
		t.Error("the key is weak or on a command line")
	}

	wrong := *e.run.c
	wrong.key = "wrong"
	if _, err := wrong.count(t.Context(), q); !errors.Is(err, llm.ErrEngine) || !strings.Contains(err.Error(), "wrong_key") {
		t.Error(err)
	}
}

func TestSpeedIsReportedOnlyWhenItMeansSomething(t *testing.T) {
	b := newBench(t, "chat", "chat")
	m, release := b.use(t, llm.Chat)
	defer release()
	for _, words := range []int{10, 600} {
		if _, err := m.Generate(t.Context(), say(strings.Repeat("từ ", words)), nil); err != nil {
			t.Fatal(err)
		}
	}
	if want := []Speed{{Model: "chat", Window: 32768, Read: 800.5}}; !slices.Equal(b.speeds, want) {
		t.Fatalf("%+v", b.speeds)
	}
}

func TestBadAnswers(t *testing.T) {
	b := newBench(t, "good", "good")
	m, release := b.use(t, llm.Chat)
	for prompt, want := range map[string]error{
		"garbage":                         llm.ErrEngine,
		"cut":                             llm.ErrEngine,
		"refuse":                          llm.ErrTooLong,
		strings.Repeat("a ", 32768-100+1): llm.ErrTooLong,
	} {
		_, err := m.Generate(t.Context(), say(prompt), nil)
		if !errors.Is(err, want) || strings.Contains(err.Error(), "SECRET") {
			t.Errorf("%.10s: %v", prompt, err)
		}
	}
	if _, err := m.Generate(t.Context(), say(strings.Repeat("a ", 32768-100)), nil); err != nil {
		t.Error("a prompt that just fits was refused", err)
	}
	if n := len(b.started(t, "good")); n != 1 {
		t.Error("a bad answer must not restart a living engine", n)
	}
	release()
	release()
	if _, err := m.Generate(t.Context(), say("a"), nil); !errors.Is(err, llm.ErrEngine) {
		t.Error("a released model still answers", err)
	}
}

func TestCancelStopsTheEngine(t *testing.T) {
	b := newBench(t, "good", "good")
	m, release := b.use(t, llm.Chat)
	defer release()
	ctx, cancel := context.WithCancel(t.Context())
	a, err := m.Generate(ctx, say("forever"), func(llm.Piece) { cancel() })
	if err != context.Canceled || a.Text == "" {
		t.Fatal(a, err)
	}
	eventually(t, "the engine stops writing", func() bool {
		_, err := os.Stat(filepath.Join(b.dir, "good.cancelled"))
		return err == nil
	})
	if _, err := m.Generate(t.Context(), say("a"), nil); err != nil || len(b.started(t, "good")) != 1 {
		t.Error("the engine is not usable after a cancel", err)
	}
}

func TestStuckEngineIsReplaced(t *testing.T) {
	b := newBench(t, "good", "good")
	b.limits.silence = 200 * time.Millisecond
	m, release := b.use(t, llm.Chat)
	defer release()
	if _, err := m.Generate(t.Context(), say("stuck"), nil); !errors.Is(err, llm.ErrEngine) {
		t.Fatal(err)
	}
	if _, err := m.Generate(t.Context(), say("a"), nil); err != nil || len(b.started(t, "good")) != 2 {
		t.Fatal(err)
	}
}

func TestCrashes(t *testing.T) {
	b := newBench(t, "good", "good")
	m, release := b.use(t, llm.Chat)
	defer release()
	crash := func() {
		t.Helper()
		if a, err := m.Generate(t.Context(), say("crash"), nil); !errors.Is(err, llm.ErrEngine) || a.Text != "half" {
			t.Fatal(a, err)
		}
	}
	crash()
	if _, err := m.Generate(t.Context(), say("a"), nil); err != nil || m.Window() != 32768 {
		t.Fatal("not restarted", err)
	}
	for range 3 {
		crash()
	}
	if _, err := m.Generate(t.Context(), say("a"), nil); err != nil || m.Window() != 16384 {
		t.Fatal("three crashes in a row must lead to a smaller window", err, m.Window())
	}
	if s := b.lastState(); s.Phase != Ready || !s.Reduced || s.Window != 16384 || s.Wanted != 32768 || s.Reason != whyExit {
		t.Fatalf("the fallback was not told: %+v", s)
	}
}

func TestFallback(t *testing.T) {
	for name, want := range map[string]struct {
		starts int
		state  State
		err    error
	}{
		"memory":   {3, State{Window: 8192, Reduced: true, Reason: whyMemory, Phase: Ready}, nil},
		"driver":   {4, State{Window: 8192, Reduced: true, Reason: whyExit, Phase: Ready, CPUOnly: true}, nil},
		"small":    {1, State{Window: 4096, Reduced: true, Reason: whyModel, Phase: Ready}, nil},
		"never":    {4, State{Window: 8192, Reduced: true, Reason: whyExit, Phase: Failed, CPUOnly: true}, llm.ErrEngine},
		"stranger": {1, State{Window: 8192, Reduced: true, Reason: whyAnswer, Phase: Failed, CPUOnly: true}, llm.ErrEngine},
	} {
		t.Run(name, func(t *testing.T) {
			b := newBench(t, name, name)
			m, release, err := b.Use(t.Context(), llm.Chat)
			want.state.Model, want.state.Wanted = name, 32768
			if !errors.Is(err, want.err) || len(b.started(t, name)) != want.starts || b.lastState() != want.state {
				t.Fatalf("%v, %d starts, %+v", err, len(b.started(t, name)), b.lastState())
			}
			if err == nil {
				if m.Window() != want.state.Window {
					t.Error(m.Window())
				}
				release()
			}
		})
	}
}

func TestMissingProgram(t *testing.T) {
	b := newBench(t, "good", "good")
	l := b.launch[llm.Chat]
	l.Binary = filepath.Join(b.dir, "nothing")
	b.launch[llm.Chat] = l
	if _, _, err := b.Use(t.Context(), llm.Chat); !errors.Is(err, llm.ErrEngine) || b.lastState().Reason != whyMissing {
		t.Fatal(err, b.lastState())
	}
}

func TestSwapWaitsForRelease(t *testing.T) {
	b := newBench(t, "good-a", "good-b")
	_, release := b.use(t, llm.Chat)
	a := b.started(t, "good-a")[0].Addr

	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	if _, _, err := b.Use(ctx, llm.Translate); err != context.DeadlineExceeded || !answers(a) {
		t.Fatal("a model in use was taken away", err)
	}
	time.AfterFunc(30*time.Millisecond, release)
	m, release2 := b.use(t, llm.Translate)
	defer release2()
	if m.ID() != "good-b" || answers(a) {
		t.Fatal("both models are loaded")
	}
}

func TestIdleUnload(t *testing.T) {
	b := newBench(t, "good", "good")
	b.idle = 150 * time.Millisecond
	_, release := b.use(t, llm.Chat)
	addr := b.started(t, "good")[0].Addr
	release()
	_, release = b.use(t, llm.Chat) // taken again in time
	time.Sleep(250 * time.Millisecond)
	if !answers(addr) {
		t.Fatal("unloaded while in use")
	}
	release()
	eventually(t, "the idle engine stops", func() bool { return !answers(addr) })
	_, release = b.use(t, llm.Chat)
	release()
	if len(b.started(t, "good")) != 2 {
		t.Fatal("not loaded again")
	}
}

func TestCloseDuringALoad(t *testing.T) {
	b := newBench(t, "slow", "slow")
	time.AfterFunc(150*time.Millisecond, b.Close)
	if _, _, err := b.Use(t.Context(), llm.Chat); !errors.Is(err, llm.ErrEngine) {
		t.Fatal(err)
	}
	if _, _, err := b.Use(t.Context(), llm.Chat); !errors.Is(err, llm.ErrEngine) {
		t.Fatal(err)
	}
}

// otherApp runs a copy of the test binary that loads a model and then waits to be killed.
func otherApp(t *testing.T, file string) (*exec.Cmd, start) {
	self, _ := os.Executable()
	c := exec.Command(self)
	c.Env = append(os.Environ(), "ENGINES_TEST_APP="+file)
	out, err := c.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = c.Process.Kill()
		_ = c.Wait()
	})
	if line, _ := bufio.NewReader(out).ReadString('\n'); line != "ready\n" {
		t.Fatalf("the other app did not start: %q", line)
	}
	s := starts(t, file)[0]
	if !answers(s.Addr) {
		t.Fatal("its engine does not run")
	}
	return c, s
}

func TestEngineEndsWithAKilledApp(t *testing.T) {
	app, s := otherApp(t, filepath.Join(t.TempDir(), "good"))
	if err := app.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	eventually(t, "the engine ends", func() bool { return !answers(s.Addr) })
}
