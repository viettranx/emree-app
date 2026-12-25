// Package knowledge keeps sets of documents and answers questions about them. The documents stay on this computer and are never changed.
package knowledge

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"localai/internal/parsers"
)

const (
	mostName    = 200    // letters
	mostAbout   = 1000   // letters
	mostSources = 500    // in one set
	mostPieces  = 20_000 // of one document
)

var (
	ErrName  = errors.New("a set needs a name that is not too long")
	ErrGone  = errors.New("this set or document is not there any more")
	ErrFull  = errors.New("the set has too many documents")
	ErrTwice = errors.New("this document is already in the set")
)

// Set is a number of documents about one thing.
type Set struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	About     string    `json:"about"`
	Sources   int       `json:"sources"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// Source is a document in a set.
type Source struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Size      int64     `json:"size"`
	Pieces    int       `json:"pieces"`
	Error     string    `json:"error"`     // the code of why it could not be read; empty when it could
	Reason    string    `json:"reason_vi"` // the same in words, filled in by who shows it
	CreatedAt time.Time `json:"created_at"`
}

// Reader reads files. A parsers.Worker does it in a process of its own.
type Reader interface {
	Plain(ctx context.Context, f parsers.Format, file []byte) (string, error)
}

// Library holds the sets.
type Library struct {
	db     *sql.DB
	reader Reader
}

func New(db *sql.DB, r Reader) *Library { return &Library{db, r} }

func checked(name, about string) (string, string, error) {
	name, about = strings.Join(strings.Fields(name), " "), strings.TrimSpace(about)
	if name == "" || utf8.RuneCountInString(name) > mostName || utf8.RuneCountInString(about) > mostAbout {
		return "", "", ErrName
	}
	return name, about, nil
}

func (l *Library) Create(ctx context.Context, name, about string) (Set, error) {
	name, about, err := checked(name, about)
	if err != nil {
		return Set{}, err
	}
	now := time.Now().Truncate(time.Second)
	s := Set{ID: rand.Text(), Name: name, About: about, CreatedAt: now, UpdatedAt: now}
	_, err = l.db.ExecContext(ctx, `INSERT INTO knowledge_set (id, name, about, created_at, updated_at) VALUES (?, ?, ?, ?, ?)`, s.ID, name, about, now.Unix(), now.Unix())
	return s, err
}

func (l *Library) Rename(ctx context.Context, id, name, about string) error {
	name, about, err := checked(name, about)
	if err != nil {
		return err
	}
	return one(l.db.ExecContext(ctx, `UPDATE knowledge_set SET name = ?, about = ?, updated_at = ? WHERE id = ?`, name, about, time.Now().Unix(), id))
}

// Delete forgets a set and what was read. The documents themselves stay where they are.
func (l *Library) Delete(ctx context.Context, id string) error {
	return one(l.db.ExecContext(ctx, `DELETE FROM knowledge_set WHERE id = ?`, id))
}

// List returns the sets, the one changed last first.
func (l *Library) List(ctx context.Context) ([]Set, error) {
	rows, err := l.db.QueryContext(ctx, `SELECT id, name, about, (SELECT count(*) FROM knowledge_source WHERE set_id = s.id), created_at, updated_at FROM knowledge_set s ORDER BY updated_at DESC, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Set{}
	for rows.Next() {
		var s Set
		var made, changed int64
		if err := rows.Scan(&s.ID, &s.Name, &s.About, &s.Sources, &made, &changed); err != nil {
			return nil, err
		}
		s.CreatedAt, s.UpdatedAt = time.Unix(made, 0), time.Unix(changed, 0)
		out = append(out, s)
	}
	return out, rows.Err()
}

// Sources returns the documents of a set, the newest first.
func (l *Library) Sources(ctx context.Context, set string) ([]Source, error) {
	rows, err := l.db.QueryContext(ctx, `SELECT id, name, size, (SELECT count(*) FROM knowledge_piece WHERE source_id = s.id), error_code, created_at FROM knowledge_source s WHERE set_id = ? ORDER BY created_at DESC, rowid DESC`, set)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Source{}
	for rows.Next() {
		var s Source
		var made int64
		if err := rows.Scan(&s.ID, &s.Name, &s.Size, &s.Pieces, &s.Error, &made); err != nil {
			return nil, err
		}
		s.CreatedAt = time.Unix(made, 0)
		out = append(out, s)
	}
	return out, rows.Err()
}

