package engines

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"sync/atomic"
	"time"

	"localai/internal/llm"
	"localai/internal/logging"
)

// Reasons an engine did not start or stopped.
const (
	whyMemory  = "memory"
	whyExit    = "exit"
	whyTimeout = "timeout"
	whySilent  = "silent"  // it runs but makes no progress
	whyMissing = "missing" // the program cannot be started
	whyUnsafe  = "unsafe"  // it cannot be tied to the life of the app
	whyAnswer  = "answer"  // it answers nonsense
	whyPort    = "port"    // another program took the port first
	whyModel   = "model"   // the model was made for a smaller window
)

const portTries = 3

// failed is an llm.ErrEngine with a code. Codes come from this package only, never from the engine.
func failed(code string) error { return fmt.Errorf("%w (%s)", llm.ErrEngine, code) }

// step is one way to run a model.
type step struct {
	window  int
	layers  int
	experts int // layers whose experts stay in main memory
}

// steps lists the ways to run a model, best first: more experts in main memory, smaller windows, then the processor only.
func steps(l Launch) []step {
	least := l.MinWindow
	if least <= 0 {
		least = defaultMinWindow
	}
	out := []step{{l.Window, l.Layers, l.Experts}}
	if l.Reader { // a smaller window would cut off pages, and the processor takes too long
		return out
	}
	experts := l.Experts
	if l.Layers != 0 && l.MaxExperts > experts {
		if some := experts + max(1, l.MaxExperts/5); some < l.MaxExperts { // moving all at once would cost more speed than needed
			out = append(out, step{l.Window, l.Layers, some})
		}
		experts = l.MaxExperts
		out = append(out, step{l.Window, l.Layers, experts})
	}
	for w := l.Window / 2; w >= least; w /= 2 {
		out = append(out, step{w, l.Layers, experts})
	}
	if l.Layers != 0 && !l.Basalt { // Basalt has no way without the card
		out = append(out, step{out[len(out)-1].window, 0, 0})
	}
	return out
}

// engine is one model and the process that runs it. The process may be replaced after a crash.
type engine struct {
	m      *Manager
	launch Launch
	steps  []step

	// Guarded by Manager.mu.
	holders  int
	uses     int
	stopping bool
	last     time.Time

	turn    chan struct{} // the engine writes one answer at a time; waiting here keeps the wait out of the silence limit
	window  atomic.Int64
	onCPU   atomic.Bool
	crashes atomic.Int32 // in a row, without a full answer in between
	failed  atomic.Bool

	start  chan struct{} // guards the fields below; a channel so that waiting can be given up
	run    *running
	at     int    // index in steps
	reason string // why at is not 0
	closed bool
}

// running is a process that answers.
type running struct {
	p      *process
	c      *client
	out    *output
	silent atomic.Bool
}

func (r *running) why() string {
	if r.silent.Load() {
		return whySilent
	}
	return r.out.why()
}

func newEngine(m *Manager, l Launch) *engine {
	return &engine{m: m, launch: l, steps: steps(l), turn: make(chan struct{}, 1), start: make(chan struct{}, 1)}
}

