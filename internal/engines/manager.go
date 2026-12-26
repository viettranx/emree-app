// Package engines starts, watches and stops the llama-server processes that run the language models.
package engines

import (
	"context"
	"path/filepath"
	"sync"
	"time"

	"localai/internal/llm"
	"localai/internal/logging"
)

// AllLayers puts the whole model on the graphics device.
const AllLayers = -1

const (
	defaultIdle      = 10 * time.Minute
	defaultMinWindow = 8192
)

// Launch says what to run for a role. Two roles with the same Model, Binary and File share one engine.
type Launch struct {
	Model       string // names the exact model and its compression
	Binary      string // full path of llama-server
	File        string // full path of the model
	Table       string // full path of the part that is read from the disk when it is needed, instead of being held in memory; empty means none
	Vision      string // full path of the part for pictures and sound; empty means without
	VisionOnCPU bool   // the graphics device has no room for that part
	Window      int    // tokens
	MinWindow   int    // the smallest window to fall back to; 0 means 8192
	Layers      int    // layers on the graphics device: a number, AllLayers, or 0 for the processor only
	// Experts is the number of layers whose experts stay in main memory while the rest is on the graphics device. When its memory
	// turns out to be short, more of them go there, up to MaxExperts, before the window gets smaller.
	Experts, MaxExperts int
	Device              string // a name from --list-devices; empty lets the engine choose
	Reader              bool   // only reads the words in pictures: it needs the graphics device, and its answers hold marks for the places
	Basalt              bool   // Binary is Basalt instead of llama-server. File holds the part for pictures too.
}

func (l Launch) ok() bool {
	return l.Model != "" && filepath.IsAbs(l.Binary) && filepath.IsAbs(l.File) && (l.Vision == "" || filepath.IsAbs(l.Vision)) && (l.Table == "" || filepath.IsAbs(l.Table)) && l.Window > 0 && l.Layers >= AllLayers
}

func (l Launch) sameModel(o Launch) bool {
	return l.Model == o.Model && l.Binary == o.Binary && l.File == o.File
}

// Phase is where an engine is in its life.
type Phase string

const (
	Starting Phase = "starting"
	Ready    Phase = "ready"
	Stopped  Phase = "stopped"
	Failed   Phase = "failed" // no way to run the model worked
)

// State tells the rest of the app what an engine does. The person must be told when Reduced is true.
type State struct {
	Model   string
	Phase   Phase
	Window  int    // the window in use or being tried
	Wanted  int    // the window that was asked for
	Vision  bool   // reads pictures
	CPUOnly bool   // runs on the processor only
	Experts int    // layers whose experts are in main memory
	Reduced bool   // a smaller window, or the processor instead of the graphics device
	Reason  string // why it is reduced or failed: memory, exit, timeout, silent, missing, unsafe, answer, port or model
}

// Speed is in tokens per second. Zero means that this answer was too short to tell.
type Speed struct {
	Model   string
	Window  int
	CPUOnly bool
	Read    float64
	Write   float64
}

// Config connects the manager to the rest of the app.
type Config struct {
	// Resolve chooses what to run. It returns llm.ErrNoModel when nothing is installed for the role.
	// It runs on every Use, so its answer must not change only because the model itself now fills the memory.
	Resolve func(ctx context.Context, role llm.Role) (Launch, error)
	// Idle is how long an unused model stays loaded. It is asked each time; nil means 10 minutes.
	Idle func() time.Duration
	// MaxLoaded is how many models may be loaded at once; 0 means one.
	MaxLoaded int
	// OnState may be nil. It must return quickly and must not call the manager.
	OnState func(State)
	// OnSpeed may be nil. It gets the measured speed after answers that are long enough to tell.
	OnSpeed func(Speed)
	Log     *logging.Log
}

// Manager is the llm.Source of the app.
type Manager struct {
	cfg    Config
	limits limits
	life   context.Context // ends when the manager closes
	end    context.CancelFunc

	mu      sync.Mutex
	engines []*engine
	changed chan struct{} // closed and replaced when an engine is released or gone
}

// limits are fields so that tests need not wait for real times.
type limits struct {
	poll    time.Duration   // between two health checks
	load    time.Duration   // longest load of a model
	silence time.Duration   // longest time without progress while answering
	settle  time.Duration   // time for a crash to be noticed after a broken answer
	backoff []time.Duration // before each restart; after as many crashes in a row the engine is reduced
}

// New returns a manager with nothing loaded.
func New(cfg Config) *Manager {
	if cfg.Idle == nil {
		cfg.Idle = func() time.Duration { return defaultIdle }
	}
	cfg.MaxLoaded = max(cfg.MaxLoaded, 1)
	m := &Manager{cfg: cfg, changed: make(chan struct{}), limits: limits{
		poll:    100 * time.Millisecond,
		load:    5 * time.Minute,
		silence: 5 * time.Minute, // a slow processor needs minutes for one batch of a long prompt
		settle:  500 * time.Millisecond,
		backoff: []time.Duration{time.Second, 2 * time.Second, 4 * time.Second},
	}}
	m.life, m.end = context.WithCancel(context.Background())
	return m
}

