package engines

import (
	"context"
	"errors"
	"sync/atomic"
	"time"

	"localai/internal/llm"
)

// model is what a holder gets. It stays valid when the process is replaced.
type model struct {
	e        *engine
	released atomic.Bool
}

func (m *model) ID() string { return m.e.launch.Model }

// Window may become smaller when the engine had to be started again after crashes.
func (m *model) Window() int { return int(m.e.window.Load()) }

// Count counts the prompt as it would be sent.
func (m *model) Count(ctx context.Context, q llm.Request) (int, error) {
	r, err := m.ready(ctx)
	if err != nil {
		return 0, err
	}
	n, err := r.c.count(ctx, q)
	if err != nil {
		return 0, m.explain(ctx, r, err)
	}
	return n, nil
}

func (m *model) Generate(ctx context.Context, q llm.Request, onPiece func(llm.Piece)) (llm.Answer, error) {
	if q.MaxTokens <= 0 {
		return llm.Answer{}, errors.New("a request needs the longest answer length")
	}
	if err := lock(ctx, m.e.turn); err != nil {
		return llm.Answer{}, err
	}
	defer func() { <-m.e.turn }()

	r, err := m.ready(ctx)
	if err != nil {
		return llm.Answer{}, err
	}
	n, err := r.c.count(ctx, q)
	if err != nil {
		return llm.Answer{}, m.explain(ctx, r, err)
	}
	if n > m.Window()-q.MaxTokens {
		return llm.Answer{}, llm.ErrTooLong
	}
	a, err := r.c.generate(ctx, q, m.e.m.limits.silence, onPiece, m.e.measured)
	if a.PromptTokens == 0 {
		a.PromptTokens = n
	}
	if err != nil {
		return a, m.explain(ctx, r, err)
	}
	m.e.crashes.Store(0)
	return a, nil
}

func (m *model) ready(ctx context.Context) (*running, error) {
	if m.released.Load() {
		return nil, failed("released")
	}
	return m.e.ready(ctx)
}

// explain turns a failed call into the error for the caller, and lets a dying process finish dying so that the next call starts a new one.
func (m *model) explain(ctx context.Context, r *running, err error) error {
	switch {
	case ctx.Err() != nil:
		return ctx.Err()
	case errors.Is(err, errSilent):
		r.silent.Store(true)
		r.p.stop()
	case errors.Is(err, errBroken):
		select {
		case <-r.p.done:
			if r.why() == whyMemory {
				return llm.ErrNoMemory
			}
		case <-time.After(m.e.m.limits.settle):
		case <-ctx.Done():
		}
	}
	return err
}
