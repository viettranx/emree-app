package llm

import (
	"context"
	"errors"
	"sync"
	"time"
)

var errMakeWay = errors.New("the person needs a model")

// Behind keeps long work from holding up the person: when the person asks something, the work stops its own question, waits, and asks it again. When the person needs another model, the work also hands its model back.
type Behind struct {
	// Chosen names the model that a role gets now. Work that uses the same one keeps it loaded.
	Chosen func(ctx context.Context, role Role) string
	// Yield says whether the person wants this at all. Hold is how long the work waits after the last answer, so that models are not swapped with every message.
	Yield func() bool
	Hold  func() time.Duration

	mu     sync.Mutex
	guests int
	quiet  time.Time
	bell   chan struct{} // closed when something changed
	live   map[*behind]bool
}

// First returns a source for the person's own questions.
func (b *Behind) First(s Source) Source { return ahead{b, s} }

// After returns a source for the long work.
func (b *Behind) After(s Source) Source { return follower{b, s} }

type ahead struct {
	b *Behind
	s Source
}

func (a ahead) Use(ctx context.Context, role Role) (Model, func(), error) {
	done := func() {}
	if a.b.Yield() {
		done = a.b.guest(a.b.Chosen(ctx, role), role)
	}
	m, release, err := a.s.Use(ctx, role)
	if err != nil {
		done()
		return nil, nil, err
	}
	return m, func() { release(); done() }, nil
}

func (b *Behind) guest(model string, role Role) (done func()) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.guests++
	swapped := false
	for m := range b.live { // for pictures and sound the same model may have to be opened again with another part
		other := m.model != model || role == Look || role == Hear
		swapped = swapped || other
		m.leave(other)
	}
	return sync.OnceFunc(func() {
		b.mu.Lock()
		defer b.mu.Unlock()
		b.guests--
		if swapped {
			b.quiet = time.Now().Add(b.Hold())
		}
		b.ring()
	})
}

// ring wakes everything that waits. b.mu is held.
func (b *Behind) ring() {
	if b.bell != nil {
		close(b.bell)
		b.bell = nil
	}
}

// wait returns when the person is served.
func (b *Behind) wait(ctx context.Context) error {
	for {
		b.mu.Lock()
		left := time.Until(b.quiet)
		if b.guests == 0 && left <= 0 {
			b.mu.Unlock()
			return ctx.Err()
		}
		if b.bell == nil {
			b.bell = make(chan struct{})
		}
		bell := b.bell
		var later <-chan time.Time
		if b.guests == 0 {
			later = time.After(left)
		}
		b.mu.Unlock()
		select {
		case <-bell:
		case <-later:
		case <-ctx.Done():
			return context.Cause(ctx)
		}
	}
}

type follower struct {
	b *Behind
	s Source
}

func (f follower) Use(ctx context.Context, role Role) (Model, func(), error) {
	m := &behind{b: f.b, open: func(ctx context.Context) (Model, func(), error) { return f.s.Use(ctx, role) }, model: f.b.Chosen(ctx, role)}
	f.b.mu.Lock()
	if f.b.live == nil {
		f.b.live = map[*behind]bool{}
	}
	f.b.live[m] = true
	f.b.mu.Unlock()
	if err := m.take(ctx); err != nil {
		m.end()
		return nil, nil, err
	}
	return m, m.end, nil
}

// behind is a model that can be away for a while. Its calls come one at a time, like those of the work it is for.
type behind struct {
	b     *Behind
	model string
	open  func(context.Context) (Model, func(), error)

	// guarded by b.mu
	m       Model                   // stays when the model was handed back, for what it said about itself
	release func()                  // nil while the model is not held
	stop    context.CancelCauseFunc // ends the loading or the call in progress
	loading bool
	back    bool // the model must be handed back after the call in progress
	over    bool
}

// take loads the model once the person is served.
func (m *behind) take(ctx context.Context) error {
	for {
		if err := m.b.wait(ctx); err != nil {
			return err
		}
		work, stop := context.WithCancelCause(ctx)
		m.b.mu.Lock()
		if m.b.guests > 0 { // somebody came just now, and would wait for this model
			m.b.mu.Unlock()
			stop(nil)
			continue
		}
		m.stop, m.loading = stop, true
		m.b.mu.Unlock()
		got, release, err := m.open(work)
		m.b.mu.Lock()
		m.stop, m.loading = nil, false
		if err == nil {
			m.m, m.release = got, release
			if m.back {
				m.give()
			}
		}
		away := m.back
		m.back = false
		m.b.mu.Unlock()
		stop(nil)
		if away && ctx.Err() == nil {
			continue
		}
		return err
	}
}

// leave makes way. b.mu is held.
func (m *behind) leave(other bool) {
	switch {
	case m.stop == nil && other:
		m.give()
	case m.stop != nil && (other || !m.loading):
		m.back = m.back || other
		m.stop(errMakeWay)
	}
}

// give hands the model back. b.mu is held.
func (m *behind) give() {
	if m.release != nil {
		m.release()
		m.release = nil
	}
}

func (m *behind) end() {
	m.b.mu.Lock()
	defer m.b.mu.Unlock()
	m.over = true
	delete(m.b.live, m)
	m.give()
}

// do runs one call, again when it had to make way.
func (m *behind) do(ctx context.Context, call func(context.Context, Model) error) error {
	for {
		if err := m.b.wait(ctx); err != nil {
			return err
		}
		m.b.mu.Lock()
		if m.over {
			m.b.mu.Unlock()
			return ErrEngine
		}
		if m.b.guests > 0 { // somebody came just now
			m.b.mu.Unlock()
			continue
		}
		if m.release == nil {
			m.b.mu.Unlock()
			if err := m.take(ctx); err != nil {
				return err
			}
			continue
		}
		work, stop := context.WithCancelCause(ctx)
		m.stop = stop
		now := m.m
		m.b.mu.Unlock()
		err := call(work, now)
		m.b.mu.Lock()
		m.stop = nil
		if m.back {
			m.back = false
			m.give()
		}
		m.b.mu.Unlock()
		way := context.Cause(work) == errMakeWay
		stop(nil)
		if err != nil && way && ctx.Err() == nil {
			continue
		}
		return err
	}
}

func (m *behind) now() Model {
	m.b.mu.Lock()
	defer m.b.mu.Unlock()
	return m.m
}

func (m *behind) ID() string  { return m.now().ID() }
func (m *behind) Window() int { return m.now().Window() }

func (m *behind) Count(ctx context.Context, r Request) (n int, err error) {
	err = m.do(ctx, func(ctx context.Context, x Model) error { n, err = x.Count(ctx, r); return err })
	return n, err
}

// Generate may give the first pieces again when it had to make way.
func (m *behind) Generate(ctx context.Context, r Request, onPiece func(Piece)) (a Answer, err error) {
	err = m.do(ctx, func(ctx context.Context, x Model) error { a, err = x.Generate(ctx, r, onPiece); return err })
	return a, err
}
