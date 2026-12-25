package flow

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"path"
	"strconv"
	"sync"
	"time"
)

const (
	inlineBytes  = 64 << 10  // a larger result is a file
	maxTotal     = 64 << 20  // the outputs of all calls of a node
	maxRun       = 256 << 20 // the outputs of all nodes of a run
	defaultBytes = 2 << 30
	filesDir     = "flows"
)

// MaxResult is the most bytes one call of a node may give.
const MaxResult = 16 << 20

// MaxItems is the most things in one list.
const MaxItems = 1000

type outputs map[string]Value

// results is the memory of what nodes gave for an input, shared by all workflows and runs.
type results struct {
	library
	reg  *Registry
	most func() int64
	mu   sync.Mutex // a file must not be removed while a row that names it is being written
	// Files that no row names yet: those that a call is making, and those that the person chose for a run to come.
	held   map[string]int
	picked map[string]bool
}

// pack brings outputs into the two columns they are stored in: a file, or the JSON itself. r.mu is held.
func (r *results) pack(out outputs) (file, inline any, size int64, err error) {
	b, err := json.Marshal(out)
	if err != nil {
		return nil, nil, 0, err
	}
	size = int64(len(b))
	names := out.refs()
	for _, f := range names {
		size += f.Size
	}
	if len(b) <= inlineBytes || len(names) > 0 { // which files are still needed is looked up in the rows
		return nil, string(b), size, nil
	}
	sum := sha256.Sum256(b)
	name := hex.EncodeToString(sum[:])
	return name, nil, size, r.store.WriteFile(filePath(name), b)
}

func filePath(name string) string { return path.Join(filesDir, name[:2], name) }

// unpack reads them back. A file that is missing or damaged counts as no result.
func (r *results) unpack(file, inline sql.NullString) (outputs, bool, error) {
	b := []byte(inline.String)
	if file.Valid {
		var err error
		if b, err = r.store.ReadFile(filePath(file.String), 2*maxTotal); errors.Is(err, fs.ErrNotExist) {
			return nil, false, nil
		} else if err != nil {
			return nil, false, err
		}
		if sum := sha256.Sum256(b); hex.EncodeToString(sum[:]) != file.String {
			return nil, false, nil
		}
	}
	var out outputs
	if json.Unmarshal(b, &out) != nil {
		return nil, false, nil
	}
	ok, err := r.present(out.refs()...)
	return out, ok, err
}

// load returns a result; try 0 is the newest one for the input.
func (r *results) load(ctx context.Context, hash string, try int) (outputs, int, error) {
	var file, inline sql.NullString
	err := r.db.QueryRowContext(ctx, `SELECT try, file, outputs_json FROM node_result WHERE input_hash = ?1 AND (?2 = 0 OR try = ?2) ORDER BY try DESC LIMIT 1`, hash, try).Scan(&try, &file, &inline)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, 0, nil
	}
	if err != nil {
		return nil, 0, err
	}
	out, ok, err := r.unpack(file, inline)
	if err != nil || !ok {
		return nil, 0, err
	}
	_, err = r.db.ExecContext(ctx, `UPDATE node_result SET last_used_at = ? WHERE input_hash = ? AND try = ?`, time.Now().UnixMilli(), hash, try)
	return out, try, err
}

// next is the number that a new result for an input gets.
func (r *results) next(ctx context.Context, hash string) (try int, err error) {
	err = r.db.QueryRowContext(ctx, `SELECT coalesce(max(try), 0) + 1 FROM node_result WHERE input_hash = ?`, hash).Scan(&try)
	return try, err
}

