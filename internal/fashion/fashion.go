// Package fashion makes pictures on the graphics card, one after the other. It dresses a made-up model in the outfits of a shop, where every picture waits for the person's approval and only approved ones become clips, and it draws and edits pictures as the person describes them.
package fashion

import (
	"context"
	"crypto/rand"
	"database/sql"
	"embed"
	"encoding/json"
	"errors"
	"path"
	"slices"
	"strings"
	"time"

	"localai/internal/hardware"
)

var (
	ErrGone  = errors.New("this outfit or place is not there")
	ErrState = errors.New("this is not possible now")
	ErrWish  = errors.New("the remark cannot be used")
	// ErrNoTranslator means that the person's own words cannot be put into English.
	ErrNoTranslator = errors.New("no model can translate the motion")
	ErrFull         = errors.New("there are too many outfits")
)

//go:embed stock
var stock embed.FS

const (
	folder     = "fashion/assets"
	renders    = "fashion/renders"
	maxPicture = 32 << 20
	maxLooks   = 60
	maxPlaces  = 40
	maxName    = 80 // letters
)

// What the card and the computer need at least. Both show a little less than what is printed on the box.
var least = map[Need]struct{ card, ram int64 }{
	NeedFashion: {23 << 30, 29 << 30},
	NeedEdit:    {23 << 30, 29 << 30},
	NeedMake:    {15 << 29, 15 << 30}, // 7.5 GiB
}

// Fits says whether the machine can do this work.
func Fits(p hardware.Profile, need Need) (card, ram bool) {
	i := slices.IndexFunc(p.GPUs, func(g hardware.GPU) bool { return g.ID == p.GPU })
	l := least[need]
	card = p.GPU != "" && i >= 0 && p.GPUs[i].Vendor == hardware.NVIDIA && p.GPUs[i].Memory.Total >= l.card
	return card, p.RAM.Total >= l.ram
}

const (
	betterRAM = 64       // GB, as printed on the box
	nearlyAll = 60 << 30 // what a computer with that much shows at least
)

// BetterRAM returns how many GB of memory the large models should have on this machine, or 0 when it has enough.
// They work with less, but on Windows what does not fit on the card fills nearly all the memory the system can give.
func BetterRAM(p hardware.Profile) int {
	if p.OS.System != "windows" || p.RAM.Total >= nearlyAll {
		return 0
	}
	return betterRAM
}

// Place is where the model stands. Own is false for those that come with the app, whose names the page knows.
type Place struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Own  bool   `json:"own"`
}

var places = []Place{{ID: "cafe"}, {ID: "park"}}

// Look is an outfit, the place for it and what was made of it.
type Look struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Place    string `json:"place"`
	State    string `json:"state"`   // ready, queued, running, done or failed
	Code     string `json:"code"`    // why the last try failed
	Picture  string `json:"picture"` // names the picture in use; empty while there is none
	Newer    string `json:"newer"`   // the same for one made again, until the person chooses
	Approved bool   `json:"approved"`

	outfit string
	wish   Wish
}

const lookColumns = `id, name, outfit, place, state, error_code, picture, newer, approved, wish_json`

func scanLook(row interface{ Scan(...any) error }) (Look, error) {
	var l Look
	var wish string
	err := row.Scan(&l.ID, &l.Name, &l.outfit, &l.Place, &l.State, &l.Code, &l.Picture, &l.Newer, &l.Approved, &wish)
	if err != nil {
		return l, err
	}
	return l, json.Unmarshal([]byte(wish), &l.wish)
}

// Looks lists the outfits in the order in which they were added.
func (d *Desk) Looks(ctx context.Context) ([]Look, error) {
	rows, err := d.o.Store.DB.QueryContext(ctx, `SELECT `+lookColumns+` FROM fashion_look ORDER BY created_at, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Look{}
	for rows.Next() {
		l, err := scanLook(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

func (d *Desk) look(ctx context.Context, id string) (Look, error) {
	l, err := scanLook(d.o.Store.DB.QueryRowContext(ctx, `SELECT `+lookColumns+` FROM fashion_look WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrGone
	}
	return l, err
}

