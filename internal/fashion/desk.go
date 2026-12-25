package fashion

import (
	"bytes"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"math/big"
	"path"
	"sync"
	"time"

	"localai/internal/engines"
	"localai/internal/llm"
	"localai/internal/storage"
)

var (
	errStop    = errors.New("stopped by the person")
	errClosing = errors.New("the app closes")
)

// Work is the folder of the engine in the data folder. It is emptied before and after use.
const Work = "engines/comfy/work"

// Engine is a loaded engine for pictures.
type Engine interface {
	Run(ctx context.Context, graph map[string]any, tell func(engines.PictureStep)) error
	Close()
}

// Need says which models a piece of work takes. The catalogue uses the same words.
type Need string

const (
	NeedFashion Need = "fashion"
	NeedMake    Need = "image_gen"
	NeedEdit    Need = "image_edit"
)

// Moved is the event fashion.step. Shown counts the previews of this picture; the page fetches the newest with a call.
type Moved struct {
	ID    string        `json:"id"`
	Stage engines.Stage `json:"stage"`
	Step  int           `json:"step"`
	Of    int           `json:"of"`
	Shown int           `json:"shown"`
	// Place is the run and the node that wait for it, "run/node"; empty for the work of the pages.
	Place string `json:"place,omitempty"`
}

// Options connects the desk to the rest of the app.
type Options struct {
	Store *storage.Store
	// Open starts the engine for a kind of work after making room for it.
	Open func(ctx context.Context, need Need) (Engine, error)
	// Turn waits until no other heavy work runs.
	Turn func(ctx context.Context) (release func(), err error)
	// Rest lets the computer cool down after the card worked for so long.
	Rest func(ctx context.Context, took time.Duration) error
	// Hold is how long the desk waits after the person got an answer in between.
	Hold func() time.Duration
	Emit func(name string, data any)
	// English translates what the person wrote: the model for pictures follows other languages only in part.
	English func(ctx context.Context, text string) (string, error)
	// Describe puts the wish for a picture into English, or refuses it.
	Describe func(ctx context.Context, a Ask) (string, error)
	// Join puts clips of the same make one after the other. list is a file for FFmpeg.
	Join func(ctx context.Context, list, to string) error
}

// Desk makes the pictures one after the other. A question of the person waits for the picture in work, never for the whole row.
type Desk struct {
	o    Options
	life context.Context
	end  context.CancelCauseFunc
	work sync.WaitGroup

	mu     sync.Mutex
	stop   context.CancelCauseFunc // ends the picture in work; nil while there is none
	inWork Need
	idle   chan struct{} // closed while no engine is loaded
	guests int
	quiet  time.Time
	bell   chan struct{}
	now    Moved
	drawn  time.Time // when the card began to draw the picture in work
	shown  []byte
	pieces []*piece // for workflows; the one in work is no longer in here
	// The last wish of a workflow, and what became of it.
	asked   Ask
	english string
}

// New starts the desk. What was in work when the app ended waits for the person.
func New(ctx context.Context, o Options) (*Desk, error) {
	d := &Desk{o: o, idle: make(chan struct{}), bell: make(chan struct{}, 1)}
	close(d.idle)
	d.life, d.end = context.WithCancelCause(context.Background())
	if err := d.rest(ctx); err != nil {
		return nil, err
	}
	d.work.Go(d.loop)
	return d, nil
}

// rest takes everything out of the row.
func (d *Desk) rest(ctx context.Context) error {
	if _, err := d.o.Store.DB.ExecContext(ctx, `UPDATE fashion_look SET state = CASE picture WHEN '' THEN 'ready' ELSE 'done' END WHERE state IN ('queued', 'running'); DELETE FROM fashion_clip WHERE state IN ('queued', 'running')`); err != nil {
		return err
	}
	_, err := d.dropDrawings(ctx, `state IN ('queued', 'running')`)
	return err
}

// Busy says whether a picture or clip is waited for, or the engine still runs.
func (d *Desk) Busy() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	if _, err := d.next(d.life); err == nil {
		return true
	}
	select {
	case <-d.idle:
		return false
	default:
		return true
	}
}

// Close stops the work and waits for it.
func (d *Desk) Close() {
	d.end(errClosing)
	d.work.Wait()
}

// Make queues every outfit that has no picture yet.
func (d *Desk) Make(ctx context.Context) error {
	res, err := d.o.Store.DB.ExecContext(ctx, `UPDATE fashion_look SET state = 'queued', error_code = '' WHERE picture = '' AND state IN ('ready', 'failed')`)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return errors.Join(err, ErrState)
	}
	d.changed()
	d.begin()
	return nil
}

