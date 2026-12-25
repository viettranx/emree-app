package flow

import (
	"context"
	"database/sql"
	"encoding/json"
)

// Keep stores a finished part of a long piece of work, also when the person pressed stop in the last moment.
// A later call for the same input finds it with Kept: after a failed try, after Resume, or in another run. It goes away with the result.
func (c *Call) Keep(ctx context.Context, part any) error {
	if c.desk == nil || c.desk.hash == "" {
		return nil
	}
	raw, err := json.Marshal(part)
	if err != nil {
		return err
	}
	ctx, d := context.WithoutCancel(ctx), c.desk
	return d.r.tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `INSERT INTO node_work (input_hash, try, run_id) VALUES (?, ?, ?) ON CONFLICT DO UPDATE SET run_id = excluded.run_id`, d.hash, c.Try, d.run); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO node_part (input_hash, try, seq, part_json) SELECT ?1, ?2, coalesce(max(seq), 0) + 1, ?3 FROM node_part WHERE input_hash = ?1 AND try = ?2`, d.hash, c.Try, string(raw))
		return err
	})
}

// Kept returns the parts that Keep stored, in their order.
func (c *Call) Kept(ctx context.Context) ([]json.RawMessage, error) {
	if c.desk == nil || c.desk.hash == "" {
		return nil, nil
	}
	rows, err := c.desk.r.db.QueryContext(ctx, `SELECT part_json FROM node_part WHERE input_hash = ? AND try = ? ORDER BY seq`, c.desk.hash, c.Try)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []json.RawMessage
	for rows.Next() {
		var raw string
		if err := rows.Scan(&raw); err != nil {
			return nil, err
		}
		out = append(out, json.RawMessage(raw))
	}
	return out, rows.Err()
}

// DropKept forgets the parts, when nothing good can come of them.
func (c *Call) DropKept(ctx context.Context) error {
	if c.desk == nil || c.desk.hash == "" {
		return nil
	}
	_, err := c.desk.r.db.ExecContext(context.WithoutCancel(ctx), `DELETE FROM node_work WHERE input_hash = ? AND try = ?`, c.desk.hash, c.Try)
	return err
}