// lock takes a channel used as a lock, or gives up with ctx.
func lock(ctx context.Context, c chan struct{}) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	select {
	case c <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// ready returns the running process. It starts one when there is none, and after a crash it waits longer each time.
func (e *engine) ready(caller context.Context) (*running, error) {
	ctx, cancel := context.WithCancel(caller)
	defer cancel()
	defer context.AfterFunc(e.m.life, cancel)()

	r, err := e.readyIn(ctx)
	if err != nil && ctx.Err() != nil {
		if caller.Err() != nil {
			return nil, caller.Err()
		}
		return nil, failed("closed")
	}
	return r, err
}

func (e *engine) readyIn(ctx context.Context) (*running, error) {
	if err := lock(ctx, e.start); err != nil {
		return nil, err
	}
	defer func() { <-e.start }()

	if e.closed {
		return nil, failed("closed")
	}
	if e.run != nil {
		if e.run.p.alive() {
			return e.run, nil
		}
		why := e.run.why()
		e.run = nil
		n := int(e.crashes.Add(1))
		e.m.cfg.Log.Fail("engine.crashed", logging.ID("model", e.launch.Model), logging.ID("reason", why), logging.Num("in_a_row", int64(n)))
		waits := e.m.limits.backoff
		if n >= len(waits) || why == whyMemory {
			e.reduce(e.at+1, why)
			e.crashes.Store(0)
		}
		select {
		case <-time.After(waits[min(n, len(waits))-1]):
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}

	ports := 0
	for e.at < len(e.steps) {
		e.tell(Starting)
		began := time.Now()
		r, window, why := e.try(ctx, e.steps[e.at])
		if err := ctx.Err(); err != nil {
			if r != nil {
				r.p.stop()
			}
			e.tell(Stopped)
			return nil, err
		}
		if why == "" {
			e.run = r
			e.window.Store(int64(window))
			e.onCPU.Store(e.steps[e.at].layers == 0)
			e.tell(Ready)
			e.m.cfg.Log.Info("engine.ready", logging.ID("model", e.launch.Model), logging.Num("window", int64(window)), logging.Took("load", time.Since(began)))
			return r, nil
		}
		e.m.cfg.Log.Fail("engine.not_started", logging.ID("model", e.launch.Model), logging.ID("reason", why), logging.Num("window", int64(e.steps[e.at].window)))
		switch why {
		case whyPort:
			if ports++; ports >= portTries {
				e.reduce(len(e.steps), why)
			}
		case whyMissing, whyUnsafe, whyAnswer: // no window helps
			e.reduce(len(e.steps), why)
		case whyTimeout: // a smaller window does not cure a graphics driver that hangs
			e.reduce(max(e.at+1, len(e.steps)-1), why)
		default:
			e.reduce(e.at+1, why)
		}
	}
	e.failed.Store(true)
	e.tell(Failed)
	if e.reason == whyMemory {
		return nil, llm.ErrNoMemory
	}
	return nil, failed(e.reason)
}

func (e *engine) reduce(at int, why string) { e.at, e.reason = at, why }

func (e *engine) tell(p Phase) {
	if e.m.cfg.OnState == nil {
		return
	}
	s := e.steps[min(e.at, len(e.steps)-1)]
	window := s.window
	if p == Ready {
		window = int(e.window.Load())
	}
	why := e.reason
	if why == "" && window < e.launch.Window {
		why = whyModel
	}
	e.m.cfg.OnState(State{
		Model: e.launch.Model, Phase: p, Window: window, Wanted: e.launch.Window, Vision: e.launch.Vision != "",
		CPUOnly: s.layers == 0, Experts: s.experts, Reduced: window < e.launch.Window || s.layers == 0 && e.launch.Layers != 0, Reason: why,
	})
}

// Shorter runs say little about the speed.
const (
	leastRead  = 512
	leastWrite = 32
)

func (e *engine) measured(t timings) {
	if e.m.cfg.OnSpeed == nil {
		return
	}
	s := Speed{Model: e.launch.Model, Window: int(e.window.Load()), CPUOnly: e.onCPU.Load()}
	if t.ReadTokens >= leastRead {
		s.Read = max(t.ReadSpeed, 0)
	}
	if t.WriteTokens >= leastWrite {
		s.Write = max(t.WriteSpeed, 0)
	}
	if s.Read > 0 || s.Write > 0 {
		e.m.cfg.OnSpeed(s)
	}
}

// try starts the engine once. why is empty on success; otherwise no process is left.
func (e *engine) try(ctx context.Context, s step) (r *running, window int, why string) {
	addr, err := freePort()
	if err != nil {
		return nil, 0, whyPort
	}
	key, name := random(32), random(16)
	c, err := newClient(addr, key)
	if err != nil {
		return nil, 0, whyPort
	}
	args, env := arguments(e.launch, s, addr), environment(key, name)
	if e.launch.Basalt {
		c.basalt, c.picture = true, basaltPicture(e.launch.Model)
		args, env = basaltArguments(e.launch, s, addr, name), basaltEnvironment(e.launch.Binary, key)
	}
	r = &running{c: c, out: &output{}}
	if r.p, err = startProcess(e.launch.Binary, args, env, r.out); err != nil {
		return nil, 0, whyMissing
	}
	defer func() {
		if why != "" {
			r.p.stop()
			r = nil
		}
	}()

	ctx, cancel := context.WithTimeout(ctx, e.m.limits.load)
	defer cancel()
	for !c.healthy(ctx) {
		select {
		case <-r.p.done:
			return r, 0, r.p.why(r.out)
		case <-ctx.Done():
			return r, 0, whyTimeout
		case <-time.After(e.m.limits.poll):
		}
	}
	// Another program on the port could also call itself healthy. Only our engine knows the name it was given.
	got, err := c.props(ctx)
	switch {
	case !r.p.alive():
		return r, 0, r.p.why(r.out)
	case ctx.Err() != nil:
		return r, 0, whyTimeout
	case err != nil || got.Name != name || got.Settings.Window <= 0:
		return r, 0, whyAnswer
	}
	return r, min(got.Settings.Window, s.window), "" // the engine lowers it to what the model was made for
}

// close stops the process for good.
func (e *engine) close() {
	e.start <- struct{}{}
	defer func() { <-e.start }()
	e.closed = true
	if e.run != nil {
		e.run.p.stop()
		e.run = nil
		e.tell(Stopped)
		e.m.cfg.Log.Info("engine.stopped", logging.ID("model", e.launch.Model))
	}
}

func freePort() (netip.AddrPort, error) {
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return netip.AddrPort{}, err
	}
	addr, err := netip.ParseAddrPort(l.Addr().String())
	return addr, errors.Join(err, l.Close())
}

func random(bytes int) string {
	b := make([]byte, bytes)
	_, _ = rand.Read(b) // never fails
	return hex.EncodeToString(b)
}