// Redo makes a second picture. The first one stays until the person has seen both.
func (d *Desk) Redo(ctx context.Context, id string, w Wish) error {
	w, err := w.check()
	if err != nil {
		return err
	}
	if w.Note != "" {
		if english, err := d.o.English(ctx, w.Note); err == nil {
			w.Note = plain(english)
		} else if !errors.Is(err, llm.ErrNoModel) { // without a translation the remark still helps a little
			return err
		}
	}
	b, err := json.Marshal(w)
	if err != nil {
		return err
	}
	l, err := d.look(ctx, id)
	if err != nil {
		return err
	}
	if err := d.change(ctx, `UPDATE fashion_look SET state = 'queued', error_code = '', newer = '', wish_json = ? WHERE id = ? AND state = 'done' AND picture <> '' AND newer = ?`, string(b), id, l.Newer); err != nil {
		return err
	}
	d.forget(render(l.Newer))
	d.begin()
	return nil
}

// Stop ends the picture or clip in work and empties the row. Finished ones stay.
func (d *Desk) Stop(ctx context.Context) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if _, err := d.o.Store.DB.ExecContext(ctx, `UPDATE fashion_look SET state = CASE picture WHEN '' THEN 'ready' ELSE 'done' END WHERE state = 'queued'; DELETE FROM fashion_clip WHERE state = 'queued'`); err != nil {
		return err
	}
	if d.stop != nil && d.inWork == NeedFashion {
		d.stop(errStop)
	}
	d.changed()
	return nil
}

// StopDrawing does the same for the drawings of a kind.
func (d *Desk) StopDrawing(ctx context.Context, kind string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if _, err := d.dropDrawings(ctx, `kind = ? AND state = 'queued'`, kind); err != nil {
		return err
	}
	if d.stop != nil && d.inWork == needOf(kind) {
		d.stop(errStop)
	}
	d.changed()
	return nil
}

func needOf(kind string) Need {
	if kind == DrawMake {
		return NeedMake
	}
	return NeedEdit
}

// begin starts at once: the person asked for it, so there is no need to leave time for another question.
func (d *Desk) begin() {
	d.mu.Lock()
	d.quiet = time.Time{}
	d.mu.Unlock()
	d.ring()
}

func (d *Desk) ring() {
	select {
	case d.bell <- struct{}{}:
	default:
	}
}

// waiting returns how long to wait before looking again; ok means that there is work now.
func (d *Desk) waiting() (later time.Duration, ok bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.guests > 0 {
		return 0, false
	}
	if _, err := d.next(d.life); err != nil {
		return 0, false
	}
	if wait := time.Until(d.quiet); wait > 0 {
		return wait, false
	}
	return 0, true
}

// job is one picture or clip. The table says which of them is set; a piece for a workflow has none.
type job struct {
	table string
	id    string
	need  Need
	look  Look
	clip  Clip
	draw  Drawing
	piece *piece
}

// next is what waits the longest. Drawings go first because they are quick, then what a workflow waits for, and pictures of outfits before clips. d.mu is held.
func (d *Desk) next(ctx context.Context) (job, error) {
	w, err := scanDrawing(d.o.Store.DB.QueryRowContext(ctx, `SELECT `+drawingColumns+` FROM drawing WHERE state = 'queued' ORDER BY created_at, id LIMIT 1`))
	if !errors.Is(err, sql.ErrNoRows) {
		return job{table: "drawing", id: w.ID, need: needOf(w.Kind), draw: w}, err
	}
	if len(d.pieces) > 0 {
		p := d.pieces[0]
		return job{id: p.id, need: p.need, piece: p}, nil
	}
	l, err := scanLook(d.o.Store.DB.QueryRowContext(ctx, `SELECT `+lookColumns+` FROM fashion_look WHERE state = 'queued' ORDER BY created_at, id LIMIT 1`))
	if !errors.Is(err, sql.ErrNoRows) {
		return job{table: "fashion_look", id: l.ID, need: NeedFashion, look: l}, err
	}
	c, err := scanClip(d.o.Store.DB.QueryRowContext(ctx, clipQuery+` WHERE c.state = 'queued' ORDER BY c.created_at, c.id LIMIT 1`))
	return job{table: "fashion_clip", id: c.ID, need: NeedFashion, clip: c}, err
}

func (d *Desk) loop() {
	for d.life.Err() == nil {
		later, ok := d.waiting()
		if ok {
			if release, err := d.o.Turn(d.life); err == nil {
				d.row()
				release()
			}
			continue
		}
		var clock <-chan time.Time
		if later > 0 {
			clock = time.After(later)
		}
		select {
		case <-d.bell:
		case <-clock:
		case <-d.life.Done():
		}
	}
}

