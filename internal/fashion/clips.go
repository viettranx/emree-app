package fashion

import (
	"bytes"
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"path"
	"strings"
	"time"

	"localai/internal/lang"
	"localai/internal/llm"
)

const (
	films    = "fashion/clips"
	maxClip  = 64 << 20
	maxClips = 200
	maxAtOne = 60 // clips asked for in one go
)

// Clip is a short silent video of an approved picture.
type Clip struct {
	ID     string `json:"id"`
	Look   string `json:"look"`
	Name   string `json:"name"` // that of the outfit
	Motion string `json:"motion"`
	State  string `json:"state"` // queued, running, done or failed
	Code   string `json:"code"`  // why it failed
	// Old means that the picture it was made of is no longer the approved one. Such a clip is not given out.
	Old bool `json:"old"`

	picture string
	words   string // in English
}

const clipQuery = `SELECT c.id, c.look, l.name, c.motion, c.state, c.error_code, NOT (l.approved AND l.picture = c.picture), c.picture, c.words FROM fashion_clip c JOIN fashion_look l ON l.id = c.look`

func scanClip(row interface{ Scan(...any) error }) (c Clip, err error) {
	err = row.Scan(&c.ID, &c.Look, &c.Name, &c.Motion, &c.State, &c.Code, &c.Old, &c.picture, &c.words)
	return c, err
}

// Clips lists them in the order in which they were asked for.
func (d *Desk) Clips(ctx context.Context) ([]Clip, error) { return d.clips(ctx, `1`) }