// put stores a new result together with what a run knows about it, so that a crash never leaves one without the other.
func (r *results) put(ctx context.Context, hash string, try int, kept bool, out outputs, also func(*sql.Tx) error) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	file, inline, size, err := r.pack(out)
	if err != nil {
		return err
	}
	now := time.Now().UnixMilli()
	return r.tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `INSERT INTO node_result (input_hash, try, kept, bytes, created_at, last_used_at, file, outputs_json) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, hash, try, kept, size, now, now, file, inline); err != nil {
			return err
		}
		for _, f := range out.refs() {
			if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO result_file (file, input_hash, try) VALUES (?, ?, ?)`, f.ID, hash, try); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM node_work WHERE input_hash = ?`, hash); err != nil { // its parts are in the result now
			return err
		}
		return also(tx)
	})
}

// unfinished are the states of runs that still need what they have.
const unfinished = `'queued', 'running', 'paused', 'interrupted', 'waiting_confirm'`

// makeRoom removes the results that were not used for the longest time until the rest is small enough.
// One very large thing, such as the copy of a video, goes first, or it would push out everything else.
// Decisions of the person stay, and what an unfinished run needs, and what each workflow showed last.
func (r *results) makeRoom(ctx context.Context) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	var total int64
	if err := r.db.QueryRowContext(ctx, `SELECT coalesce(sum(bytes), 0) FROM node_result`).Scan(&total); err != nil {
		return err
	}
	over := total - r.most()
	if over <= 0 {
		return nil
	}
	shown, err := r.shown(ctx)
	if err != nil {
		return err
	}
	// Each row counts what goes before it; a row goes when that is still not enough.
	return r.drop(ctx, `DELETE FROM node_result WHERE rowid IN (SELECT id FROM (
		SELECT n.rowid AS id, n.bytes, sum(n.bytes) OVER (ORDER BY n.bytes > ?3 DESC, n.last_used_at, n.rowid) AS upto FROM node_result n
		WHERE n.kept = 0 AND n.input_hash || '/' || n.try NOT IN (SELECT value FROM json_each(?1)) AND NOT EXISTS (SELECT 1 FROM run_item i JOIN run ON run.id = i.run_id
			WHERE i.input_hash = n.input_hash AND i.try = n.try AND run.state IN (`+unfinished+`))
	) WHERE upto - bytes < ?2)`, string(must(shown)), over, r.most()/4)
}

// shown returns the results that the nodes at the end of each workflow gave in its newest finished run, as "hash/try".
func (r *results) shown(ctx context.Context) ([]string, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT id, workflow_id, workflow_rev FROM (
		SELECT id, workflow_id, workflow_rev, row_number() OVER (PARTITION BY workflow_id ORDER BY created_at DESC, rowid DESC) AS place FROM run
		WHERE job_id = '`+Job+`' AND state = 'done' AND coalesce(options_json ->> '$.until', '') = '') WHERE place = 1`)
	if err != nil {
		return nil, err
	}
	var last []RunInfo
	for rows.Next() {
		var i RunInfo
		if err := rows.Scan(&i.ID, &i.Workflow, &i.Rev); err != nil {
			return nil, errors.Join(err, rows.Close())
		}
		last = append(last, i)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out := []string{}
	for _, i := range last {
		w, err := r.Get(ctx, i.Workflow, i.Rev)
		if err != nil {
			return nil, err
		}
		items, err := r.items(ctx, i.ID)
		if err != nil {
			return nil, err
		}
		ends := map[string]bool{}
		for _, n := range w.Nodes {
			name, _ := n.kindOf()
			d := r.reg.byType[name]
			ends[n.ID] = d != nil && d.Can.Result
		}
		for at, x := range items {
			if ends[at.node] && x.state == "done" {
				out = append(out, x.hash+"/"+strconv.Itoa(x.try))
			}
		}
	}
	return out, nil
}

// drop runs statements that remove rows, all with the same arguments, and then the files that no row names any more. r.mu is held.
func (r *results) drop(ctx context.Context, statement string, args ...any) error {
	var gone []string
	err := r.tx(ctx, func(tx *sql.Tx) error {
		rows, err := tx.QueryContext(ctx, statement+` RETURNING file, outputs_json`, args...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var file, inline sql.NullString
			if err := rows.Scan(&file, &inline); err != nil {
				return err
			}
			gone = append(gone, idsIn(inline.String)...)
			if file.Valid {
				gone = append(gone, file.String)
			}
		}
		return rows.Err()
	})
	if err != nil {
		return err
	}
	return r.unlink(ctx, gone)
}

func (r *results) unlink(ctx context.Context, names []string) error {
	if len(names) == 0 {
		return nil
	}
	root, err := r.store.Root()
	if err != nil {
		return err
	}
	defer root.Close()
	named, err := r.named(ctx)
	if err != nil {
		return err
	}
	for _, name := range dedupe(names) {
		if named[name] || r.held[name] > 0 || r.picked[name] {
			continue
		}
		var used int
		if err := r.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM result_file WHERE file = ?1) + EXISTS (SELECT 1 FROM node_result WHERE file = ?1) + EXISTS (SELECT 1 FROM node_pin WHERE file = ?1)`, name).Scan(&used); err != nil {
			return err
		}
		if used > 0 {
			continue
		}
		if err := root.Remove(filePath(name)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	return nil
}

// sweep removes files that a crash left without a row, and those of removed pins.
func (r *results) sweep(ctx context.Context) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	root, err := r.store.Root()
	if err != nil {
		return err
	}
	defer root.Close()
	var names []string
	err = fs.WalkDir(root.FS(), filesDir, func(p string, d fs.DirEntry, err error) error {
		switch {
		case err != nil || d.IsDir():
			return err
		case path.Ext(p) == ".tmp":
			return root.Remove(p)
		case len(d.Name()) == 2*sha256.Size:
			names = append(names, d.Name())
		}
		return nil
	})
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	return r.unlink(ctx, names)
}

// pins returns the stored outputs of the pinned nodes of a workflow.
func (r *results) pins(ctx context.Context, workflow string) (map[string]outputs, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT node_id, file, outputs_json FROM node_pin WHERE workflow_id = ?`, workflow)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]outputs{}
	for rows.Next() {
		var node string
		var file, inline sql.NullString
		if err := rows.Scan(&node, &file, &inline); err != nil {
			return nil, err
		}
		v, ok, err := r.unpack(file, inline)
		if err != nil {
			return nil, err
		}
		if ok { // a damaged pin only means that the node runs again
			out[node] = v
		}
	}
	return out, rows.Err()
}

func (r *results) pin(ctx context.Context, workflow string, n Node, out outputs) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	file, inline, _, err := r.pack(out)
	if err != nil {
		return err
	}
	_, err = r.db.ExecContext(ctx, `INSERT INTO node_pin (workflow_id, node_id, node_type, pinned_at, file, outputs_json) VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT (workflow_id, node_id) DO UPDATE SET node_type = excluded.node_type, pinned_at = excluded.pinned_at, file = excluded.file, outputs_json = excluded.outputs_json`, workflow, n.ID, n.Type, time.Now().Unix(), file, inline)
	return err
}

func (r *results) unpin(ctx context.Context, workflow, node string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.drop(ctx, `DELETE FROM node_pin WHERE workflow_id = ? AND node_id = ?`, workflow, node)
}
