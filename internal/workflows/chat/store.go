package chat

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"

	"localai/internal/agent"
)

// Session is one conversation in the list.
type Session struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	Bot       string    `json:"bot"` // the assistant it is with
	UpdatedAt time.Time `json:"updated_at"`
}

// State of a message.
type State string

const (
	Writing State = "writing"
	Done    State = "done"
	Stopped State = "stopped" // by the person, or because the app closed
	Cut     State = "cut"     // the longest allowed answer was reached
	Failed  State = "failed"
)

// Message is one entry of a conversation. Code says why a failed one failed, or that a finished one ran out of steps.
type Message struct {
	Seq      int    `json:"seq"`
	Role     string `json:"role"`
	State    State  `json:"state"`
	Text     string `json:"text"`
	Thinking string `json:"thinking"`
	Code     string `json:"code"`
	Model    string `json:"model"`
	Files    []File `json:"files"`
	// Steps are what was done with tools before the text.
	Steps []agent.Step `json:"steps"`
	// Doubts are the figures and days of the text that stand in nothing the model was given. That does not make them wrong: it may have worked them out.
	Doubts []string `json:"doubts"`
	// Sources are the web pages that were read for the answer. The text refers to them as [1].
	Sources  []agent.Source `json:"sources"`
	SeenFrom int            `json:"seen_from"` // the bot no longer saw messages before this one
	// What the answer took. 0 means unknown.
	TokensIn  int       `json:"tokens_in"`
	TokensOut int       `json:"tokens_out"`
	Speed     float64   `json:"tokens_per_s"`
	CreatedAt time.Time `json:"created_at"`
}

const (
	nameLength  = 32 // what the list beside the chat shows on one line
	titleLength = 60 // for a title the person typed
)

// titleOf shortens a text at a word.
func titleOf(text string, length int) string {
	r := []rune(strings.Join(strings.Fields(text), " "))
	if len(r) <= length {
		return string(r)
	}
	short := r[:length-1] // the last place is for the dots
	if r[length-1] != ' ' {
		for i := len(short) - 1; i > length/2; i-- {
			if short[i] == ' ' {
				short = short[:i]
				break
			}
		}
	}
	return strings.TrimRight(string(short), " ,.;:-") + "…"
}

// Sessions returns the newest conversations first.
func (c *Chat) Sessions(ctx context.Context) ([]Session, error) {
	rows, err := c.db.QueryContext(ctx, `SELECT id, title, bot_id, updated_at FROM chat_session ORDER BY updated_at DESC, id LIMIT 500`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Session{}
	for rows.Next() {
		var s Session
		var at int64
		if err := rows.Scan(&s.ID, &s.Title, &s.Bot, &at); err != nil {
			return nil, err
		}
		s.UpdatedAt = time.UnixMilli(at)
		out = append(out, s)
	}
	return out, rows.Err()
}

// Messages returns a whole conversation. An answer that is being written has only its steps so far.
func (c *Chat) Messages(ctx context.Context, session string) ([]Message, error) {
	c.mu.Lock()
	unsaved, lost := c.unsaved[session]
	live, steps := 0, []agent.Step{}
	if c.live != nil && c.live.Session == session {
		live, steps = c.live.Seq, append(steps, c.live.steps...)
	}
	c.mu.Unlock()
	list, err := c.messages(ctx, session, unsaved, lost)
	for i := range list {
		if list[i].Seq == live && list[i].State == Writing {
			list[i].Steps = steps
		}
	}
	return list, err
}

// messages puts an answer that is only in memory in its place, when lost is true.
func (c *Chat) messages(ctx context.Context, session string, unsaved Message, lost bool) ([]Message, error) {
	if err := c.exists(ctx, session); err != nil {
		return nil, err
	}
	rows, err := c.db.QueryContext(ctx, `SELECT seq, role, state, text, thinking, error_code, model_id, seen_from, tokens_in, tokens_out, tokens_per_s, steps_json, doubts_json, sources_json, created_at FROM message WHERE session_id = ? ORDER BY seq`, session)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Message{}
	for rows.Next() {
		var m Message
		var steps, doubts, sources string
		var at int64
		if err := rows.Scan(&m.Seq, &m.Role, &m.State, &m.Text, &m.Thinking, &m.Code, &m.Model, &m.SeenFrom, &m.TokensIn, &m.TokensOut, &m.Speed, &steps, &doubts, &sources, &at); err != nil {
			return nil, err
		}
		if err := errors.Join(json.Unmarshal([]byte(steps), &m.Steps), json.Unmarshal([]byte(doubts), &m.Doubts), json.Unmarshal([]byte(sources), &m.Sources)); err != nil {
			return nil, err
		}
		for i := range m.Steps {
			if m.Steps[i].Sites == nil { // stored before there were any
				m.Steps[i].Sites = []agent.Site{}
			}
		}
		m.CreatedAt = time.UnixMilli(at)
		if m.State == Writing {
			m.Text, m.Thinking, m.Steps, m.Doubts, m.Sources = "", "", []agent.Step{}, []string{}, []agent.Source{} // the page has the new text from the events; what is stored may be the earlier answer
		}
		if lost && unsaved.Seq == m.Seq && m.State == Writing {
			unsaved.Role, unsaved.CreatedAt = m.Role, m.CreatedAt
			m = unsaved
		}
		out = append(out, m)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close() // before the next question to the database
	return out, c.attach(ctx, session, out, false)
}

func (c *Chat) botOf(ctx context.Context, session string) (bot string, err error) {
	err = c.db.QueryRowContext(ctx, `SELECT bot_id FROM chat_session WHERE id = ?`, session).Scan(&bot)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNoSession
	}
	return bot, err
}

func (c *Chat) exists(ctx context.Context, session string) error {
	var one int
	err := c.db.QueryRowContext(ctx, `SELECT 1 FROM chat_session WHERE id = ?`, session).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNoSession
	}
	return err
}

