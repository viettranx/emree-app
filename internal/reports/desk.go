package reports

import (
	"context"
	"database/sql"
	"errors"
	"sync"
	"time"

	"localai/internal/clock"
	"localai/internal/llm"
)

var (
	ErrGone     = errors.New("the report template is gone")
	ErrBuiltIn  = errors.New("a template of the app cannot be changed")
	ErrNoBase   = errors.New("there is no template to go back to")
	ErrName     = errors.New("the name is empty or too long")
	ErrClosed   = errors.New("the table is no longer open")
	ErrNoDraft  = errors.New("the draft is gone")
	ErrSample   = errors.New("invented data belongs to its own template")
	ErrTable    = errors.New("the template has no such second table")
	ErrColumn   = errors.New("there is no such column or role")
	ErrLarge    = errors.New("the page is too large to send")
	ErrNothing  = errors.New("there is nothing in this period to report")
	ErrWaiting  = errors.New("a proposal waits for the decision of the person")
	ErrNoWords  = errors.New("nothing of what the model wrote can be used")
	ErrNoRemark = errors.New("the template has no place for a remark")
	ErrMany     = errors.New("too many own templates")
)

const (
	mostSessions = 4 // tables kept in memory at once
	mostDrafts   = 8
)

// Options is what the desk works with.
type Options struct {
	DB   *sql.DB
	Chat llm.Source
	Emit func(name string, data any)
	Now  func() time.Time // clock.Now when nil
}

// Desk holds what is open: tables, drafts and the work of the model on them.
type Desk struct {
	o Options

	mu       sync.Mutex
	sessions []*session // the last used one at the end
	drafts   []*draft
	closed   bool
	work     sync.WaitGroup
	all      context.Context
	stopAll  context.CancelFunc
}

func New(o Options) *Desk {
	if o.Now == nil {
		o.Now = clock.Now
	}
	d := &Desk{o: o}
	d.all, d.stopAll = context.WithCancel(context.Background())
	return d
}

// Close ends the work of the model and waits for it.
func (d *Desk) Close() {
	d.mu.Lock()
	d.closed = true
	d.mu.Unlock()
	d.stopAll()
	d.work.Wait()
}

func (d *Desk) today() string { return d.o.Now().Format(time.DateOnly) }

// job is one piece of work of the model for a table or a draft. A new one ends the one before.
type job struct {
	mu   sync.Mutex
	stop context.CancelFunc
	n    int
}

func (j *job) end() {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.n++; j.stop != nil {
		j.stop()
		j.stop = nil
	}
}

// begin runs f in the background. Its result is given to done only when nothing newer took its place.
func (d *Desk) begin(j *job, f func(ctx context.Context) error, done func(err error)) error {
	j.end()
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.closed {
		return ErrClosed
	}
	ctx, stop := context.WithCancel(d.all)
	j.mu.Lock()
	j.stop = stop
	mine := j.n
	j.mu.Unlock()
	d.work.Go(func() {
		defer stop()
		err := f(ctx)
		j.mu.Lock()
		current := j.n == mine
		j.mu.Unlock()
		if current && ctx.Err() == nil {
			done(err)
		}
	})
	return nil
}

// codeOf names an error of the model the way the page knows it.
func codeOf(err error) string {
	for _, k := range []struct {
		err  error
		code string
	}{{nil, ""}, {llm.ErrNoModel, "no_model"}, {llm.ErrNoEngine, "no_engine"}, {llm.ErrNoMemory, "no_memory"}, {llm.ErrTooLong, "too_long"}, {ErrNoWords, "no_words"}} {
		if errors.Is(err, k.err) {
			return k.code
		}
	}
	return "engine"
}

func list[T any](l []T) []T {
	if l == nil {
		return []T{}
	}
	return l
}
