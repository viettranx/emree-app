package translate

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"localai/internal/llm"
)

var (
	// ErrBusy means another pasted text is being translated.
	ErrBusy = errors.New("a text is being translated")
	// errMakeWay pauses a document because the person is waiting for a model themselves.
	errMakeWay = fmt.Errorf("%w for the person", ErrPause)
)

const (
	progressEvery = 200 * time.Millisecond
	eventBytes    = 1500
)

// RunChanged says that a document has another state. The page loads the list again.
type RunChanged struct {
	Run string `json:"run"`
}

// TextPiece is the event of a pasted text. It follows the rules of TextEvent.
type TextPiece struct {
	ID string `json:"id"`
	TextEvent
}

// TextDone ends the pieces of a pasted text. The checked translation is then ready to be loaded.
type TextDone struct {
	ID string `json:"id"`
}

// DeskOptions connects the desk to the rest of the app.
type DeskOptions struct {
	// GiveWay says whether a document makes room when the person needs a model for a role. It is not needed when both use the same one.
	GiveWay func(ctx context.Context, role llm.Role) bool
	// Hold is how long the document then waits after the person got the last answer, so that models are not swapped with every message.
	Hold func() time.Duration
	// First makes a source for a pasted text, which the person waits for. It may be nil.
	First func(llm.Source) llm.Source
	// Turn waits until no other heavy work runs. It may be nil.
	Turn func(ctx context.Context) (release func(), err error)
	Emit func(name string, data any)
}

// hardKey holds the context whose end stops a paragraph at once, also after a pause was asked for.
type hardKey struct{}

// Desk translates documents one after the other in the background, and one pasted text at a time. The person's own questions go first.
type Desk struct {
	*Translator
	o    DeskOptions
	life context.Context
	end  context.CancelCauseFunc
	work sync.WaitGroup

	mu     sync.Mutex
	shut   bool
	queue  []string // documents waiting for their turn
	now    string   // the one in work
	stop   context.CancelCauseFunc
	kill   context.CancelCauseFunc
	then   string    // the state the person asked for while it was in work: paused or cancelled
	guests int       // questions of the person in progress
	quiet  time.Time // no document starts before this
	bell   chan struct{}

	text *textJob
}

type textJob struct {
	id     string
	stop   context.CancelFunc
	done   bool
	result TextResult
	err    error
}

// NewDesk starts the desk.
func NewDesk(t *Translator, o DeskOptions) *Desk {
	d := &Desk{Translator: t, o: o, bell: make(chan struct{}, 1)}
	d.life, d.end = context.WithCancelCause(context.Background())
	d.work.Go(d.loop)
	return d
}

// Close stops the work and waits for it. A document goes on where it was when the person wants it to.
func (d *Desk) Close() {
	d.mu.Lock()
	d.shut = true
	d.mu.Unlock()
	d.end(ErrInterrupt)
	d.work.Wait()
}

// Start puts a document in the queue: a new one, or one that was paused, interrupted or failed.
func (d *Desk) Start(ctx context.Context, run string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.shut || run == d.now || slices.Contains(d.queue, run) {
		return ErrRunState
	}
	if err := d.move(ctx, run, "queued", "queued", "paused", "interrupted", "failed"); err != nil {
		return err
	}
	d.queue = append(d.queue, run)
	d.ring()
	return nil
}

// Pause keeps what is done. The paragraph in work is finished first.
func (d *Desk) Pause(ctx context.Context, run string) error {
	return d.leave(ctx, run, "paused", ErrPause)
}

// Cancel gives a document up.
func (d *Desk) Cancel(ctx context.Context, run string) error {
	return d.leave(ctx, run, "cancelled", context.Canceled)
}

func (d *Desk) leave(ctx context.Context, run, state string, cause error) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if run == d.now {
		if d.then != "cancelled" {
			d.then = state
		}
		d.stop(cause)
		if state == "cancelled" {
			d.kill(cause)
		}
		return nil
	}
	if err := d.move(ctx, run, state, "queued", "paused", "interrupted", "failed"); err != nil {
		return err
	}
	d.queue = slices.DeleteFunc(d.queue, func(id string) bool { return id == run })
	return nil
}

// Remove deletes a document with its results from the app. Copies in the person's folders stay.
func (d *Desk) Remove(ctx context.Context, run string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if run == d.now {
		return ErrRunState
	}
	if err := d.remove(ctx, run); err != nil {
		return err
	}
	d.queue = slices.DeleteFunc(d.queue, func(id string) bool { return id == run })
	return nil
}

// move changes the state of a run that is in one of the given states.
func (t *Translator) move(ctx context.Context, run, to string, from ...string) error {
	args := []any{to, run, Job}
	for _, s := range from {
		args = append(args, s)
	}
	res, err := t.db.ExecContext(ctx, `UPDATE run SET state = ? WHERE id = ? AND job_id = ? AND state IN (?`+strings.Repeat(", ?", len(from)-1)+`)`, args...)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n != 1 {
		return errors.Join(ErrRunState, err)
	}
	return nil
}

func (d *Desk) ring() {
	select {
	case d.bell <- struct{}{}:
	default:
	}
}