// Rename gives a conversation another title.
func (c *Chat) Rename(ctx context.Context, session, title string) error {
	title = titleOf(title, titleLength)
	if title == "" {
		return ErrEmpty
	}
	return one(c.db.ExecContext(ctx, `UPDATE chat_session SET title = ? WHERE id = ?`, title, session))
}

// Delete removes a conversation for good. An answer that is being written in it is stopped first.
func (c *Chat) Delete(ctx context.Context, session string) error {
	c.Stop(session)
	c.mu.Lock()
	delete(c.unsaved, session)
	c.mu.Unlock()
	return one(c.db.ExecContext(ctx, `DELETE FROM chat_session WHERE id = ?`, session))
}

func one(r sql.Result, err error) error {
	if err != nil {
		return err
	}
	if n, err := r.RowsAffected(); err != nil || n == 0 {
		return errors.Join(ErrNoSession, err)
	}
	return nil
}

// begin stores the person's message and an empty answer. An empty session id starts a new conversation.
func (c *Chat) begin(ctx context.Context, session, bot, text string, web bool, list []File) (string, int, error) {
	tx, err := c.db.BeginTx(ctx, nil)
	if err != nil {
		return "", 0, err
	}
	defer tx.Rollback()
	now := time.Now().UnixMilli()
	if session == "" {
		session = uuid.NewString()
		if _, err := tx.ExecContext(ctx, `INSERT INTO chat_session (id, title, bot_id, created_at, updated_at) VALUES (?, ?, ?, ?, ?)`, session, titleOf(readable(text, list), nameLength), bot, now, now); err != nil {
			return "", 0, err
		}
	} else if err := one(tx.ExecContext(ctx, `UPDATE chat_session SET updated_at = ? WHERE id = ?`, now, session)); err != nil {
		return "", 0, err
	}
	if err := setGlobe(ctx, tx, session, web); err != nil {
		return "", 0, err
	}
	var last int
	if err := tx.QueryRowContext(ctx, `SELECT coalesce(max(seq), 0) FROM message WHERE session_id = ?`, session).Scan(&last); err != nil {
		return "", 0, err
	}
	const add = `INSERT INTO message (session_id, seq, role, state, text, created_at) VALUES (?, ?, ?, ?, ?, ?)`
	if _, err := tx.ExecContext(ctx, add, session, last+1, "user", Done, text, now); err != nil {
		return "", 0, err
	}
	for i, f := range list {
		if _, err := tx.ExecContext(ctx, `INSERT INTO message_file (session_id, seq, n, name, path, size, text, picture) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, session, last+1, i, f.Name, f.Path, f.Size, f.Text, f.Picture); err != nil {
			return "", 0, err
		}
	}
	if _, err := tx.ExecContext(ctx, add, session, last+2, "assistant", Writing, "", now); err != nil {
		return "", 0, err
	}
	return session, last + 2, tx.Commit()
}

// again marks the last answer as being written and returns it. Its text stays in the database, so that a crash does not cost it.
// onward is for an answer that ended too early. c.mu is held.
func (c *Chat) again(ctx context.Context, session string, onward bool) (Message, error) {
	unsaved, lost := c.unsaved[session]
	list, err := c.messages(ctx, session, unsaved, lost)
	if err != nil {
		return Message{}, err
	}
	if len(list) == 0 || list[len(list)-1].Role != "assistant" {
		return Message{}, ErrNoSession
	}
	m := list[len(list)-1]
	if onward && (m.State != Cut && m.State != Stopped || strings.TrimSpace(m.Text) == "") {
		return Message{}, ErrNoSession
	}
	if m.Code == "not_saved" {
		m.Code = ""
	}
	_, err = c.db.ExecContext(ctx, `UPDATE message SET state = ? WHERE session_id = ? AND seq = ?`, Writing, session, m.Seq)
	return m, err
}

func (c *Chat) save(session string, m Message) error {
	// Not tied to the answer's context: a stopped answer is kept too.
	steps, err := json.Marshal(append([]agent.Step{}, m.Steps...))
	if err != nil {
		return err
	}
	doubts, err := json.Marshal(append([]string{}, m.Doubts...))
	if err != nil {
		return err
	}
	sources, err := json.Marshal(append([]agent.Source{}, m.Sources...))
	if err != nil {
		return err
	}
	_, err = c.db.Exec(`UPDATE message SET state = ?, text = ?, thinking = ?, error_code = ?, model_id = ?, seen_from = ?, tokens_in = ?, tokens_out = ?, tokens_per_s = ?, steps_json = ?, doubts_json = ?, sources_json = ? WHERE session_id = ? AND seq = ?`,
		m.State, m.Text, m.Thinking, m.Code, m.Model, m.SeenFrom, m.TokensIn, m.TokensOut, m.Speed, string(steps), string(doubts), string(sources), session, m.Seq)
	return err
}