// row makes pictures and clips until none is queued or somebody needs the memory. When it returns, the engine is gone.
func (d *Desk) row() {
	var e Engine
	var open Need // what e was opened for
	d.mu.Lock()
	if d.guests > 0 {
		d.mu.Unlock()
		return
	}
	idle := make(chan struct{})
	d.idle = idle
	d.mu.Unlock()
	defer func() {
		if e != nil {
			e.Close()
		}
		d.clear("")
		d.mu.Lock()
		d.shown, d.now = nil, Moved{}
		d.mu.Unlock()
		close(idle)
	}()
	for {
		d.mu.Lock()
		j, err := d.next(d.life)
		if err != nil || d.guests > 0 {
			d.mu.Unlock()
			return
		}
		ctx, stop := context.WithCancelCause(d.life)
		d.stop, d.inWork, d.shown, d.now = stop, j.need, nil, Moved{ID: j.id, Stage: engines.StageLoad}
		if j.piece != nil {
			d.now.Place = j.piece.place
		}
		if j.piece != nil {
			d.pieces = d.pieces[1:]
			d.inWork = "" // the pages do not stop the work of a workflow
			j.piece.stop = stop
		} else {
			_, err = d.o.Store.DB.ExecContext(ctx, `UPDATE `+j.table+` SET state = 'running' WHERE id = ?`, j.id)
		}
		first := d.now
		d.mu.Unlock()
		d.changed()
		d.o.Emit("fashion.step", first)

		file := ""
		if e != nil && open != j.need { // other models: the ones before would stay in the memory
			e.Close()
			e = nil
		}
		if err == nil && e == nil {
			d.clear("")
			open = j.need
			e, err = d.o.Open(ctx, open)
		}
		if err == nil {
			switch j.table {
			case "":
				j.piece.made, err = j.piece.run(ctx, e, j.id)
			case "drawing":
				err = d.draw(ctx, e, j.draw)
			case "fashion_clip":
				err = d.film(ctx, e, j.clip)
			default:
				file, err = d.make(ctx, e, j.look)
			}
		}
		if ctx.Err() != nil {
			err = context.Cause(ctx)
		}
		d.mu.Lock()
		d.stop = nil
		d.mu.Unlock()
		stop(nil)
		switch j.table {
		case "":
			d.mu.Lock()
			d.now, d.shown = Moved{}, nil // no table changes that would tell the page
			d.mu.Unlock()
			d.o.Emit("fashion.step", Moved{})
			j.piece.err = err
			close(j.piece.done)
		case "drawing":
			d.finishDrawing(j.draw, err)
		case "fashion_clip":
			d.finishClip(j.clip, err)
		default:
			d.finish(j.look, file, err)
		}
		if err != nil && e != nil { // it may still be busy, or broken
			e.Close()
			e = nil
		}
		if err == nil {
			if j.piece != nil {
				d.linger()
			}
			d.pause()
		}
	}
}

// pause lets the computer cool down before the next picture, half as long as the card was drawing. Reading the model from the disk does not count.
func (d *Desk) pause() {
	if _, more := d.waiting(); !more {
		return
	}
	d.mu.Lock()
	took := time.Since(d.drawn)
	d.now, d.shown = Moved{}, nil
	d.mu.Unlock()
	d.o.Emit("fashion.step", Moved{})
	_ = d.o.Rest(d.life, took)
}

// clear empties a part of the folder of the engine, or all of it.
func (d *Desk) clear(part string) {
	root, err := d.o.Store.Root()
	if err != nil {
		return
	}
	defer root.Close()
	_ = root.RemoveAll(path.Join(Work, part))
	for _, name := range []string{"input", "output", "temp", "user", "page"} {
		_ = root.MkdirAll(path.Join(Work, name), 0o700)
	}
}

// make returns the name of the stored picture.
func (d *Desk) make(ctx context.Context, e Engine, l Look) (string, error) {
	face, err := stock.ReadFile("stock/mai.jpg")
	if err != nil {
		return "", err
	}
	outfit, err := d.o.Store.ReadFile(l.outfit, maxPicture)
	if err != nil {
		return "", err
	}
	place, err := d.place(ctx, l.Place)
	if err != nil {
		return "", err
	}
	id := rand.Text()
	graph, err := recipe(id, seed(), l.wish)
	if err != nil {
		return "", err
	}
	if err := d.lay(map[string][]byte{faceFile: face, outfitFile: outfit, placeFile: place}); err != nil {
		return "", err
	}
	return id, d.paint(ctx, e, graph, id)
}

// paint runs a recipe that saves one picture under the name id, and stores it.
func (d *Desk) paint(ctx context.Context, e Engine, graph map[string]any, id string) error {
	made, err := d.painted(ctx, e, graph, id)
	if err != nil {
		return err
	}
	return d.o.Store.WriteFile(render(id), made)
}

