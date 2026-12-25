package speak

import (
	"bytes"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/binary"
	"errors"
	"io"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"localai/internal/files"
	"localai/internal/lang"
	"localai/internal/llm"
	"localai/internal/media"
	"localai/internal/speech"
	"localai/internal/storage"
	"localai/internal/workflows/transcribe"
)

var (
	// ErrText means that there is nothing to read, or too much.
	ErrText = errors.New("nothing to read aloud, or too much")
	// ErrChoice means a voice, speed or pause that does not exist.
	ErrChoice = errors.New("no such voice, speed or pause")
	// ErrGone means that this reading is not there any more.
	ErrGone = errors.New("the reading is gone")
	// ErrState means that this cannot be done now.
	ErrState = errors.New("not possible in this state")

	errStopped = errors.New("stopped by the person")
	errClosing = errors.New("the app closes")
)

const (
	// MaxLetters of a text have about two hours of sound.
	MaxLetters = 90_000
	maxSay     = 1000
	maxFile    = 64 << 20 // bytes of one sentence
	maxGap     = 5000
	// maxHeard is the longest sentence that the speech model takes in one go.
	maxHeard = 30_000 // milliseconds
)

// Speeds that can be chosen.
var Speeds = []float64{0.85, 1, 1.2}

// Line is a sentence.
type Line struct {
	Seq   int    `json:"seq"`
	Text  string `json:"text"`
	Say   string `json:"say"`   // what is said in its place, or empty
	Opens bool   `json:"opens"` // the first of a paragraph
	State string `json:"state"` // waiting, read, heard or failed
	Doubt bool   `json:"doubt"` // it sounded like something else
	Take  int    `json:"take"`  // another one stands for another sound
	MS    int    `json:"ms"`    // at the chosen speed
	Pause int    `json:"pause"` // before it, in milliseconds
}

// Reading is a text that is read aloud. There is one at a time.
type Reading struct {
	ID    string  `json:"id"`
	Title string  `json:"title"`
	Voice string  `json:"voice"`
	Speed float64 `json:"speed"`
	Gap   int     `json:"gap"`   // between paragraphs, in milliseconds
	State string  `json:"state"` // running, done, stopped or failed
	Code  string  `json:"code"`  // why it failed
	Saved bool    `json:"saved"`
	Lines []Line  `json:"lines"`
}

// Order asks for a new reading.
type Order struct {
	Text  string  `json:"text"`
	Title string  `json:"title"` // empty: the first words
	Voice string  `json:"voice"`
	Speed float64 `json:"speed"`
	Gap   int     `json:"gap"`
}

// Options connect the desk to the rest of the app.
type Options struct {
	Store *storage.Store
	Open  func(ctx context.Context) (Engine, error)
	// Listen lends the speech model. It is nil or gives llm.ErrNoModel when there is none; then nothing is listened to.
	Listen func(ctx context.Context, use func(ctx context.Context, model transcribe.Hearer) error) error
	FFmpeg func() string
	Emit   func(name string, data any)
}

// Desk reads one text at a time in the background.
type Desk struct {
	o    Options
	life context.Context
	end  context.CancelCauseFunc
	work sync.WaitGroup

	change sync.Mutex // one change of the reading at a time

	mu   sync.Mutex
	stop context.CancelCauseFunc // ends the work; nil while nothing is read
	idle chan struct{}           // closed when it has ended
}

// NewDesk starts the desk. What was in work when the app ended waits for the person.
func NewDesk(ctx context.Context, o Options) (*Desk, error) {
	d := &Desk{o: o}
	d.life, d.end = context.WithCancelCause(context.Background())
	_, err := o.Store.DB.ExecContext(ctx, `UPDATE reading SET state = 'stopped' WHERE state = 'running'`)
	return d, err
}

// Close stops the work and waits for it.
func (d *Desk) Close() {
	d.end(errClosing)
	d.work.Wait()
}

// Busy says whether the engine is in use.
func (d *Desk) Busy() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.stop != nil
}

func (d *Desk) changed() { d.o.Emit("speak.changed", nil) }

