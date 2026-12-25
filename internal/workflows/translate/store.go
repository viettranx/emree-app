package translate

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path"
	"strings"
	"time"

	"localai/internal/parsers"
)

// step is a segment that this run has finished before.
type step struct {
	hash, state, codes string
}

func (t *Translator) steps(ctx context.Context, run string) (map[int]step, error) {
	rows, err := t.db.QueryContext(ctx, `SELECT seq, input_hash, state, error_code FROM run_step WHERE run_id = ?`, run)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int]step{}
	for rows.Next() {
		var seq int
		var s step
		if err := rows.Scan(&seq, &s.hash, &s.state, &s.codes); err != nil {
			return nil, err
		}
		out[seq] = s
	}
	return out, rows.Err()
}

// cached returns a stored translation. One that does not fit the paragraph any more counts as missing.
func (t *Translator) cached(ctx context.Context, hash string) (outcome, bool, error) {
	var raw string
	var o outcome
	err := t.db.QueryRowContext(ctx, `SELECT output_json, plain FROM step_cache WHERE input_hash = ?`, hash).Scan(&raw, &o.Plain)
	if errors.Is(err, sql.ErrNoRows) {
		return outcome{}, false, nil
	}
	if err != nil {
		return outcome{}, false, err
	}
	if json.Unmarshal([]byte(raw), &o.Pieces) != nil || len(o.Pieces) == 0 {
		return outcome{}, false, nil
	}
	return o, true, nil
}

func remember(ctx context.Context, tx *sql.Tx, hash, model string, o outcome) error {
	raw, err := json.Marshal(o.Pieces)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO step_cache (input_hash, output_json, plain, model_id, created_at) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (input_hash) DO UPDATE SET output_json = excluded.output_json, plain = excluded.plain, created_at = excluded.created_at`, hash, string(raw), o.Plain, model, time.Now().Unix())
	return err
}

// finishStep stores a result, its step and the progress together, so that a crash never leaves one without the others.
func (t *Translator) finishStep(ctx context.Context, run string, seq int, hash, model string, o outcome, fromCache bool, took time.Duration, progress float64) error {
	tx, err := t.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	state := "done"
	if o.Failed {
		state = "failed"
	} else if !fromCache {
		if err := remember(ctx, tx, hash, model, o); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO run_step (run_id, seq, kind, input_hash, state, attempts, model_id, duration_ms, error_code) VALUES (?, ?, 'translate', ?, ?, ?, ?, ?, ?)
		ON CONFLICT (run_id, seq) DO UPDATE SET input_hash = excluded.input_hash, state = excluded.state, attempts = excluded.attempts, model_id = excluded.model_id, duration_ms = excluded.duration_ms, error_code = excluded.error_code`,
		run, seq, hash, state, o.attempts, model, took.Milliseconds(), strings.Join(o.Codes, ",")); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE run SET progress = ? WHERE id = ?`, progress, run); err != nil {
		return err
	}
	return tx.Commit()
}

// readOwn reads a file of the data folder.
func (t *Translator) readOwn(rel string, most int64) ([]byte, error) {
	root, err := t.store.Root()
	if err != nil {
		return nil, err
	}
	defer root.Close()
	f, err := root.Open(rel)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, most+1))
	if err == nil && int64(len(b)) > most {
		err = &parsers.Error{Code: parsers.CodeTooBig, Value: most}
	}
	return b, err
}

// writeOwn writes a file of the data folder under another name first, so that a crash never leaves half a file.
func (t *Translator) writeOwn(rel string, b []byte) error {
	root, err := t.store.Root()
	if err != nil {
		return err
	}
	defer root.Close()
	if err := root.MkdirAll(path.Dir(rel), 0o700); err != nil {
		return err
	}
	tmp := rel + ".tmp"
	f, err := root.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, err = io.Copy(f, bytes.NewReader(b))
	if err == nil {
		err = f.Sync()
	}
	if err = errors.Join(err, f.Close()); err == nil {
		err = root.Rename(tmp, rel)
	}
	if err != nil {
		_ = root.Remove(tmp)
	}
	return err
}
