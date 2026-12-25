package fashion

import (
	"bytes"
	"context"
	"crypto/rand"
	"database/sql"
	_ "embed"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"image/jpeg"
	"image/png"
	"math"
	"path"
	"strings"
	"time"

	"localai/internal/files"
	"localai/internal/lang"
)

var (
	// ErrRefused means that the words ask for a picture that the app does not make.
	ErrRefused = errors.New("the app does not make such a picture")
	// ErrRealPerson means that the words name somebody who exists. The person is warned and may go on.
	ErrRealPerson = errors.New("the picture shows somebody who exists")
	// ErrRights means that the person did not say that the photos may be used.
	ErrRights = errors.New("the right to use the photo is not confirmed")
)

const (
	maxWords    = 1000 // letters
	maxDrawings = 400
	maxAtOnce   = 4 // pictures of one order
	MaxPhotos   = 3 // for one edit
)

// Kinds of drawings.
const (
	DrawMake = "make"
	DrawEdit = "edit"
)

// Drawing is a picture made from words. An edited one has also Inputs, the pictures it was made of.
type Drawing struct {
	ID      string `json:"id"`
	Batch   string `json:"batch"`
	Kind    string `json:"kind"`
	Words   string `json:"words"`
	English string `json:"english"`
	Width   int    `json:"width"`
	Height  int    `json:"height"`
	Inputs  int    `json:"inputs"`
	State   string `json:"state"` // queued, running, done or failed
	Code    string `json:"code"`  // why it failed
}

// Photo is a picture chosen for the next edit.
type Photo struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Made bool   `json:"made"` // by this app, so nobody else has rights to it
}

// Order asks for new pictures. English replaces what the app would make of Words.
type Order struct {
	Words   string `json:"words"`
	English string `json:"english"`
	Shape   string `json:"shape"` // square, tall or wide
	Count   int    `json:"count"`
	Sure    bool   `json:"sure"` // go on although somebody who exists is named
}

var shapes = map[string]image.Point{"square": {X: 1024, Y: 1024}, "tall": {X: 896, Y: 1120}, "wide": {X: 1280, Y: 720}}

const drawingColumns = `id, batch, kind, words, english, width, height, inputs, state, error_code`

func scanDrawing(row interface{ Scan(...any) error }) (w Drawing, err error) {
	err = row.Scan(&w.ID, &w.Batch, &w.Kind, &w.Words, &w.English, &w.Width, &w.Height, &w.Inputs, &w.State, &w.Code)
	return w, err
}

// Drawings lists the pictures of a kind, the newest order first.
func (d *Desk) Drawings(ctx context.Context, kind string) ([]Drawing, error) {
	return d.drawings(ctx, `kind = ? ORDER BY (SELECT min(b.created_at) FROM drawing b WHERE b.batch = drawing.batch) DESC, created_at, id`, kind)
}