// Current returns the reading, or nil.
func (d *Desk) Current(ctx context.Context) (*Reading, error) {
	r := &Reading{Lines: []Line{}}
	err := d.o.Store.DB.QueryRowContext(ctx, `SELECT id, title, voice, speed, gap, state, error_code, saved FROM reading`).Scan(&r.ID, &r.Title, &r.Voice, &r.Speed, &r.Gap, &r.State, &r.Code, &r.Saved)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	rows, err := d.o.Store.DB.QueryContext(ctx, `SELECT seq, text, say, opens, state, doubt, take, ms FROM reading_line WHERE reading = ? ORDER BY seq`, r.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var l Line
		if err := rows.Scan(&l.Seq, &l.Text, &l.Say, &l.Opens, &l.State, &l.Doubt, &l.Take, &l.MS); err != nil {
			return nil, err
		}
		l.MS = int(float64(l.MS) / r.Speed)
		if l.Pause = breath; l.Opens {
			l.Pause = r.Gap
		}
		if l.Seq == 0 {
			l.Pause = 0
		}
		r.Lines = append(r.Lines, l)
	}
	return r, rows.Err()
}

func (l Line) there() bool { return l.State == "read" || l.State == "heard" }

// Start reads a new text in place of the one before.
func (d *Desk) Start(ctx context.Context, o Order) error {
	if len([]rune(o.Text)) > MaxLetters {
		return ErrText
	}
	list := split(o.Text)
	if len(list) == 0 {
		return ErrText
	}
	if !known(o.Voice) || !slices.Contains(Speeds, o.Speed) || o.Gap < 0 || o.Gap > maxGap {
		return ErrChoice
	}
	if o.Title = strings.TrimSpace(o.Title); o.Title == "" {
		o.Title = files.ShortName(list[0].text, lang.T("Giọng đọc"))
	}
	d.change.Lock()
	defer d.change.Unlock()
	if err := d.clear(ctx); err != nil {
		return err
	}
	tx, err := d.o.Store.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	id := rand.Text()
	if _, err := tx.ExecContext(ctx, `INSERT INTO reading (id, title, voice, speed, gap, state) VALUES (?, ?, ?, ?, ?, 'stopped')`, id, o.Title, o.Voice, o.Speed, o.Gap); err != nil {
		return err
	}
	for i, s := range list {
		if _, err := tx.ExecContext(ctx, `INSERT INTO reading_line (reading, seq, opens, text, state) VALUES (?, ?, ?, ?, 'waiting')`, id, i, s.opens, s.text); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	return d.begin(ctx)
}

// Clear stops and deletes the reading.
func (d *Desk) Clear(ctx context.Context) error {
	d.change.Lock()
	defer d.change.Unlock()
	defer d.changed()
	return d.clear(ctx)
}

func (d *Desk) clear(ctx context.Context) error {
	d.halt()
	r, err := d.Current(ctx)
	if r == nil || err != nil {
		return err
	}
	if _, err := d.o.Store.DB.ExecContext(ctx, `DELETE FROM reading WHERE id = ?`, r.ID); err != nil {
		return err
	}
	for _, l := range r.Lines {
		d.forget(fileName(r.ID, l.Seq, l.Take))
	}
	return nil
}

func (d *Desk) forget(name string) {
	if root, err := d.o.Store.Root(); err == nil {
		_ = root.Remove(name) // one that stays is only lost room
		_ = root.Close()
	}
}

// Stop ends the work. What was read stays and can be heard.
func (d *Desk) Stop() {
	d.change.Lock()
	defer d.change.Unlock()
	d.halt()
}

func (d *Desk) halt() {
	d.mu.Lock()
	stop, idle := d.stop, d.idle
	d.mu.Unlock()
	if stop != nil {
		stop(errStopped)
		<-idle
	}
}

// Go goes on with sentences that wait or failed.
func (d *Desk) Go(ctx context.Context) error {
	return d.again(ctx, `UPDATE reading_line SET state = 'waiting' WHERE state = 'failed'`)
}

// Voice reads everything once more with another voice.
func (d *Desk) Voice(ctx context.Context, voice string) error {
	if !known(voice) {
		return ErrChoice
	}
	d.change.Lock()
	defer d.change.Unlock()
	d.halt()
	r, err := d.Current(ctx)
	if err != nil {
		return err
	}
	if r == nil {
		return ErrGone
	}
	if _, err := d.o.Store.DB.ExecContext(ctx, `UPDATE reading SET voice = ?, saved = 0`, voice); err != nil {
		return err
	}
	for _, l := range r.Lines {
		if err := d.anew(ctx, r.ID, l, l.Say); err != nil {
			return err
		}
	}
	return d.begin(ctx)
}

// Redo reads one sentence once more. say is what to say in its place, or empty for the sentence as it is.
func (d *Desk) Redo(ctx context.Context, seq int, say string) error {
	if say = strings.Join(strings.Fields(cue.ReplaceAllString(say, " ")), " "); len([]rune(say)) > maxSay {
		return ErrText
	}
	d.change.Lock()
	defer d.change.Unlock()
	r, err := d.Current(ctx)
	if err != nil {
		return err
	}
	if r == nil || seq < 0 || seq >= len(r.Lines) {
		return ErrGone
	}
	if r.State == "running" {
		return ErrState
	}
	if say == r.Lines[seq].Text {
		say = ""
	}
	if err := d.anew(ctx, r.ID, r.Lines[seq], say); err != nil {
		return err
	}
	return d.begin(ctx)
}

// anew throws the sound of a sentence away. Another number for the file keeps the page from playing the old one.
func (d *Desk) anew(ctx context.Context, id string, l Line, say string) error {
	_, err := d.o.Store.DB.ExecContext(ctx, `UPDATE reading_line SET state = 'waiting', doubt = 0, ms = 0, take = take + 1, say = ? WHERE reading = ? AND seq = ?`, say, id, l.Seq)
	if err == nil {
		d.forget(fileName(id, l.Seq, l.Take))
	}
	return err
}

func (d *Desk) again(ctx context.Context, change string) error {
	d.change.Lock()
	defer d.change.Unlock()
	if d.Busy() {
		return ErrState
	}
	if _, err := d.o.Store.DB.ExecContext(ctx, change); err != nil {
		return err
	}
	return d.begin(ctx)
}

// Pace changes the speed and the pause between paragraphs. Nothing has to be read again.
func (d *Desk) Pace(ctx context.Context, speed float64, gap int) error {
	if !slices.Contains(Speeds, speed) || gap < 0 || gap > maxGap {
		return ErrChoice
	}
	d.change.Lock()
	defer d.change.Unlock()
	_, err := d.o.Store.DB.ExecContext(ctx, `UPDATE reading SET speed = ?, gap = ?, saved = 0`, speed, gap)
	d.changed()
	return err
}

// begin starts the work. The caller holds change, and nothing is in work.
func (d *Desk) begin(ctx context.Context) error {
	n, err := d.o.Store.DB.ExecContext(ctx, `UPDATE reading SET state = 'running', error_code = '', saved = 0`)
	if err != nil {
		return err
	}
	if n, err := n.RowsAffected(); err != nil || n == 0 {
		return errors.Join(err, ErrGone)
	}
	run, stop := context.WithCancelCause(d.life)
	idle := make(chan struct{})
	d.mu.Lock()
	d.stop, d.idle = stop, idle
	d.mu.Unlock()
	d.changed()
	d.work.Go(func() {
		err := d.read(run)
		if err == nil {
			err = d.listen(run)
		}
		state, code := "done", ""
		switch {
		case run.Err() != nil:
			state = "stopped"
		case err != nil:
			state, code = "failed", codeOf(err)
		}
		_, _ = d.o.Store.DB.ExecContext(context.Background(), `UPDATE reading SET state = ?, error_code = ?`, state, code)
		stop(nil)
		d.mu.Lock()
		d.stop = nil
		d.mu.Unlock()
		close(idle)
		d.changed()
	})
	return nil
}

func codeOf(err error) string {
	switch {
	case errors.Is(err, llm.ErrNoModel):
		return "no_model"
	case storage.IsFull(err):
		return "disk_full"
	}
	return "engine"
}

func (d *Desk) read(ctx context.Context) error {
	r, err := d.Current(ctx)
	if err != nil || r == nil {
		return err
	}
	if !slices.ContainsFunc(r.Lines, func(l Line) bool { return l.State == "waiting" }) {
		return nil
	}
	root, err := d.o.Store.Root()
	if err != nil {
		return err
	}
	err = root.MkdirAll("speak", 0o700)
	if err = errors.Join(err, root.Close()); err != nil {
		return err
	}
	e, err := d.o.Open(ctx)
	if err != nil {
		return err
	}
	defer e.Close()
	for _, l := range r.Lines {
		if l.State != "waiting" {
			continue
		}
		text := l.Text
		if l.Say != "" {
			text = l.Say
		}
		length, err := d.say(ctx, e, text, r.Voice, fileName(r.ID, l.Seq, l.Take))
		state := "read"
		if errors.Is(err, errLine) { // the others may still go well
			state, err = "failed", nil
		}
		if err != nil {
			return err
		}
		if _, err := d.o.Store.DB.ExecContext(ctx, `UPDATE reading_line SET state = ?, ms = ? WHERE reading = ? AND seq = ?`, state, length, r.ID, l.Seq); err != nil {
			return err
		}
		d.changed()
	}
	return nil
}

func (d *Desk) say(ctx context.Context, e Engine, text, voice, name string) (ms int, err error) {
	var sound []int16
	for range tries { // another try often goes well
		if err = e.Say(ctx, text, voice, filepath.Join(d.o.Store.Dir, filepath.FromSlash(name))); errors.Is(err, errLine) {
			continue
		}
		if err != nil {
			return 0, err
		}
		if sound, err = d.sound(name); err != nil {
			return 0, err
		}
		if len(sound) > 0 && !babbles(text, sound) {
			break
		}
	}
	if len(sound) == 0 {
		return 0, errLine
	}
	return lengthOf(len(sound)), nil
}

func (d *Desk) sound(name string) ([]int16, error) {
	b, err := d.o.Store.ReadFile(name, maxFile)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, ErrGone
	}
	if err != nil {
		return nil, err
	}
	return samples(b)
}