// Path returns where a document was when the person chose it.
func (l *Library) Path(ctx context.Context, source string) (string, error) {
	var p string
	err := l.db.QueryRowContext(ctx, `SELECT path FROM knowledge_source WHERE id = ?`, source).Scan(&p)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrGone
	}
	return p, err
}

// Drop takes a document out of its set.
func (l *Library) Drop(ctx context.Context, source string) error {
	tx, err := l.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := one(tx.ExecContext(ctx, `UPDATE knowledge_set SET updated_at = ? WHERE id = (SELECT set_id FROM knowledge_source WHERE id = ?)`, time.Now().Unix(), source)); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM knowledge_source WHERE id = ?`, source); err != nil {
		return err
	}
	return tx.Commit()
}

// Add reads a document into a set. One that cannot be read stays in the list with the reason, so that the person sees what is missing.
func (l *Library) Add(ctx context.Context, set, name, path string, file []byte) (Source, error) {
	sum := sha256.Sum256(file)
	s := Source{ID: rand.Text(), Name: name, Size: int64(len(file)), CreatedAt: time.Now().Truncate(time.Second)}
	var known, failed, count int
	err := l.db.QueryRowContext(ctx, `SELECT count(*), coalesce(sum(sum = ?1 AND error_code = ''), 0), coalesce(sum(sum = ?1 AND error_code <> ''), 0) FROM knowledge_source WHERE set_id = ?2`, hex.EncodeToString(sum[:]), set).Scan(&count, &known, &failed)
	switch {
	case err != nil:
		return s, err
	case known > 0:
		return s, ErrTwice
	case count-failed >= mostSources:
		return s, ErrFull
	}
	pieces, err := l.read(ctx, name, file)
	if ctx.Err() != nil {
		return s, ctx.Err()
	}
	if p := (*parsers.Error)(nil); errors.As(err, &p) {
		s.Error = p.Code
	} else if err != nil {
		return s, err
	}
	s.Pieces = len(pieces)
	tx, err := l.db.BeginTx(ctx, nil)
	if err != nil {
		return s, err
	}
	defer func() { _ = tx.Rollback() }()
	if err := one(tx.ExecContext(ctx, `UPDATE knowledge_set SET updated_at = ? WHERE id = ?`, s.CreatedAt.Unix(), set)); err != nil {
		return s, err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM knowledge_source WHERE set_id = ? AND sum = ?`, set, hex.EncodeToString(sum[:])); err != nil { // an earlier try that failed
		return s, err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO knowledge_source (id, set_id, name, path, size, sum, error_code, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		s.ID, set, name, path, s.Size, hex.EncodeToString(sum[:]), s.Error, s.CreatedAt.Unix()); err != nil {
		return s, err
	}
	for i, p := range pieces {
		r, err := tx.ExecContext(ctx, `INSERT INTO knowledge_piece (source_id, seq, place, text) VALUES (?, ?, ?, ?)`, s.ID, i, p.place, p.text)
		if err != nil {
			return s, err
		}
		id, err := r.LastInsertId()
		if err != nil {
			return s, err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO knowledge_words (rowid, words) VALUES (?, ?)`, id, parsers.Fold(name+"\n"+p.place+"\n"+p.text)); err != nil {
			return s, err
		}
	}
	return s, tx.Commit()
}

func (l *Library) read(ctx context.Context, name string, file []byte) ([]piece, error) {
	format, err := parsers.ReadableFormat(name)
	if err != nil {
		return nil, err
	}
	text, err := l.reader.Plain(ctx, format, file)
	if err != nil {
		return nil, err
	}
	pieces := cut(text)
	switch {
	case len(pieces) == 0:
		return nil, &parsers.Error{Code: parsers.CodeEmpty}
	case len(pieces) > mostPieces:
		return nil, &parsers.Error{Code: parsers.CodeBlocks}
	}
	return pieces, nil
}

func one(r sql.Result, err error) error {
	if err != nil {
		return err
	}
	if n, err := r.RowsAffected(); err != nil || n > 0 {
		return err
	}
	return ErrGone
}