func (d *Desk) clips(ctx context.Context, where string, args ...any) ([]Clip, error) {
	rows, err := d.o.Store.DB.QueryContext(ctx, clipQuery+` WHERE `+where+` ORDER BY c.created_at, c.id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Clip{}
	for rows.Next() {
		c, err := scanClip(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// Film queues a clip for each of these outfits. All of their pictures must be approved.
func (d *Desk) Film(ctx context.Context, looks []string, motion, words string) error {
	words = plain(words)
	switch {
	case motion == ownMotion && (words == "" || len([]rune(words)) > maxNote), motion != ownMotion && motions[motion] == "":
		return ErrWish
	case len(looks) == 0:
		return ErrState
	case len(looks) > maxAtOne:
		return ErrFull
	case motion != ownMotion:
		return d.queueClips(ctx, looks, motion, "")
	}
	english, err := d.o.English(ctx, words)
	if errors.Is(err, llm.ErrNoModel) {
		return ErrNoTranslator
	}
	if err != nil {
		return err
	}
	return d.queueClips(ctx, looks, motion, plain(english))
}

func (d *Desk) queueClips(ctx context.Context, looks []string, motion, words string) error {
	tx, err := d.o.Store.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	var n int
	if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM fashion_clip`).Scan(&n); err != nil {
		return err
	}
	if n+len(looks) > maxClips {
		return ErrFull
	}
	now := time.Now().UnixMicro()
	for i, look := range looks {
		res, err := tx.ExecContext(ctx, `INSERT INTO fashion_clip (id, look, picture, motion, words, state, created_at)
			SELECT ?, id, picture, ?, ?, 'queued', ? FROM fashion_look WHERE id = ? AND approved = 1 AND picture <> ''`, rand.Text(), motion, words, now+int64(i), look)
		if err != nil {
			return err
		}
		if n, err := res.RowsAffected(); err != nil || n != 1 {
			return errors.Join(err, ErrState)
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	d.changed()
	d.begin()
	return nil
}

// FilmAgain makes another clip like this one, which stays. One that failed is replaced.
func (d *Desk) FilmAgain(ctx context.Context, id string) error {
	c, err := scanClip(d.o.Store.DB.QueryRowContext(ctx, clipQuery+` WHERE c.id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return ErrGone
	}
	if err != nil {
		return err
	}
	if c.Old || c.State != "done" && c.State != "failed" {
		return ErrState
	}
	if err := d.queueClips(ctx, []string{c.Look}, c.Motion, c.words); err != nil || c.State == "done" {
		return err
	}
	return d.RemoveClip(ctx, id)
}

// RemoveClip deletes a clip that is not in work.
func (d *Desk) RemoveClip(ctx context.Context, id string) error {
	if err := d.change(ctx, `DELETE FROM fashion_clip WHERE id = ? AND state <> 'running'`, id); err != nil {
		return err
	}
	d.forget(film(id))
	return nil
}

// unqueue drops the clips that wait for a picture which is no longer approved.
func (d *Desk) unqueue(ctx context.Context, look string) error {
	_, err := d.o.Store.DB.ExecContext(ctx, `DELETE FROM fashion_clip WHERE look = ? AND state IN ('queued', 'failed')`, look)
	d.changed()
	return err
}

// Clip returns a finished clip as MP4.
func (d *Desk) Clip(ctx context.Context, id string) ([]byte, error) {
	var n int
	if err := d.o.Store.DB.QueryRowContext(ctx, `SELECT count(*) FROM fashion_clip WHERE id = ? AND state = 'done'`, id).Scan(&n); err != nil {
		return nil, err
	}
	if n == 0 {
		return nil, ErrGone
	}
	return d.o.Store.ReadFile(film(id), maxClip)
}

func film(id string) string { return path.Join(films, id+".mp4") }

func (d *Desk) film(ctx context.Context, e Engine, c Clip) error {
	first, err := d.o.Store.ReadFile(render(c.picture), maxPicture)
	if err != nil {
		return err
	}
	graph, err := filmRecipe(c.ID, seed(), c.Motion, c.words)
	if err != nil {
		return err
	}
	made, err := d.filmed(ctx, e, graph, c.ID, first)
	if err != nil {
		return err
	}
	return d.o.Store.WriteFile(film(c.ID), made)
}

func (d *Desk) filmed(ctx context.Context, e Engine, graph map[string]any, id string, first []byte) ([]byte, error) {
	mark, err := stock.ReadFile("stock/label-clip.png")
	if err != nil {
		return nil, err
	}
	if err := d.lay(map[string][]byte{firstFile: first, labelFile: mark}); err != nil {
		return nil, err
	}
	if err := e.Run(ctx, graph, d.tell); err != nil {
		return nil, err
	}
	made, err := d.o.Store.ReadFile(path.Join(Work, "output", id+"_00001_.mp4"), maxClip)
	if err != nil {
		return nil, errors.Join(llm.ErrEngine, err)
	}
	if len(made) < 8 || !bytes.Equal(made[4:8], []byte("ftyp")) {
		return nil, llm.ErrEngine
	}
	d.clear("output")
	return made, nil
}

func (d *Desk) finishClip(c Clip, err error) {
	ctx := context.Background()
	switch {
	case err == nil:
		_, err = d.o.Store.DB.ExecContext(ctx, `UPDATE fashion_clip SET state = 'done' WHERE id = ?`, c.ID)
	case errors.Is(err, errStop), errors.Is(err, errClosing):
		_, err = d.o.Store.DB.ExecContext(ctx, `DELETE FROM fashion_clip WHERE id = ?`, c.ID)
		d.forget(film(c.ID))
	default:
		_, err = d.o.Store.DB.ExecContext(ctx, `UPDATE fashion_clip SET state = 'failed', error_code = ? WHERE id = ?`, reason(err), c.ID)
	}
	if err != nil {
		d.forget(film(c.ID))
	}
	d.changed()
}

func (d *Desk) exportClips(ctx context.Context, want Parts, save func(name string, b []byte) error) (int, error) {
	all, err := d.clips(ctx, `c.state = 'done' AND l.approved AND l.picture = c.picture`)
	if err != nil {
		return 0, err
	}
	n := 0
	if want.Joined && len(all) > 1 {
		b, err := d.joined(ctx, all)
		if err != nil {
			return 0, err
		}
		if err := save(lang.T("Video ghép")+".mp4", b); err != nil {
			return 0, err
		}
		n++
	}
	for _, c := range all {
		if !want.Clips {
			break
		}
		b, err := d.o.Store.ReadFile(film(c.ID), maxClip)
		if err != nil {
			return n, err
		}
		if err := save(c.Name+".mp4", b); err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}

func (d *Desk) joined(ctx context.Context, all []Clip) ([]byte, error) {
	var text strings.Builder
	for _, c := range all {
		text.WriteString("file " + c.ID + ".mp4\n") // the ids have letters and digits only
	}
	id := rand.Text()
	list, to := path.Join(films, id+".txt"), film(id)
	defer d.forget(list, to)
	if err := d.o.Store.WriteFile(list, []byte(text.String())); err != nil {
		return nil, err
	}
	from, err := d.o.Store.Path(list)
	if err != nil {
		return nil, err
	}
	out, err := d.o.Store.Path(to)
	if err != nil {
		return nil, err
	}
	if err := d.o.Join(ctx, from, out); err != nil {
		return nil, err
	}
	return d.o.Store.ReadFile(to, maxClip*4)
}