// listen compares what the speech model hears with the text. It is an extra: without a model, or when it does not work, the reading is done all the same.
func (d *Desk) listen(ctx context.Context) error {
	r, err := d.Current(ctx)
	if err != nil || r == nil {
		return err
	}
	todo := slices.DeleteFunc(r.Lines, func(l Line) bool { return l.State != "read" || int(float64(l.MS)*r.Speed) > maxHeard })
	if d.o.Listen == nil || len(todo) == 0 {
		return nil
	}
	_ = d.o.Listen(ctx, func(ctx context.Context, model transcribe.Hearer) error {
		for len(todo) > 0 {
			l := todo[0]
			sound, err := d.sound(fileName(r.ID, l.Seq, l.Take))
			if err != nil {
				return err
			}
			heard, err := model.Hear(ctx, forListener(sound), speech.Options{Language: "vi"})
			if err != nil {
				return err
			}
			said := ""
			for _, s := range heard.Segments {
				said += " " + s.Text
			}
			text := l.Text
			if l.Say != "" {
				text = l.Say
			}
			if _, err := d.o.Store.DB.ExecContext(ctx, `UPDATE reading_line SET state = 'heard', doubt = ? WHERE reading = ? AND seq = ?`, differs(text, said), r.ID, l.Seq); err != nil {
				return err
			}
			todo = todo[1:]
			d.changed()
		}
		return nil
	})
	return nil
}

