package transcribe

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"sync"
	"time"

	"localai/internal/lang"
	"localai/internal/llm"
	"localai/internal/media"
	"localai/internal/speech"
	"localai/internal/storage"
)

// Languages that can be chosen. The empty one lets the model find out.
var Languages = []string{"", "vi", "en", "zh", "ja", "ko"}

var (
	errPause   = errors.New("paused")
	errClosing = errors.New("the app closes")
	errRoom    = errors.New("the person needs the memory")
	errDelete  = errors.New("deleted")
)

// loan is a recording that other work wants written down, see Listen.
type loan struct {
	stop context.CancelCauseFunc
	idle chan struct{} // closed when its model has left the memory
}

// Changed is the event transcript.changed: a recording has another state, or there are other recordings.
type Changed struct {
	ID string `json:"id"`
}

// Moved is the event transcript.progress. New lines are stored already; Lines is how many there are.
type Moved struct {
	ID       string `json:"id"`
	DoneMS   int64  `json:"done_ms"`
	LengthMS int64  `json:"length_ms"`
	New      int    `json:"new"`
}

// Model is a loaded speech model.
type Model interface {
	Hearer
	Close()
}

// DeskOptions connects the desk to the rest of the app.
type DeskOptions struct {
	Store *storage.Store
	// Open loads the model for recordings and returns its id.
	Open func(ctx context.Context) (Model, string, error)
	// Turn waits until no other heavy work runs.
	Turn func(ctx context.Context) (release func(), err error)
	// GiveWay says whether the speech model must leave the memory when the person needs a model for a role.
	GiveWay func(ctx context.Context, role llm.Role) bool
	// Hold is how long the desk then waits after the person got the last answer.
	Hold func() time.Duration
	// Rest lets the computer cool down after a piece that took so long; nil means never.
	Rest func(ctx context.Context, took time.Duration) error
	// FFmpeg is the program for files that the system cannot read, or empty; nil means never.
	FFmpeg func() string
	Emit   func(name string, data any)
}

// Desk writes recordings down one after the other in the background. The person's own questions go first.
type Desk struct {
	o    DeskOptions
	life context.Context
	end  context.CancelCauseFunc
	work sync.WaitGroup

	mu     sync.Mutex
	queue  []string
	now    string
	stop   context.CancelCauseFunc
	idle   chan struct{} // closed while no model is loaded
	guests int
	quiet  time.Time
	bell   chan struct{}
	lent   map[*loan]bool
	free   chan struct{} // closed and replaced when a guest leaves
}

// NewDesk starts the desk. What was in work when the app ended waits for the person.
func NewDesk(ctx context.Context, o DeskOptions) (*Desk, error) {
	d := &Desk{o: o, bell: make(chan struct{}, 1), idle: make(chan struct{}), lent: map[*loan]bool{}, free: make(chan struct{})}
	close(d.idle)
	d.life, d.end = context.WithCancelCause(context.Background())
	if _, err := o.Store.DB.ExecContext(ctx, `DELETE FROM transcript WHERE state = 'ready'`); err != nil {
		return nil, err
	}
	if _, err := o.Store.DB.ExecContext(ctx, `UPDATE transcript SET state = 'interrupted' WHERE state IN ('queued', 'running')`); err != nil {
		return nil, err
	}
	items, err := d.List(ctx)
	if err != nil {
		return nil, err
	}
	var unfinished []string
	for _, it := range items {
		if it.State != "done" {
			unfinished = append(unfinished, it.ID)
		}
	}
	o.Store.SweepScratch(unfinished)
	d.work.Go(d.loop)
	return d, nil
}

func (d *Desk) ffmpeg() string {
	if d.o.FFmpeg == nil {
		return ""
	}
	return d.o.FFmpeg()
}

// Close stops the work and waits for it.
func (d *Desk) Close() {
	d.end(errClosing)
	d.work.Wait()
}