func (d *Desk) loop() {
	for {
		hard, kill := context.WithCancelCause(d.life)
		ctx, stop := context.WithCancelCause(context.WithValue(hard, hardKey{}, hard))
		run, wait := d.next(stop, kill)
		if run == "" {
			kill(nil)
			var later <-chan time.Time
			if wait > 0 {
				later = time.After(wait)
			}
			select {
			case <-d.bell:
			case <-later:
			case <-d.life.Done():
				return
			}
			continue
		}
		d.o.Emit("translate.changed", RunChanged{run})
		release, err := func() {}, error(nil)
		if d.o.Turn != nil {
			release, err = d.o.Turn(ctx)
		}
		if err == nil {
			_, err = d.Run(ctx, run, d.report())
			release()
		}
		if ctx.Err() != nil { // an early end does not carry the cause
			err = errors.Join(err, context.Cause(ctx))
		}
		kill(nil)
		d.finish(run, err)
		d.o.Emit("translate.changed", RunChanged{run})
	}
}

// next takes the first document of the queue, or says how long to wait at most; zero means until something changes.
func (d *Desk) next(stop, kill context.CancelCauseFunc) (string, time.Duration) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.shut || len(d.queue) == 0 || d.guests > 0 {
		return "", 0
	}
	if wait := time.Until(d.quiet); wait > 0 {
		return "", wait
	}
	d.now, d.stop, d.kill, d.then = d.queue[0], stop, kill, ""
	d.queue = d.queue[1:]
	return d.now, 0
}

func (d *Desk) finish(run string, err error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.now = ""
	switch {
	case d.then != "": // what the person asked for counts, also when the document was just making way or had not begun
		_ = d.move(context.Background(), run, d.then, "queued", "paused", "interrupted", "cancelled")
	case err == nil || errors.Is(err, ErrInterrupt):
	case errors.Is(err, errMakeWay):
		if d.move(context.Background(), run, "queued", "queued", "paused") == nil {
			d.queue = slices.Insert(d.queue, 0, run)
		}
	}
}

func (d *Desk) report() func(Progress) {
	var last time.Time
	return func(p Progress) {
		if p.Done == p.Total || time.Since(last) >= progressEvery {
			last = time.Now()
			d.o.Emit("translate.progress", p)
		}
	}
}

// guest makes room for a question of the person until done is called.
func (d *Desk) guest(ctx context.Context, role llm.Role) (done func()) {
	giveWay := d.o.GiveWay(ctx, role)
	d.mu.Lock()
	defer d.mu.Unlock()
	if !giveWay {
		return func() {}
	}
	d.guests++
	if d.now != "" {
		d.stop(errMakeWay)
	}
	return sync.OnceFunc(func() {
		d.mu.Lock()
		defer d.mu.Unlock()
		d.guests--
		d.quiet = time.Now().Add(d.o.Hold())
		d.ring()
	})
}

// First returns a source for work that the person waits for. Documents make room for it.
func (d *Desk) First(s llm.Source) llm.Source { return first{d, s} }

type first struct {
	d *Desk
	s llm.Source
}

func (f first) Use(ctx context.Context, role llm.Role) (llm.Model, func(), error) {
	done := f.d.guest(ctx, role)
	m, release, err := f.s.Use(ctx, role)
	if err != nil {
		done()
		return nil, nil, err
	}
	return m, func() { release(); done() }, nil
}

// StartText translates a pasted text in the background. Its pieces come as the event translate.text and end with translate.text_done.
func (d *Desk) StartText(text string, o Options) (string, error) {
	if err := o.check(); err != nil {
		return "", err
	}
	if len(text) > maxText {
		return "", ErrTooBig
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.shut || d.text != nil && !d.text.done {
		return "", ErrBusy
	}
	ctx, stop := context.WithCancel(d.life)
	j := &textJob{id: newID(), stop: stop}
	d.text = j
	d.work.Go(func() {
		defer stop()
		leave := d.guest(ctx, llm.Translate)
		t := d.Translator
		if d.o.First != nil {
			t = t.With(d.o.First(t.models))
		}
		r, err := t.TranslateText(ctx, text, o, func(e TextEvent) { d.sendPiece(j.id, e) })
		leave()
		d.mu.Lock()
		j.result, j.err, j.done = r, err, true
		d.mu.Unlock()
		d.o.Emit("translate.text_done", TextDone{j.id})
	})
	return j.id, nil
}

// sendPiece keeps events small. Only the first part of a cut piece may empty the paragraph.
func (d *Desk) sendPiece(id string, e TextEvent) {
	for {
		part := e
		if len(e.Text) > eventBytes {
			i := eventBytes
			for i > 0 && e.Text[i]&0xC0 == 0x80 { // not inside a letter
				i--
			}
			part.Text = e.Text[:i]
		}
		d.o.Emit("translate.text", TextPiece{id, part})
		e.Text, e.Reset = e.Text[len(part.Text):], false
		if e.Text == "" {
			return
		}
	}
}

// StopText ends the pasted text in work.
func (d *Desk) StopText(id string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.text != nil && d.text.id == id {
		d.text.stop()
	}
}

// TextOf returns the last pasted text once it is done. It is only kept in memory.
func (d *Desk) TextOf(id string) (TextResult, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.text == nil || d.text.id != id || !d.text.done {
		return TextResult{}, ErrNoRun
	}
	return d.text.result, d.text.err
}