// Sound returns a sentence as a WAV at the chosen speed.
func (d *Desk) Sound(ctx context.Context, seq int) ([]byte, error) {
	r, err := d.Current(ctx)
	if err != nil {
		return nil, err
	}
	if r == nil || seq < 0 || seq >= len(r.Lines) || !r.Lines[seq].there() {
		return nil, ErrGone
	}
	sound, err := d.sound(fileName(r.ID, seq, r.Lines[seq].Take))
	if err != nil {
		return nil, err
	}
	return wavOf(stretch(sound, r.Speed))
}

func wavOf(sound []int16) ([]byte, error) {
	var b bytes.Buffer
	err := writeWAV(&b, sound)
	return b.Bytes(), err
}

// Sample lets a voice say a few words. They are kept for the next time.
func (d *Desk) Sample(ctx context.Context, voice string) ([]byte, error) {
	all, err := Voices()
	if err != nil {
		return nil, err
	}
	i := slices.IndexFunc(all, func(v Voice) bool { return v.Name == voice })
	if i < 0 {
		return nil, ErrChoice
	}
	d.change.Lock()
	defer d.change.Unlock()
	name := fileName("VOICE", i)
	if sound, err := d.sound(name); err == nil {
		return wavOf(sound)
	}
	root, err := d.o.Store.Root()
	if err != nil {
		return nil, err
	}
	err = root.MkdirAll("speak", 0o700)
	if err = errors.Join(err, root.Close()); err != nil {
		return nil, err
	}
	e, err := d.o.Open(ctx)
	if err != nil {
		return nil, err
	}
	defer e.Close()
	if _, err := d.say(ctx, e, "Xin chào, mình là "+voice+". Mình có thể đọc bài viết, thông báo hoặc bài giảng cho bạn nghe.", voice, name); err != nil {
		d.forget(name)
		return nil, err
	}
	sound, err := d.sound(name)
	if err != nil {
		return nil, err
	}
	return wavOf(sound)
}