// Places lists where the model can stand.
func (d *Desk) Places(ctx context.Context) ([]Place, error) {
	rows, err := d.o.Store.DB.QueryContext(ctx, `SELECT id, name FROM fashion_place ORDER BY created_at, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := slices.Clone(places)
	for rows.Next() {
		p := Place{Own: true}
		if err := rows.Scan(&p.ID, &p.Name); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// name makes the name of a file fit to be shown.
func name(file string) string {
	n := strings.ToValidUTF8(strings.TrimSuffix(file, path.Ext(file)), "")
	if r := []rune(n); len(r) > maxName {
		n = string(r[:maxName])
	}
	return n
}

// AddLook keeps a photo of an outfit. jpeg was read by the safe reader, never the file itself.
func (d *Desk) AddLook(ctx context.Context, file string, jpeg []byte) error {
	return d.add(ctx, "fashion_look", maxLooks, jpeg, func(id, rel string, now int64) error {
		_, err := d.o.Store.DB.ExecContext(ctx, `INSERT INTO fashion_look (id, name, outfit, place, state, created_at) VALUES (?, ?, ?, ?, 'ready', ?)`, id, name(file), rel, places[0].ID, now)
		return err
	})
}

// AddPlace keeps a photo of an empty place.
func (d *Desk) AddPlace(ctx context.Context, file string, jpeg []byte) error {
	return d.add(ctx, "fashion_place", maxPlaces, jpeg, func(id, rel string, now int64) error {
		_, err := d.o.Store.DB.ExecContext(ctx, `INSERT INTO fashion_place (id, name, file, created_at) VALUES (?, ?, ?, ?)`, id, name(file), rel, now)
		return err
	})
}

func (d *Desk) add(ctx context.Context, table string, most int, jpeg []byte, insert func(id, rel string, now int64) error) error {
	var n int
	if err := d.o.Store.DB.QueryRowContext(ctx, `SELECT count(*) FROM `+table).Scan(&n); err != nil {
		return err
	}
	if n >= most {
		return ErrFull
	}
	id := rand.Text()
	rel := path.Join(folder, id+".jpg")
	if err := d.o.Store.WriteFile(rel, jpeg); err != nil {
		return err
	}
	if err := insert(id, rel, time.Now().UnixMicro()); err != nil {
		d.forget(rel)
		return err
	}
	d.changed()
	return nil
}

// forget deletes files of the data folder. One that stays behind is still counted and deleted with all data.
func (d *Desk) forget(files ...string) {
	root, err := d.o.Store.Root()
	if err != nil {
		return
	}
	defer root.Close()
	for _, f := range files {
		if f != "" {
			_ = root.Remove(f)
		}
	}
}

// RemovePlace deletes a place of the person that no outfit uses.
func (d *Desk) RemovePlace(ctx context.Context, id string) error {
	var file string
	err := d.o.Store.DB.QueryRowContext(ctx, `DELETE FROM fashion_place WHERE id = ? AND NOT EXISTS (SELECT 1 FROM fashion_look WHERE place = ?) RETURNING file`, id, id).Scan(&file)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrState
	}
	if err != nil {
		return err
	}
	d.forget(file)
	d.changed()
	return nil
}

// RemoveLook deletes an outfit with its pictures, unless one is being made.
func (d *Desk) RemoveLook(ctx context.Context, id string) error {
	var outfit, picture, newer string
	clips, err := d.clips(ctx, `c.look = ?`, id)
	if err != nil {
		return err
	}
	err = d.o.Store.DB.QueryRowContext(ctx, `DELETE FROM fashion_look WHERE id = ? AND state <> 'running' AND NOT EXISTS (SELECT 1 FROM fashion_clip WHERE look = ? AND state = 'running') RETURNING outfit, picture, newer`, id, id).Scan(&outfit, &picture, &newer)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrState
	}
	if err != nil {
		return err
	}
	d.forget(outfit, render(picture), render(newer))
	for _, c := range clips {
		d.forget(film(c.ID))
	}
	d.changed()
	return nil
}

// SetPlace says where the model stands in the next picture. It cannot change under a picture that was made.
func (d *Desk) SetPlace(ctx context.Context, id, place string) error {
	all, err := d.Places(ctx)
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(all, func(p Place) bool { return p.ID == place }) {
		return ErrGone
	}
	return d.change(ctx, `UPDATE fashion_look SET place = ? WHERE id = ? AND picture = '' AND state IN ('ready', 'failed')`, place, id)
}

// Approve says that a picture may be used.
func (d *Desk) Approve(ctx context.Context, id string, on bool) error {
	if err := d.change(ctx, `UPDATE fashion_look SET approved = ? WHERE id = ? AND state = 'done' AND picture <> '' AND newer = ''`, on, id); err != nil || on {
		return err
	}
	return d.unqueue(ctx, id)
}

// Choose ends the choice between a picture and the one made again. The other one is deleted.
func (d *Desk) Choose(ctx context.Context, id string, newer bool) error {
	l, err := d.look(ctx, id)
	if err != nil {
		return err
	}
	keep, drop := l.Picture, l.Newer
	if newer {
		keep, drop = drop, keep
	}
	if err := d.change(ctx, `UPDATE fashion_look SET picture = ?, newer = '', approved = ? WHERE id = ? AND state = 'done' AND newer <> '' AND picture = ? AND newer = ?`, keep, newer, id, l.Picture, l.Newer); err != nil {
		return err
	}
	d.forget(render(drop))
	if newer {
		return d.unqueue(ctx, id)
	}
	return nil
}

func (d *Desk) change(ctx context.Context, query string, args ...any) error {
	res, err := d.o.Store.DB.ExecContext(ctx, query, args...)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n != 1 {
		return errors.Join(err, ErrState)
	}
	d.changed()
	return nil
}

func (d *Desk) changed() { d.o.Emit("fashion.changed", nil) }

func render(id string) string {
	if id == "" {
		return ""
	}
	return path.Join(renders, id+".png")
}
