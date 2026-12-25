// Package bots keeps the assistants a person can talk to: who each one is, how it behaves and which model it uses.
// What a person writes here only shapes the answers. It never gives a right, because rights are not read from text.
package bots

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"localai/internal/lang"
)

// BuiltIn is the assistant that comes with the app. It can be changed and reset, but not deleted.
const BuiltIn = "assistant"

// The longest texts, in letters. Small models lose the task when the instructions are longer.
const (
	MaxName  = 40
	MaxAbout = 300
	MaxCall  = 20
	MaxSoul  = 1500

	maxFolders = 100
)

var (
	ErrNoBot    = errors.New("no such assistant")
	ErrBuiltIn  = errors.New("the assistant of the app cannot be deleted")
	ErrNoName   = errors.New("the name is empty")
	ErrTooLong  = errors.New("a text is too long")
	ErrFile     = errors.New("this is not a file of an assistant")
	ErrTemplate = errors.New("no such template")
)

// Character is what an assistant and a template have in common.
type Character struct {
	Name      string `json:"name"`
	Avatar    string `json:"avatar"` // name of a picture that comes with the app, without its ending
	About     string `json:"about"`
	CallsSelf string `json:"calls_self"` // empty: it follows the way the person speaks
	CallsYou  string `json:"calls_you"`
	Soul      string `json:"soul"`
}

// Bot is one assistant.
type Bot struct {
	ID string `json:"id"` // empty for one that is not saved yet
	Character
	Template string `json:"template"` // where the text came from; empty when the person began with nothing
	Model    string `json:"model"`    // empty: the model of the chat
	Chats    int    `json:"chats"`    // conversations with it
	Access   Access `json:"access"`
	// Folders are the ids of the allowed folders it may use. Empty: all of them.
	Folders []string `json:"folders"`
}

// Access is what an assistant may do in the folders the person allowed.
type Access string

const (
	None  Access = "none"
	Read  Access = "read"
	Write Access = "write" // each change is still confirmed by the person
)

// Bots is safe for use from several goroutines.
type Bots struct{ db *sql.DB }

func builtIn() Bot {
	return Bot{ID: BuiltIn, Access: Write, Character: Character{Name: "Trợ lý", Avatar: "assistant", About: "Giúp việc chung"}}
}

// New opens the assistants and makes sure that the one of the app exists.
func New(ctx context.Context, db *sql.DB) (*Bots, error) {
	b := &Bots{db}
	if _, err := b.Get(ctx, BuiltIn); !errors.Is(err, ErrNoBot) {
		return b, err
	}
	return b, b.put(ctx, builtIn())
}

const columns = `id, name, avatar, about, calls_self, calls_you, soul, template_id, model_id, access, folders_json, (SELECT count(*) FROM chat_session WHERE bot_id = bot.id)`

func read(scan func(...any) error) (b Bot, err error) {
	var folders string
	if err = scan(&b.ID, &b.Name, &b.Avatar, &b.About, &b.CallsSelf, &b.CallsYou, &b.Soul, &b.Template, &b.Model, &b.Access, &folders, &b.Chats); err != nil {
		return b, err
	}
	if b.ID == BuiltIn { // while its first texts stand, it speaks the language of the app
		first := builtIn()
		for now, was := range map[*string]string{&b.Name: first.Name, &b.About: first.About} {
			if lang.Same(*now, was) {
				*now = lang.T(was)
			}
		}
	}
	return b, json.Unmarshal([]byte(folders), &b.Folders)
}

// List returns the assistant of the app first, then the others in the order they were made.
func (b *Bots) List(ctx context.Context) ([]Bot, error) {
	rows, err := b.db.QueryContext(ctx, `SELECT `+columns+` FROM bot ORDER BY id != ?, created_at, id`, BuiltIn)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Bot{}
	for rows.Next() {
		one, err := read(rows.Scan)
		if err != nil {
			return nil, err
		}
		out = append(out, one)
	}
	return out, rows.Err()
}

func (b *Bots) Get(ctx context.Context, id string) (Bot, error) {
	one, err := read(b.db.QueryRowContext(ctx, `SELECT `+columns+` FROM bot WHERE id = ?`, id).Scan)
	if errors.Is(err, sql.ErrNoRows) {
		return Bot{}, ErrNoBot
	}
	return one, err
}