// Export gives the whole reading to save as "m4a" or "wav". Sentences that could not be read are left out.
func (d *Desk) Export(ctx context.Context, kind string, save func(name string, from io.Reader) error) error {
	r, err := d.Current(ctx)
	if err != nil {
		return err
	}
	if r == nil {
		return ErrGone
	}
	if r.State == "running" || !slices.ContainsFunc(r.Lines, Line.there) {
		return ErrState
	}
	ffmpeg := ""
	if kind == "m4a" {
		if ffmpeg = d.o.FFmpeg(); ffmpeg == "" {
			return media.ErrNoDecoder
		}
	} else if kind != "wav" {
		return ErrChoice
	}
	whole, err := d.o.Store.Scratch(rand.Text())
	if err != nil {
		return err
	}
	defer whole.Remove()
	from, to := io.Pipe()
	go func() { _ = to.CloseWithError(d.pour(ctx, r, to)) }()
	err = whole.Write(from)
	_ = from.CloseWithError(err)
	if err != nil {
		return err
	}
	if kind == "m4a" {
		small, err := d.o.Store.Scratch(rand.Text())
		if err != nil {
			return err
		}
		defer small.Remove()
		if err := media.ToM4A(ctx, ffmpeg, whole.Path, small.Path, lang.T(noteAI)); err != nil {
			return err
		}
		whole = small
	}
	f, err := whole.Open()
	if err != nil {
		return err
	}
	defer f.Close()
	if err := save(r.Title+"."+kind, f); err != nil {
		return err
	}
	_, err = d.o.Store.DB.ExecContext(ctx, `UPDATE reading SET saved = 1 WHERE id = ?`, r.ID)
	d.changed()
	return err
}

// pour writes the sentences one after the other with their pauses. The length comes first in the file, so it is counted before.
func (d *Desk) pour(ctx context.Context, r *Reading, w io.Writer) error {
	each := func(do func(sound []int16, pause int) error) error {
		first := true
		for _, l := range r.Lines {
			if !l.there() {
				continue
			}
			if err := ctx.Err(); err != nil {
				return err
			}
			sound, err := d.sound(fileName(r.ID, l.Seq, l.Take))
			if err != nil {
				return err
			}
			pause := l.Pause * rate / 1000
			if first {
				pause = 0
			}
			first = false
			if err := do(stretch(sound, r.Speed), pause); err != nil {
				return err
			}
		}
		return nil
	}
	size := 0
	if err := each(func(sound []int16, pause int) error { size += 2 * (len(sound) + pause); return nil }); err != nil {
		return err
	}
	if err := writeHead(w, size, lang.T(noteAI)); err != nil {
		return err
	}
	return each(func(sound []int16, pause int) error {
		if err := binary.Write(w, binary.LittleEndian, make([]int16, pause)); err != nil {
			return err
		}
		return binary.Write(w, binary.LittleEndian, sound)
	})
}