// Use implements llm.Source. When another model is in use and there is no room, it waits for the release of that model,
// so a caller must not hold one role while it asks for another.
func (m *Manager) Use(ctx context.Context, role llm.Role) (llm.Model, func(), error) {
	want, err := m.cfg.Resolve(ctx, role)
	if err != nil {
		return nil, nil, err
	}
	if !want.ok() {
		return nil, nil, failed("bad_launch")
	}
	e, err := m.open(ctx, want)
	if err != nil && want.Basalt && ctx.Err() == nil {
		// Whoever resolves heard through OnState that it failed, and names a model for the usual engine now.
		if other, rerr := m.cfg.Resolve(ctx, role); rerr == nil && other.ok() && !other.Basalt {
			e, err = m.open(ctx, other)
		}
	}
	if err != nil {
		return nil, nil, err
	}
	h := &model{e: e}
	return h, sync.OnceFunc(func() {
		h.released.Store(true)
		m.release(e)
	}), nil
}

// open returns an engine that answers, with one more holder.
func (m *Manager) open(ctx context.Context, want Launch) (*engine, error) {
	e, err := m.take(ctx, want)
	if err != nil {
		return nil, err
	}
	if _, err := e.ready(ctx); err != nil {
		m.release(e)
		return nil, err
	}
	return e, nil
}

// take returns the engine for a launch, with one more holder. It makes room first when needed.
func (m *Manager) take(ctx context.Context, want Launch) (*engine, error) {
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		m.mu.Lock()
		if m.life.Err() != nil {
			m.mu.Unlock()
			return nil, failed("closed")
		}
		e, victim := m.pick(want)
		if e != nil {
			e.holders++
			e.uses++
			m.mu.Unlock()
			return e, nil
		}
		if victim != nil {
			victim.stopping = true
			m.mu.Unlock()
			m.retire(victim)
			continue
		}
		changed := m.changed
		m.mu.Unlock()
		select {
		case <-changed:
		case <-ctx.Done():
		}
	}
}

// pick finds or adds the engine to use, or names an unused one that must stop first. Neither means: wait. m.mu is held.
func (m *Manager) pick(want Launch) (use, victim *engine) {
	for _, e := range m.engines {
		if e.stopping || !e.launch.sameModel(want) {
			continue
		}
		// A model in use is shared as it is: opening it again would break the answer that is being written.
		// Without the part for pictures and sound it cannot do the work, so that has to wait for the end of the answer.
		if e.holders > 0 && want.Vision != "" && e.launch.Vision == "" {
			return nil, nil
		}
		if e.holders > 0 || e.launch == want && !e.failed.Load() {
			return e, nil
		}
		return nil, e
	}
	if len(m.engines) < m.cfg.MaxLoaded {
		e := newEngine(m, want)
		m.engines = append(m.engines, e)
		return e, nil
	}
	for _, e := range m.engines {
		if e.holders == 0 && !e.stopping && (victim == nil || e.last.Before(victim.last)) {
			victim = e
		}
	}
	return nil, victim
}

func (m *Manager) release(e *engine) {
	m.mu.Lock()
	defer m.mu.Unlock()
	e.holders--
	if e.holders > 0 {
		return
	}
	e.last = time.Now()
	uses, idle := e.uses, m.cfg.Idle()
	if idle <= 0 {
		idle = defaultIdle
	}
	time.AfterFunc(idle, func() {
		m.mu.Lock()
		unused := e.holders == 0 && e.uses == uses && !e.stopping
		if unused {
			e.stopping = true
		}
		m.mu.Unlock()
		if unused {
			m.retire(e)
		}
	})
	m.wake()
}

// retire stops an engine that was marked as stopping, and forgets it once its memory is free.
func (m *Manager) retire(e *engine) {
	e.close()
	m.mu.Lock()
	defer m.mu.Unlock()
	for i, x := range m.engines {
		if x == e {
			m.engines = append(m.engines[:i], m.engines[i+1:]...)
			break
		}
	}
	m.wake()
}

// wake makes every waiting call look again. m.mu is held.
func (m *Manager) wake() {
	close(m.changed)
	m.changed = make(chan struct{})
}

// Unload stops a model that nobody uses, so that its files can be removed. It returns false when the model is in use.
func (m *Manager) Unload(model string) bool {
	m.mu.Lock()
	var mine []*engine
	for _, e := range m.engines {
		if e.launch.Model != model {
			continue
		}
		if e.holders > 0 {
			m.mu.Unlock()
			return false
		}
		if !e.stopping {
			e.stopping = true
			mine = append(mine, e)
		}
	}
	m.mu.Unlock()
	for _, e := range mine {
		m.retire(e)
	}
	return true
}

// Rest stops every model that nobody uses, to make room for something else.
func (m *Manager) Rest() {
	m.mu.Lock()
	var mine []*engine
	for _, e := range m.engines {
		if e.holders == 0 && !e.stopping {
			e.stopping = true
			mine = append(mine, e)
		}
	}
	m.mu.Unlock()
	for _, e := range mine {
		m.retire(e)
	}
}

// Close stops all engines, also those in use, and returns when they are gone.
func (m *Manager) Close() {
	m.end()
	for {
		m.mu.Lock()
		if len(m.engines) == 0 {
			m.mu.Unlock()
			return
		}
		for _, e := range m.engines {
			if !e.stopping {
				e.stopping = true
				go m.retire(e)
			}
		}
		changed := m.changed
		m.mu.Unlock()
		<-changed
	}
}
