package dictate

import (
	"context"
	"errors"
	"sync"
	"time"

	"localai/internal/llm"
	"localai/internal/scheduler"
	"localai/internal/speech"
)

// Engine is a loaded speech model.
type Engine interface {
	Hear(ctx context.Context, sound []byte, o speech.Options) (speech.Heard, error)
	Close()
}

// EarOptions connects the ear to the rest of the app.
type EarOptions struct {
	// Models hands out every other model, and also the one that hears when Choose names none.
	Models llm.Source
	// Choose returns the id of the speech model to hear with, or nothing when a model of the chat hears by itself.
	Choose func(ctx context.Context) (string, error)
	// Open loads the chosen speech model and makes room for it.
	Open func(ctx context.Context) (Engine, error)
	// Beside says whether the model for a role has room next to the speech model.
	Beside func(ctx context.Context, role llm.Role) bool
	// Idle is how long the speech model stays loaded without work.
	Idle func() time.Duration
}

// Ear is a source that lets a small speech model hear when no model of the chat can.
// That model stays loaded between two pieces, and leaves when another one needs its room.
type Ear struct {
	o    EarOptions
	open *scheduler.Slot // one opens at a time

	mu     sync.Mutex
	engine Engine
	id     string
	lost   bool // it failed, so the next use opens a new one
	users  int
	timer  *time.Timer
}

func NewEar(o EarOptions) *Ear { return &Ear{o: o, open: scheduler.NewSlot()} }

func (e *Ear) Use(ctx context.Context, role llm.Role) (llm.Model, func(), error) {
	if role != llm.Hear {
		if e.loaded() && !e.o.Beside(ctx, role) {
			e.Rest()
		}
		return e.o.Models.Use(ctx, role)
	}
	id, err := e.o.Choose(ctx)
	if err != nil {
		return nil, nil, err
	}
	if id == "" {
		return e.o.Models.Use(ctx, role)
	}
	done, err := e.open.Take(ctx)
	if err != nil {
		return nil, nil, err
	}
	defer done()
	e.mu.Lock()
	if e.engine != nil && (e.id != id || e.lost) && e.users == 0 {
		e.close()
	}
	e.users++
	m := e.engine
	e.mu.Unlock()
	if m == nil {
		if m, err = e.o.Open(ctx); err != nil {
			e.release()
			return nil, nil, err
		}
		e.mu.Lock()
		e.engine, e.id, e.lost = m, id, false
		e.mu.Unlock()
	}
	return heard{e, m, id}, sync.OnceFunc(e.release), nil
}

func (e *Ear) release() {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.users--; e.users > 0 || e.engine == nil {
		return
	}
	if e.lost {
		e.close()
		return
	}
	if e.timer != nil {
		e.timer.Stop()
	}
	e.timer = time.AfterFunc(e.o.Idle(), e.Rest)
}

func (e *Ear) loaded() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.engine != nil
}

// Rest unloads the speech model when nobody uses it.
func (e *Ear) Rest() { e.Unload("") }

// Unload does the same for one model, or for any when id is empty. It returns false when that model is in use.
func (e *Ear) Unload(id string) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	if id != "" && id != e.id {
		return true
	}
	if e.users > 0 {
		return false
	}
	e.close()
	return true
}

// Close unloads the speech model also when it is in use.
func (e *Ear) Close() {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.close()
}

// close needs mu.
func (e *Ear) close() {
	if e.timer != nil {
		e.timer.Stop()
	}
	if e.engine != nil {
		e.engine.Close()
	}
	e.engine, e.id, e.lost, e.timer = nil, "", false, nil
}

// heard is the speech model as a model of the app. It only hears.
type heard struct {
	e  *Ear
	m  Engine
	id string
}

func (h heard) ID() string                                      { return h.id }
func (h heard) Window() int                                     { return 0 }
func (h heard) Count(context.Context, llm.Request) (int, error) { return 0, llm.ErrNoEngine }
func (h heard) Generate(context.Context, llm.Request, func(llm.Piece)) (llm.Answer, error) {
	return llm.Answer{}, llm.ErrNoEngine
}

func (h heard) Hear(ctx context.Context, sound []byte, o speech.Options) (speech.Heard, error) {
	got, err := h.m.Hear(ctx, sound, o)
	if bad := (*speech.Error)(nil); err != nil && !(errors.As(err, &bad) && (bad.Code == speech.CodeSound || bad.Code == speech.CodeLanguage)) {
		h.e.mu.Lock()
		h.e.lost = h.e.lost || h.e.engine == h.m
		h.e.mu.Unlock()
	}
	return got, err
}