// Add takes the sound out of a file that the person chose. The recording then waits for Start. One that was added before and never started is dropped.
func (d *Desk) Add(ctx context.Context, name, path string) (Item, error) {
	id := rand.Text()
	place, err := d.o.Store.Scratch(id)
	if err != nil {
		return Item{}, err
	}
	sound, err := media.Decode(ctx, path, place, d.ffmpeg())
	if err != nil {
		return Item{}, err
	}
	length := sound.Length()
	sound.Close()
	var old string
	if d.o.Store.DB.QueryRowContext(ctx, `SELECT id FROM transcript WHERE state = 'ready'`).Scan(&old) == nil {
		_ = d.Remove(ctx, old)
	}
	_, err = d.o.Store.DB.ExecContext(ctx, `INSERT INTO transcript (id, name, state, length_ms, created_at) VALUES (?, ?, 'ready', ?, ?)`,
		id, strings.ToValidUTF8(name, ""), length.Milliseconds(), time.Now().UnixMilli())
	if err != nil {
		place.Remove()
		return Item{}, err
	}
	return d.item(ctx, id)
}

// Start puts an added recording in the queue. words are names and terms that may come up.
func (d *Desk) Start(ctx context.Context, id, language string, words []string) error {
	if !slices.Contains(Languages, language) {
		return ErrOption
	}
	list, err := Words(words)
	if err != nil {
		return err
	}
	text, err := json.Marshal(list)
	if err != nil {
		return err
	}
	res, err := d.o.Store.DB.ExecContext(ctx, `UPDATE transcript SET language = ?, words_json = ? WHERE id = ? AND state = 'ready'`, language, string(text), id)
	if err := one(res, err, ErrState); err != nil {
		return err
	}
	return d.enter(ctx, id, "ready")
}

// Resume goes on with a recording that was paused, cut off or failed. What is written down stays.
func (d *Desk) Resume(ctx context.Context, id string) error {
	return d.enter(ctx, id, "paused", "interrupted", "failed")
}

func (d *Desk) enter(ctx context.Context, id string, from ...string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.life.Err() != nil || id == d.now {
		return ErrState
	}
	if err := d.move(ctx, id, "queued", "", from...); err != nil {
		return err
	}
	d.queue = append(d.queue, id)
	d.ring()
	d.o.Emit("transcript.changed", Changed{id})
	return nil
}

// Pause stops at once. The piece in work is heard again later.
func (d *Desk) Pause(ctx context.Context, id string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if id == d.now {
		d.stop(errPause)
		return nil
	}
	if err := d.move(ctx, id, "paused", "", "queued"); err != nil {
		return err
	}
	d.queue = slices.DeleteFunc(d.queue, func(q string) bool { return q == id })
	d.o.Emit("transcript.changed", Changed{id})
	return nil
}

// Remove deletes a recording with its text from the app, also while it is in work. The person's own file stays.
func (d *Desk) Remove(ctx context.Context, id string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if id == d.now {
		d.stop(errDelete)
		return nil
	}
	d.queue = slices.DeleteFunc(d.queue, func(q string) bool { return q == id })
	return d.drop(ctx, id)
}

func (d *Desk) drop(ctx context.Context, id string) error {
	res, err := d.o.Store.DB.ExecContext(ctx, `DELETE FROM transcript WHERE id = ?`, id)
	if err := one(res, err, ErrGone); err != nil {
		return err
	}
	if place, err := d.o.Store.Scratch(id); err == nil {
		place.Remove()
	}
	d.o.Emit("transcript.changed", Changed{id})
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
		ctx, stop := context.WithCancelCause(d.life)
		id, wait := d.next(stop)
		if id == "" {
			stop(nil)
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
		err := d.write(ctx, id)
		if ctx.Err() != nil {
			err = context.Cause(ctx)
		}
		stop(nil)
		d.finish(id, err)
	}
}

func (d *Desk) next(stop context.CancelCauseFunc) (string, time.Duration) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.life.Err() != nil || len(d.queue) == 0 || d.guests > 0 {
		return "", 0
	}
	if wait := time.Until(d.quiet); wait > 0 {
		return "", wait
	}
	d.now, d.stop, d.idle = d.queue[0], stop, make(chan struct{})
	d.queue = d.queue[1:]
	return d.now, 0
}