func (d *Desk) painted(ctx context.Context, e Engine, graph map[string]any, id string) ([]byte, error) {
	if err := e.Run(ctx, graph, d.tell); err != nil {
		return nil, err
	}
	made, err := d.o.Store.ReadFile(path.Join(Work, "output", id+"_00001_.png"), maxPicture)
	if err != nil {
		return nil, errors.Join(llm.ErrEngine, err)
	}
	if !bytes.HasPrefix(made, []byte("\x89PNG")) {
		return nil, llm.ErrEngine
	}
	d.clear("output")
	return made, nil
}

// lay puts files where the engine reads them.
func (d *Desk) lay(files map[string][]byte) error {
	for name, b := range files {
		if err := d.o.Store.WriteFile(path.Join(Work, "input", name), b); err != nil {
			return err
		}
	}
	return nil
}

func seed() int64 {
	n, _ := rand.Int(rand.Reader, big.NewInt(1<<53)) // never fails
	return n.Int64()
}

func (d *Desk) tell(s engines.PictureStep) {
	d.mu.Lock()
	if s.Stage == engines.StageDraw && d.now.Stage != engines.StageDraw {
		d.drawn = time.Now()
	}
	d.now.Stage, d.now.Step, d.now.Of = s.Stage, s.Step, s.Of
	if s.Preview != nil {
		d.shown = bytes.Clone(s.Preview)
		d.now.Shown++
	}
	now := d.now
	d.mu.Unlock()
	d.o.Emit("fashion.step", now)
}

const lingering = 3 * time.Second

// linger keeps the engine for a moment after a piece: a workflow asks for the next one only when it has this one.
func (d *Desk) linger() {
	late := time.After(lingering)
	for {
		d.mu.Lock()
		_, err := d.next(d.life)
		over := err == nil || d.guests > 0
		d.mu.Unlock()
		if over {
			return
		}
		select {
		case <-d.bell:
		case <-late:
			return
		case <-d.life.Done():
			return
		}
	}
}

// Now says how far the picture in work is. ID is empty while there is none.
func (d *Desk) Now() Moved {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.now
}

func (d *Desk) finish(l Look, file string, err error) {
	ctx := context.Background()
	const back = `CASE picture WHEN '' THEN 'ready' ELSE 'done' END`
	switch {
	case err == nil:
		_, err = d.o.Store.DB.ExecContext(ctx, `UPDATE fashion_look SET state = 'done', approved = 0, newer = CASE picture WHEN '' THEN '' ELSE ? END, picture = CASE picture WHEN '' THEN ? ELSE picture END WHERE id = ?`, file, file, l.ID)
	case errors.Is(err, errStop), errors.Is(err, errClosing):
		_, err = d.o.Store.DB.ExecContext(ctx, `UPDATE fashion_look SET state = `+back+` WHERE id = ?`, l.ID)
	default:
		_, err = d.o.Store.DB.ExecContext(ctx, `UPDATE fashion_look SET state = CASE picture WHEN '' THEN 'failed' ELSE 'done' END, error_code = ? WHERE id = ?`, reason(err), l.ID)
	}
	if err != nil && file != "" {
		d.forget(render(file))
	}
	d.changed()
}

// reason is the code that the page explains.
func reason(err error) string {
	switch {
	case errors.Is(err, llm.ErrNoMemory):
		return "no_memory"
	case errors.Is(err, llm.ErrNoModel):
		return "no_model"
	case errors.Is(err, llm.ErrNoEngine):
		return "no_engine"
	case storage.IsFull(err):
		return "disk_full"
	}
	return "engine"
}

// First returns a source for work that the person waits for. It gets the memory once the picture in work is finished.
func (d *Desk) First(s llm.Source) llm.Source { return first{d, s} }

type first struct {
	d *Desk
	s llm.Source
}

func (f first) Use(ctx context.Context, role llm.Role) (llm.Model, func(), error) {
	f.d.mu.Lock()
	f.d.guests++
	idle := f.d.idle
	f.d.mu.Unlock()
	f.d.ring() // the desk may only be waiting for more work
	done := sync.OnceFunc(func() {
		f.d.mu.Lock()
		f.d.guests--
		f.d.quiet = time.Now().Add(f.d.o.Hold())
		f.d.mu.Unlock()
		f.d.ring()
	})
	select {
	case <-idle:
	case <-ctx.Done():
		done()
		return nil, nil, context.Cause(ctx)
	}
	m, release, err := f.s.Use(ctx, role)
	if err != nil {
		done()
		return nil, nil, err
	}
	return m, func() { release(); done() }, nil
}
