package translate

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"time"
)

// Item is a document in the list. State is queued, running, paused, interrupted, done, failed or cancelled.
type Item struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Size      int64     `json:"size"`
	Source    string    `json:"source"` // empty: found out from the text
	Target    string    `json:"target"`
	State     string    `json:"state"`
	Code      string    `json:"code"`
	Progress  float64   `json:"progress"`
	CreatedAt time.Time `json:"created_at"`
}

func newID() string { return rand.Text() }

// List returns the documents, newest first.
func (t *Translator) List(ctx context.Context) ([]Item, error) {
	rows, err := t.db.QueryContext(ctx, `SELECT id, state, options_json, input_refs_json, progress, coalesce(error_code, ''), created_at FROM run WHERE job_id = ? ORDER BY created_at DESC, id LIMIT 200`, Job)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Item{}
	for rows.Next() {
		var i Item
		var options, refs string
		var at int64
		if err := rows.Scan(&i.ID, &i.State, &options, &refs, &i.Progress, &i.Code, &at); err != nil {
			return nil, err
		}
		var o Options
		var in []input
		if json.Unmarshal([]byte(options), &o) != nil || json.Unmarshal([]byte(refs), &in) != nil || len(in) != 1 {
			continue
		}
		i.Name, i.Size, i.Source, i.Target, i.CreatedAt = in[0].Name, in[0].Size, o.Source, o.Target, time.Unix(at, 0)
		out = append(out, i)
	}
	return out, rows.Err()
}

// remove deletes a run, its files, and the stored translations that no other run uses.
func (t *Translator) remove(ctx context.Context, run string) error {
	var id string // from the database, never from the caller: it names the folder that goes
	err := t.db.QueryRowContext(ctx, `SELECT id FROM run WHERE id = ? AND job_id = ?`, run, Job).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNoRun
	}
	if err != nil {
		return err
	}
	root, err := t.store.Root()
	if err != nil {
		return err
	}
	defer root.Close()
	if err := root.RemoveAll("runs/" + id); err != nil { // the row goes last, so that a failure can be tried again
		return err
	}
	tx, err := t.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	for _, q := range []string{
		`DELETE FROM step_cache WHERE input_hash IN (SELECT input_hash FROM run_step WHERE run_id = ?1) AND input_hash NOT IN (SELECT input_hash FROM run_step WHERE run_id <> ?1)`,
		`DELETE FROM run_step WHERE run_id = ?1`,
		`DELETE FROM artifact WHERE run_id = ?1`,
		`DELETE FROM run WHERE id = ?1`,
	} {
		if _, err := tx.ExecContext(ctx, q, run); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// ArtifactPath returns where a finished file is.
func (t *Translator) ArtifactPath(ctx context.Context, artifact string) (string, error) {
	var rel string
	err := t.db.QueryRowContext(ctx, `SELECT a.path FROM artifact a JOIN run r ON r.id = a.run_id WHERE a.id = ? AND r.job_id = ?`, artifact, Job).Scan(&rel)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNoRun
	}
	return rel, err
}
