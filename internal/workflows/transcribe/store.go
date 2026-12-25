package transcribe

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"
	"unicode/utf8"
)

var (
	// ErrGone means there is no such transcript.
	ErrGone = errors.New("the transcript does not exist")
	// ErrState means that this cannot be done with the transcript now.
	ErrState = errors.New("the transcript is in another state")
	// ErrOption means an unknown language, or too many words.
	ErrOption = errors.New("an option is not allowed")
)

const (
	maxWords = 100
	maxWord  = 80
	maxLine  = 5000
)

// Item is a recording with how far it is.
type Item struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	State    string   `json:"state"`
	Code     string   `json:"code"` // why it failed
	Language string   `json:"language"`
	Words    []string `json:"words"`
	Model    string   `json:"model"`
	LengthMS int64    `json:"length_ms"`
	DoneMS   int64    `json:"done_ms"`
	Created  int64    `json:"created_at"`
	Lines    int      `json:"lines"`
	Doubts   int      `json:"doubts"` // lines that should be listened to again
}

// TextLine is a line as the page shows it.
type TextLine struct {
	Seq     int    `json:"seq"`
	StartMS int64  `json:"start_ms"`
	EndMS   int64  `json:"end_ms"`
	Text    string `json:"text"`
	Doubt   Doubt  `json:"doubt"`
	Edited  bool   `json:"edited"`
}

// Transcript is an Item with its text.
type Transcript struct {
	Item
	Text []TextLine `json:"text"`
}

const itemColumns = `SELECT id, name, state, error_code, language, words_json, model_id, length_ms, done_ms, created_at,
	(SELECT count(*) FROM transcript_line l WHERE l.transcript_id = transcript.id),
	(SELECT count(*) FROM transcript_line l WHERE l.transcript_id = transcript.id AND doubt <> '' AND edited IS NULL) FROM transcript`

func scanItem(row interface{ Scan(...any) error }) (it Item, err error) {
	var words string
	err = row.Scan(&it.ID, &it.Name, &it.State, &it.Code, &it.Language, &words, &it.Model, &it.LengthMS, &it.DoneMS, &it.Created, &it.Lines, &it.Doubts)
	if err != nil {
		return it, err
	}
	return it, json.Unmarshal([]byte(words), &it.Words)
}

// List returns all recordings that were started, the newest first.
func (d *Desk) List(ctx context.Context) ([]Item, error) {
	rows, err := d.o.Store.DB.QueryContext(ctx, itemColumns+` WHERE state <> 'ready' ORDER BY created_at DESC, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Item{}
	for rows.Next() {
		it, err := scanItem(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

// Get returns one recording with what is written down so far.
func (d *Desk) Get(ctx context.Context, id string) (Transcript, error) {
	it, err := d.item(ctx, id)
	if err != nil {
		return Transcript{}, err
	}
	out := Transcript{it, []TextLine{}}
	rows, err := d.o.Store.DB.QueryContext(ctx, `SELECT seq, start_ms, end_ms, coalesce(edited, heard), doubt, edited IS NOT NULL FROM transcript_line WHERE transcript_id = ? ORDER BY seq`, id)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var l TextLine
		if err := rows.Scan(&l.Seq, &l.StartMS, &l.EndMS, &l.Text, &l.Doubt, &l.Edited); err != nil {
			return out, err
		}
		if l.Edited {
			l.Doubt = ""
		}
		out.Text = append(out.Text, l)
	}
	return out, rows.Err()
}

// Said returns the text for Text and SRT, with the changes of the person.
func (t Transcript) Said() []Line {
	out := make([]Line, 0, len(t.Text))
	for _, l := range t.Text {
		if l.Text != "" {
			out = append(out, Line{Start: time.Duration(l.StartMS) * time.Millisecond, End: time.Duration(l.EndMS) * time.Millisecond, Text: l.Text})
		}
	}
	return out
}

func (d *Desk) item(ctx context.Context, id string) (Item, error) {
	it, err := scanItem(d.o.Store.DB.QueryRowContext(ctx, itemColumns+` WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return it, ErrGone
	}
	return it, err
}

// Edit replaces the words of one line of a finished recording. What the model heard is kept, and comes back when the text is the same again.
func (d *Desk) Edit(ctx context.Context, id string, seq int, text string) error {
	text = strings.Join(strings.Fields(strings.ToValidUTF8(text, "")), " ")
	if utf8.RuneCountInString(text) > maxLine {
		return ErrOption
	}
	res, err := d.o.Store.DB.ExecContext(ctx, `UPDATE transcript_line SET edited = nullif(?, heard)
		WHERE transcript_id = ? AND seq = ? AND EXISTS (SELECT 1 FROM transcript WHERE id = transcript_id AND state = 'done')`, text, id, seq)
	return one(res, err, ErrGone)
}

// keep stores new lines and how far the work is, together: after a crash nothing is missing and nothing comes twice.
func (d *Desk) keep(ctx context.Context, id string, p Progress) error {
	tx, err := d.o.Store.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, l := range p.Lines {
		if _, err := tx.ExecContext(ctx, `INSERT INTO transcript_line (transcript_id, seq, start_ms, end_ms, heard, doubt)
			VALUES (?1, (SELECT coalesce(max(seq), 0) + 1 FROM transcript_line WHERE transcript_id = ?1), ?2, ?3, ?4, ?5)`,
			id, l.Start.Milliseconds(), l.End.Milliseconds(), l.Text, string(l.Doubt)); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE transcript SET done_ms = ? WHERE id = ?`, p.Done.Milliseconds(), id); err != nil {
		return err
	}
	return tx.Commit()
}

// move changes the state of a recording that is in one of the given states.
func (d *Desk) move(ctx context.Context, id, to, code string, from ...string) error {
	args := []any{to, code, id}
	for _, s := range from {
		args = append(args, s)
	}
	res, err := d.o.Store.DB.ExecContext(ctx, `UPDATE transcript SET state = ?, error_code = ? WHERE id = ? AND state IN (?`+strings.Repeat(", ?", len(from)-1)+`)`, args...)
	return one(res, err, ErrState)
}

func one(res sql.Result, err, none error) error {
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n != 1 {
		return errors.Join(none, err)
	}
	return nil
}