func (d *Desk) drawings(ctx context.Context, where string, args ...any) ([]Drawing, error) {
	rows, err := d.o.Store.DB.QueryContext(ctx, `SELECT `+drawingColumns+` FROM drawing WHERE `+where, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Drawing{}
	for rows.Next() {
		w, err := scanDrawing(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, w)
	}
	return out, rows.Err()
}

func (d *Desk) drawing(ctx context.Context, id string) (Drawing, error) {
	w, err := scanDrawing(d.o.Store.DB.QueryRowContext(ctx, `SELECT `+drawingColumns+` FROM drawing WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrGone
	}
	return w, err
}

func wordsOK(s string) bool { return s != "" && len([]rune(s)) <= maxWords }

// Draw queues new pictures. The words are put into English first, which also finds out what the app must not draw.
func (d *Desk) Draw(ctx context.Context, o Order) error {
	size, ok := shapes[o.Shape]
	o.Words, o.English = plain(o.Words), plain(o.English)
	if !ok || o.Count < 1 || o.Count > maxAtOnce || !wordsOK(o.Words) || len([]rune(o.English)) > 2*maxWords {
		return ErrWish
	}
	english, err := d.o.Describe(ctx, Ask{Words: o.Words, English: o.English, Sure: o.Sure})
	if err != nil {
		return err
	}
	return d.queueDrawings(ctx, Drawing{Kind: DrawMake, Words: o.Words, English: english, Width: size.X, Height: size.Y}, o.Count)
}

// Edit queues one picture made of the chosen photos. mine says that the person may use them, and sure is that of an Order.
func (d *Desk) Edit(ctx context.Context, words string, mine, sure bool) error {
	words = plain(words)
	if !wordsOK(words) {
		return ErrWish
	}
	photos, err := d.Photos(ctx)
	if err != nil {
		return err
	}
	if len(photos) == 0 {
		return ErrState
	}
	var pictures [][]byte
	for _, p := range photos {
		if !p.Made && !mine {
			return ErrRights
		}
		b, err := d.o.Store.ReadFile(photo(p.ID), maxPicture)
		if err != nil {
			return err
		}
		pictures = append(pictures, b)
	}
	first, err := jpeg.DecodeConfig(bytes.NewReader(pictures[0]))
	if err != nil {
		return err
	}
	english, err := d.o.Describe(ctx, Ask{Words: words, Photos: len(photos), Sure: sure})
	if err != nil {
		return err
	}
	size := near(first.Width, first.Height)
	return d.queueDrawings(ctx, Drawing{Kind: DrawEdit, Words: words, English: english, Width: size.X, Height: size.Y, Inputs: len(photos)}, 1, pictures...)
}

// near is the size for an edited picture: the shape of the first photo, in steps that the model takes, and not larger than what fits on the smallest card.
func near(w, h int) image.Point {
	const least, most, step = 768 * 768, 1152 * 1536, 16
	shape := min(max(float64(w)/float64(h), 1.0/3), 3)
	area := min(max(float64(w)*float64(h), least), most)
	side := func(v float64) int { return int(v/step) * step }
	return image.Pt(side(math.Sqrt(area*shape)), side(math.Sqrt(area/shape)))
}

func (d *Desk) queueDrawings(ctx context.Context, w Drawing, count int, inputs ...[]byte) (err error) {
	var n int
	if err := d.o.Store.DB.QueryRowContext(ctx, `SELECT count(*) FROM drawing`).Scan(&n); err != nil {
		return err
	}
	if n+count > maxDrawings {
		return ErrFull
	}
	tx, err := d.o.Store.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	var files []string
	defer func() {
		if err != nil {
			d.forget(files...)
		}
	}()
	batch, now := rand.Text(), time.Now().UnixMicro()
	for i := range count {
		id := rand.Text()
		for k, b := range inputs {
			files = append(files, input(id, k))
			if err := d.o.Store.WriteFile(input(id, k), b); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO drawing (`+drawingColumns+`, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, 'queued', '', ?)`,
			id, batch, w.Kind, w.Words, w.English, w.Width, w.Height, w.Inputs, now+int64(i)); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	d.changed()
	d.begin()
	return nil
}

// RemoveDrawing deletes a picture that is not in work.
func (d *Desk) RemoveDrawing(ctx context.Context, id string) error {
	n, err := d.dropDrawings(ctx, `id = ? AND state <> 'running'`, id)
	if err == nil && n == 0 {
		err = ErrState
	}
	d.changed()
	return err
}

// dropDrawings deletes pictures with everything that belongs to them.
func (d *Desk) dropDrawings(ctx context.Context, where string, args ...any) (int, error) {
	all, err := d.drawings(ctx, where, args...)
	if err != nil {
		return 0, err
	}
	if _, err := d.o.Store.DB.ExecContext(ctx, `DELETE FROM drawing WHERE `+where, args...); err != nil {
		return 0, err
	}
	for _, w := range all {
		d.forget(render(w.ID))
		for k := range w.Inputs {
			d.forget(input(w.ID, k))
		}
	}
	return len(all), nil
}

func input(id string, n int) string { return path.Join(folder, fmt.Sprintf("%s-%d.jpg", id, n)) }
func photo(id string) string        { return path.Join(folder, id+".jpg") }

// Photos lists what was chosen for the next edit, in the order in which the words count them.
func (d *Desk) Photos(ctx context.Context) ([]Photo, error) {
	rows, err := d.o.Store.DB.QueryContext(ctx, `SELECT id, name, made FROM drawing_photo ORDER BY created_at, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Photo{}
	for rows.Next() {
		var p Photo
		if err := rows.Scan(&p.ID, &p.Name, &p.Made); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// AddPhoto takes a photo of the person for the next edit. jpeg was read by the safe reader.
func (d *Desk) AddPhoto(ctx context.Context, file string, jpeg []byte) error {
	return d.addPhoto(ctx, name(file), jpeg, false)
}

func (d *Desk) addPhoto(ctx context.Context, name string, jpeg []byte, made bool) error {
	return d.add(ctx, "drawing_photo", MaxPhotos, jpeg, func(id, _ string, now int64) error {
		_, err := d.o.Store.DB.ExecContext(ctx, `INSERT INTO drawing_photo (id, name, made, created_at) VALUES (?, ?, ?, ?)`, id, name, made, now)
		return err
	})
}

func (d *Desk) RemovePhoto(ctx context.Context, id string) error {
	if err := d.change(ctx, `DELETE FROM drawing_photo WHERE id = ?`, id); err != nil {
		return err
	}
	d.forget(photo(id))
	return nil
}

// EditDrawing chooses a finished picture for the next edit, in place of what was chosen.
func (d *Desk) EditDrawing(ctx context.Context, id string) error {
	w, err := d.drawing(ctx, id)
	if err != nil {
		return err
	}
	if w.State != "done" {
		return ErrState
	}
	b, err := d.jpeg(w.ID, saveQuality, false)
	if err != nil {
		return err
	}
	old, err := d.Photos(ctx)
	if err != nil {
		return err
	}
	for _, p := range old {
		if err := d.RemovePhoto(ctx, p.ID); err != nil {
			return err
		}
	}
	return d.addPhoto(ctx, name(w.Words), b, w.Kind == DrawMake) // an edited photo still shows what others may have rights to
}

// DrawingPicture returns a JPEG for the page: a finished picture, or with n from 1 on one that it was made of.
func (d *Desk) DrawingPicture(ctx context.Context, id string, n int) ([]byte, error) {
	w, err := d.drawing(ctx, id)
	if err != nil {
		return nil, err
	}
	if n < 0 || n > w.Inputs || n == 0 && w.State != "done" {
		return nil, ErrGone
	}
	if n > 0 {
		return d.o.Store.ReadFile(input(id, n-1), maxPicture)
	}
	return d.jpeg(id, viewQuality, false)
}

// PhotoPicture returns a chosen photo.
func (d *Desk) PhotoPicture(ctx context.Context, id string) ([]byte, error) {
	var n int
	if err := d.o.Store.DB.QueryRowContext(ctx, `SELECT count(*) FROM drawing_photo WHERE id = ?`, id).Scan(&n); err != nil || n == 0 {
		return nil, errors.Join(err, ErrGone)
	}
	return d.o.Store.ReadFile(photo(id), maxPicture)
}

// ExportDrawing returns the name and the JPEG to save. over is a PNG of the same size with the words that the person put on the picture, or nothing.
func (d *Desk) ExportDrawing(ctx context.Context, id string, over []byte) (string, []byte, error) {
	w, err := d.drawing(ctx, id)
	if err != nil {
		return "", nil, err
	}
	if w.State != "done" {
		return "", nil, ErrState
	}
	b, err := d.o.Store.ReadFile(render(id), maxPicture)
	if err != nil {
		return "", nil, err
	}
	p, err := png.Decode(bytes.NewReader(b))
	if err != nil {
		return "", nil, err
	}
	if len(over) > 0 {
		size, err := png.DecodeConfig(bytes.NewReader(over))
		if err != nil || size.Width != p.Bounds().Dx() || size.Height != p.Bounds().Dy() {
			return "", nil, errors.Join(ErrWish, err)
		}
		text, err := png.Decode(bytes.NewReader(over))
		if err != nil {
			return "", nil, errors.Join(ErrWish, err)
		}
		both := image.NewRGBA(p.Bounds())
		draw.Draw(both, both.Bounds(), p, p.Bounds().Min, draw.Src)
		draw.Draw(both, both.Bounds(), text, text.Bounds().Min, draw.Over)
		p = both
	}
	var out bytes.Buffer
	err = jpeg.Encode(&out, p, &jpeg.Options{Quality: saveQuality})
	return files.ShortName(w.Words, lang.T("Ảnh")) + ".jpg", out.Bytes(), err
}

//go:embed draw.json
var drawNew []byte

func (d *Desk) draw(ctx context.Context, e Engine, w Drawing) error {
	var graph map[string]any
	var err error
	if w.Kind == DrawMake {
		graph, err = drawRecipe(w, seed())
	} else {
		graph, err = editRecipe(w, seed())
	}
	if err != nil {
		return err
	}
	for k := range w.Inputs {
		b, err := d.o.Store.ReadFile(input(w.ID, k), maxPicture)
		if err != nil {
			return err
		}
		if err := d.o.Store.WriteFile(path.Join(Work, "input", inputName(k)), b); err != nil {
			return err
		}
	}
	return d.paint(ctx, e, graph, w.ID)
}

func inputName(n int) string { return fmt.Sprintf("photo-%d.jpg", n+1) }

func drawRecipe(w Drawing, seed int64) (map[string]any, error) {
	g, in, err := read(drawNew)
	if err != nil {
		return nil, err
	}
	in("condition")["text"] = w.English
	in("canvas")["width"], in("canvas")["height"] = w.Width, w.Height
	in("sample")["seed"] = seed
	in("save")["filename_prefix"] = w.ID
	return g, nil
}

// editRecipe is the recipe for outfits with other pictures and words.
func editRecipe(w Drawing, seed int64) (map[string]any, error) {
	g, in, err := read(tryOn)
	if err != nil {
		return nil, err
	}
	c := in("condition")
	for i, node := range []string{"face", "outfit", "place"} {
		if i < w.Inputs {
			in(node)["image"] = inputName(i)
			continue
		}
		delete(g, node)
		delete(c, fmt.Sprintf("images.image_%d", i))
	}
	text := w.English
	if w.Inputs == 1 {
		text = "Edit <Picture 1>: " + strings.TrimSuffix(text, ".") + ". Keep everything else in <Picture 1> exactly the same."
	}
	c["prompt"], c["width"], c["height"] = text, w.Width, w.Height
	in("sample")["seed"] = seed
	in("save")["filename_prefix"] = w.ID
	return g, nil
}

func (d *Desk) finishDrawing(w Drawing, err error) {
	ctx := context.Background()
	switch {
	case err == nil:
		_, err = d.o.Store.DB.ExecContext(ctx, `UPDATE drawing SET state = 'done' WHERE id = ?`, w.ID)
	case errors.Is(err, errStop), errors.Is(err, errClosing):
		_, err = d.dropDrawings(ctx, `id = ?`, w.ID)
	default:
		_, err = d.o.Store.DB.ExecContext(ctx, `UPDATE drawing SET state = 'failed', error_code = ? WHERE id = ?`, reason(err), w.ID)
	}
	if err != nil {
		d.forget(render(w.ID))
	}
	d.changed()
}