// Save stores a new assistant, or changes an existing one, and returns it as it is stored.
func (b *Bots) Save(ctx context.Context, one Bot) (Bot, error) {
	c, err := one.Character.clean()
	if err != nil {
		return Bot{}, err
	}
	one.Character = c
	if one.Access != Read && one.Access != Write {
		one.Access = None
	}
	if len(one.Folders) > maxFolders {
		return Bot{}, ErrTooLong
	}
	if one.ID == "" {
		one.ID = uuid.NewString()
	} else if _, err := b.Get(ctx, one.ID); err != nil {
		return Bot{}, err
	}
	if err := b.put(ctx, one); err != nil {
		return Bot{}, err
	}
	return b.Get(ctx, one.ID)
}

func (b *Bots) put(ctx context.Context, one Bot) error {
	now := time.Now().UnixMilli()
	folders, err := json.Marshal(append([]string{}, one.Folders...))
	if err != nil {
		return err
	}
	_, err = b.db.ExecContext(ctx, `INSERT INTO bot (id, name, avatar, about, calls_self, calls_you, soul, template_id, model_id, access, folders_json, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (id) DO UPDATE SET name = excluded.name, avatar = excluded.avatar, about = excluded.about, calls_self = excluded.calls_self,
			calls_you = excluded.calls_you, soul = excluded.soul, template_id = excluded.template_id, model_id = excluded.model_id,
			access = excluded.access, folders_json = excluded.folders_json, updated_at = excluded.updated_at`,
		one.ID, one.Name, one.Avatar, one.About, one.CallsSelf, one.CallsYou, one.Soul, one.Template, one.Model, one.Access, string(folders), now, now)
	return err
}

// Copy makes a second assistant like an existing one.
func (b *Bots) Copy(ctx context.Context, id string) (Bot, error) {
	one, err := b.Get(ctx, id)
	if err != nil {
		return Bot{}, err
	}
	mark := lang.T(" (bản sao)")
	name := []rune(one.Name)
	one.ID, one.Name = "", string(name[:min(len(name), MaxName-utf8.RuneCountInString(mark))])+mark
	return b.Save(ctx, one)
}

// Reset gives the assistant of the app its first text back.
func (b *Bots) Reset(ctx context.Context) (Bot, error) { return b.Save(ctx, builtIn()) }

// Delete removes an assistant. Its conversations go to the assistant of the app when keepChats is true, and are deleted otherwise.
func (b *Bots) Delete(ctx context.Context, id string, keepChats bool) error {
	if id == BuiltIn {
		return ErrBuiltIn
	}
	tx, err := b.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if keepChats {
		_, err = tx.ExecContext(ctx, `UPDATE chat_session SET bot_id = ? WHERE bot_id = ?`, BuiltIn, id)
	} else {
		_, err = tx.ExecContext(ctx, `DELETE FROM chat_session WHERE bot_id = ?`, id)
	}
	if err != nil {
		return err
	}
	r, err := tx.ExecContext(ctx, `DELETE FROM bot WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, err := r.RowsAffected(); err != nil || n == 0 {
		return errors.Join(ErrNoBot, err)
	}
	return tx.Commit()
}

var picture = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// clean checks what a person or a file gave.
func (c Character) clean() (Character, error) {
	line := func(s string) string { return strings.Join(strings.Fields(s), " ") }
	c.Name, c.About, c.CallsSelf, c.CallsYou = line(c.Name), line(c.About), line(c.CallsSelf), line(c.CallsYou)
	c.Soul = strings.TrimSpace(strings.ReplaceAll(c.Soul, "\r\n", "\n"))
	if c.Name == "" {
		return c, ErrNoName
	}
	for text, most := range map[*string]int{&c.Name: MaxName, &c.About: MaxAbout, &c.CallsSelf: MaxCall, &c.CallsYou: MaxCall, &c.Soul: MaxSoul} {
		if !utf8.ValidString(*text) || utf8.RuneCountInString(*text) > most {
			return c, ErrTooLong
		}
	}
	if len(c.Avatar) > 40 || !picture.MatchString(c.Avatar) {
		c.Avatar = builtIn().Avatar
	}
	return c, nil
}