// write runs one recording. When it returns, the model is out of the memory.
func (d *Desk) write(ctx context.Context, id string) error {
	release, err := d.o.Turn(ctx)
	if err != nil {
		return err
	}
	defer release()
	it, err := d.item(ctx, id)
	if err != nil {
		return err
	}
	place, err := d.o.Store.Scratch(id)
	if err != nil {
		return err
	}
	sound, err := media.Load(place)
	if err != nil {
		return err
	}
	defer sound.Close()
	if err := d.move(ctx, id, "running", "", "queued"); err != nil {
		return err
	}
	d.o.Emit("transcript.changed", Changed{id})
	model, name, err := d.o.Open(ctx)
	if err != nil {
		return err
	}
	defer model.Close()
	if _, err := d.o.Store.DB.ExecContext(ctx, `UPDATE transcript SET model_id = ? WHERE id = ?`, name, id); err != nil {
		return err
	}
	return Run(ctx, model, sound, Options{
		Options: speech.Options{Language: it.Language, Likely: Likely(), Words: it.Words},
		From:    time.Duration(it.DoneMS) * time.Millisecond,
		OnProgress: d.paced(ctx, func(p Progress) error {
			if err := d.keep(ctx, id, p); err != nil {
				return err
			}
			d.o.Emit("transcript.progress", Moved{id, p.Done.Milliseconds(), p.Total.Milliseconds(), len(p.Lines)})
			return nil
		}),
	})
}

// paced adds a rest after each piece but the last. The rest ends with ctx, so nobody waits for it.
func (d *Desk) paced(ctx context.Context, tell func(Progress) error) func(Progress) error {
	if d.o.Rest == nil {
		return tell
	}
	start := time.Now()
	return func(p Progress) error {
		took := time.Since(start)
		if err := tell(p); err != nil || p.Done >= p.Total {
			return err
		}
		err := d.o.Rest(ctx, took)
		start = time.Now()
		return err
	}
}

func (d *Desk) finish(id string, err error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.now = ""
	close(d.idle)
	ctx := context.Background()
	active := []string{"queued", "running"}
	switch {
	case err == nil:
		if d.move(ctx, id, "done", "", active...) == nil {
			if place, err := d.o.Store.Scratch(id); err == nil {
				place.Remove()
			}
		}
	case errors.Is(err, errDelete):
		_ = d.drop(ctx, id)
		return
	case errors.Is(err, errPause):
		_ = d.move(ctx, id, "paused", "", active...)
	case errors.Is(err, errClosing):
		_ = d.move(ctx, id, "interrupted", "", active...)
	case errors.Is(err, errRoom):
		if d.move(ctx, id, "queued", "", active...) == nil {
			d.queue = slices.Insert(d.queue, 0, id)
		}
	default:
		_ = d.move(ctx, id, "failed", reason(err), active...)
	}
	d.o.Emit("transcript.changed", Changed{id})
}

// Likely is what a person probably speaks when nobody said so. Those who use the app in English may speak anything.
func Likely() string {
	if lang.IsEnglish() {
		return ""
	}
	return lang.Vietnamese
}

// reason is the code that the page explains.
func reason(err error) string {
	var failed *speech.Error
	switch {
	case errors.Is(err, llm.ErrNoModel):
		return "no_model"
	case errors.Is(err, llm.ErrNoMemory):
		return "no_memory"
	case errors.Is(err, llm.ErrNoEngine):
		return "no_engine"
	case errors.Is(err, media.ErrFormat):
		return "sound_gone"
	case storage.IsFull(err):
		return "disk_full"
	case errors.As(err, &failed):
		if failed.Code == speech.CodeMemory {
			return "no_memory"
		}
		if failed.Code == speech.CodeLanguage {
			return "language"
		}
		return "engine"
	}
	return "unknown"
}

// First returns a source for work that the person waits for. The speech model leaves the memory for it when there is no room for both.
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

func (d *Desk) guest(ctx context.Context, role llm.Role) (done func()) {
	if !d.o.GiveWay(ctx, role) {
		return func() {}
	}
	d.mu.Lock()
	d.guests++
	if d.now != "" {
		d.stop(errRoom)
	}
	idle := []chan struct{}{d.idle}
	for l := range d.lent {
		l.stop(errRoom)
		idle = append(idle, l.idle)
	}
	d.mu.Unlock()
	for _, i := range idle { // the memory must be free before the other model is loaded
		select {
		case <-i:
		case <-ctx.Done():
		}
	}
	return sync.OnceFunc(func() {
		d.mu.Lock()
		defer d.mu.Unlock()
		d.guests--
		if len(d.queue) > 0 || len(idle) > 1 { // so that models are not swapped with every message
			d.quiet = time.Now().Add(d.o.Hold())
		}
		d.ring()
		close(d.free)
		d.free = make(chan struct{})
	})
}
