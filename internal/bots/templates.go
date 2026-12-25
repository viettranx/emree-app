package bots

import (
	"context"
	_ "embed"
	"encoding/json"
	"slices"
	"time"

	"github.com/google/uuid"

	"localai/internal/lang"
)

//go:embed templates.json
var shippedJSON []byte

var shipped = func() (list []Template) {
	if err := json.Unmarshal(shippedJSON, &list); err != nil {
		panic(err) // a fault in the file that comes with the app; a test reads it too
	}
	for i := range list {
		list[i].Shipped = true
	}
	return list
}()

// Template is a text to start from. It is copied into an assistant, so later changes do not touch the ones that exist.
type Template struct {
	ID      string `json:"id"`
	Purpose string `json:"purpose"`
	Character
	Shipped bool `json:"shipped"` // comes with the app
	Edited  bool `json:"edited"`  // the person changed one that comes with the app
}

// Templates returns those of the app, with the person's changes, and then the person's own.
func (b *Bots) Templates(ctx context.Context) ([]Template, error) {
	rows, err := b.db.QueryContext(ctx, `SELECT id, purpose, name, avatar, about, calls_self, calls_you, soul FROM bot_template ORDER BY created_at, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := slices.Clone(shipped)
	if lang.IsEnglish() {
		for i := range out {
			out[i].CallsSelf, out[i].CallsYou = "", "" // "I" and "you" need no choice
		}
		out = lang.Data(out)
	}
	for rows.Next() {
		var t Template
		if err := rows.Scan(&t.ID, &t.Purpose, &t.Name, &t.Avatar, &t.About, &t.CallsSelf, &t.CallsYou, &t.Soul); err != nil {
			return nil, err
		}
		if i := slices.IndexFunc(out, func(x Template) bool { return x.ID == t.ID }); i >= 0 {
			t.Shipped, t.Edited = true, true
			out[i] = t
		} else {
			out = append(out, t)
		}
	}
	return out, rows.Err()
}

// SaveTemplate stores a new template or a changed one.
func (b *Bots) SaveTemplate(ctx context.Context, t Template) (Template, error) {
	c, err := t.Character.clean()
	if err != nil {
		return Template{}, err
	}
	t.Character = c
	if len([]rune(t.Purpose)) > MaxAbout {
		return Template{}, ErrTooLong
	}
	if t.ID == "" {
		t.ID = uuid.NewString()
	} else if err := b.hasTemplate(ctx, t.ID); err != nil {
		return Template{}, err
	}
	_, err = b.db.ExecContext(ctx, `INSERT INTO bot_template (id, purpose, name, avatar, about, calls_self, calls_you, soul, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (id) DO UPDATE SET purpose = excluded.purpose, name = excluded.name, avatar = excluded.avatar, about = excluded.about,
			calls_self = excluded.calls_self, calls_you = excluded.calls_you, soul = excluded.soul`,
		t.ID, t.Purpose, t.Name, t.Avatar, t.About, t.CallsSelf, t.CallsYou, t.Soul, time.Now().UnixMilli())
	t.Shipped = slices.ContainsFunc(shipped, func(x Template) bool { return x.ID == t.ID })
	t.Edited = t.Shipped
	return t, err
}

func (b *Bots) hasTemplate(ctx context.Context, id string) error {
	list, err := b.Templates(ctx)
	if err == nil && !slices.ContainsFunc(list, func(t Template) bool { return t.ID == id }) {
		return ErrTemplate
	}
	return err
}

// DropTemplate deletes one the person wrote, or brings the first text back of one that comes with the app.
func (b *Bots) DropTemplate(ctx context.Context, id string) error {
	r, err := b.db.ExecContext(ctx, `DELETE FROM bot_template WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, err := r.RowsAffected(); err != nil || n == 0 {
		return ErrTemplate
	}
	return nil
}
