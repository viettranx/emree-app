package flow

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"time"

	"localai/internal/lang"
	"localai/internal/storage"
)

// keepRevs is how many earlier versions of a workflow stay, beside those that a run still shows.
const keepRevs = 50

// Where a workflow comes from.
const (
	BuiltIn  = "builtin"
	Mine     = "mine"
	Imported = "imported"
)

// Info is a workflow in the list.
type Info struct {
	ID        string    `json:"id"`
	Source    string    `json:"source"`
	Name      string    `json:"name"`
	About     string    `json:"about"`
	Icon      string    `json:"icon"`
	Group     string    `json:"group"` // the part of the list where it stands; may be empty
	Base      string    `json:"base"`  // the built-in workflow it was made from and can be restored to; empty when there is none in this app
	Nodes     int       `json:"nodes"` // how many
	Takes     []string  `json:"takes"` // the names of what a person gives it, files first
	Gives     []string  `json:"gives"` // the names of its results
	Types     []string  `json:"types"` // the kinds of its nodes, without the version
	Rev       int       `json:"rev"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// library keeps the workflows and their versions.
type library struct {
	db    *sql.DB
	store *storage.Store
	// origin are the workflows that come with the app, by their ids. Provide fills it before anything else happens; later it is only read.
	origin map[string]*Workflow
}

// Create stores a new workflow. It always gets a new id: the one in a file may belong to another workflow of the person.
// What was a built-in one keeps its name as the base; a copy of a copy has the base already.
func (l library) Create(ctx context.Context, w *Workflow, source string) (*Workflow, error) {
	c := *w
	if l.origin[w.ID] != nil {
		c.Base = w.ID
	}
	c.ID, c.Rev = rand.Text(), 1
	b, err := Encode(&c)
	if err != nil {
		return nil, err
	}
	now := time.Now().Unix()
	return &c, l.tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `INSERT INTO workflow (id, source, name, head_rev, created_at, updated_at) VALUES (?, ?, ?, 1, ?, ?)`, c.ID, source, c.Name, now, now); err != nil {
			return err
		}
		return addRev(ctx, tx, c.ID, 1, b, now)
	})
}

// Copy makes a workflow of the person's own from any other. An empty name keeps the old one.
func (l library) Copy(ctx context.Context, id, name string) (*Workflow, error) {
	w, err := l.Get(ctx, id, 0)
	if err != nil {
		return nil, err
	}
	if name != "" {
		w.Name = name
	}
	return l.Create(ctx, w, Mine)
}

// Restore makes the built-in workflow that this one was made from its newest version. It comes from the app itself, never from the database or a file. Id, name and earlier versions stay.
func (l library) Restore(ctx context.Context, id string) (*Workflow, error) {
	if l.origin[id] != nil {
		return nil, ErrOriginal
	}
	w, err := l.Get(ctx, id, 0)
	if err != nil {
		return nil, err
	}
	from := l.origin[w.Base]
	if from == nil {
		return nil, ErrNoOrigin
	}
	c := lang.Data(*from)
	c.ID, c.Rev, c.Name, c.Base = w.ID, w.Rev, w.Name, w.Base
	return l.Save(ctx, &c)
}

// Provide stores the workflows that come with the app, under their own ids and in their order. One that changed or was damaged gets a new version, and earlier runs keep theirs.
func (l library) Provide(ctx context.Context, list []*Workflow) error {
	for _, w := range list {
		l.origin[w.ID] = w
	}
	now := time.Now().Unix()
	return l.tx(ctx, func(tx *sql.Tx) error {
		// They keep their place between the workflows of the person, and new ones join them there.
		var first int64
		if err := tx.QueryRowContext(ctx, `SELECT coalesce(max(updated_at), ?) FROM workflow WHERE source = 'builtin'`, now).Scan(&first); err != nil {
			return err
		}
		for i, w := range list {
			c := *w
			var last int
			var raw string
			err := tx.QueryRowContext(ctx, `SELECT coalesce((SELECT head_rev FROM workflow WHERE id = ?1), 0), coalesce((SELECT max(rev) FROM workflow_rev WHERE workflow_id = ?1), 0),
				coalesce((SELECT graph_json FROM workflow_rev JOIN workflow ON workflow_id = id AND rev = head_rev WHERE id = ?1), '')`, w.ID).Scan(&c.Rev, &last, &raw)
			if err != nil {
				return err
			}
			b, err := Encode(&c)
			if err != nil {
				return err
			}
			same := string(b) == raw
			if !same {
				c.Rev = max(c.Rev, last) + 1
				if b, err = Encode(&c); err != nil {
					return err
				}
			}
			// Everything in the row is written each time: any part of it may be wrong.
			if _, err := tx.ExecContext(ctx, `INSERT INTO workflow (id, source, name, head_rev, created_at, updated_at) VALUES (?1, 'builtin', ?2, ?3, ?4, ?5)
				ON CONFLICT (id) DO UPDATE SET source = 'builtin', name = ?2, head_rev = ?3, updated_at = ?5`, c.ID, c.Name, c.Rev, now, first-int64(i)); err != nil {
				return err
			}
			if same {
				continue
			}
			if err := addRev(ctx, tx, c.ID, c.Rev, b, now); err != nil {
				return err
			}
			if err := dropPins(ctx, tx, &c); err != nil {
				return err
			}
		}
		return nil
	})
}

// Save stores a new version of a workflow. Rev must be the version it was made from, so that a change made elsewhere is not lost. It may have problems: it is saved while the person is still building.
func (l library) Save(ctx context.Context, w *Workflow) (*Workflow, error) {
	c := *w
	c.Rev++
	b, err := Encode(&c)
	if err != nil {
		return nil, err
	}
	now := time.Now().Unix()
	return &c, l.tx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `UPDATE workflow SET head_rev = ?, name = ?, updated_at = ? WHERE id = ? AND head_rev = ? AND source <> 'builtin'`, c.Rev, c.Name, now, c.ID, w.Rev)
		if err != nil {
			return err
		}
		if n, err := res.RowsAffected(); err != nil || n != 1 {
			var source string
			switch err := tx.QueryRowContext(ctx, `SELECT source FROM workflow WHERE id = ?`, c.ID).Scan(&source); {
			case errors.Is(err, sql.ErrNoRows):
				return ErrNoWorkflow
			case err != nil:
				return err
			case source == BuiltIn:
				return ErrBuiltIn
			}
			return errors.Join(ErrConflict, err)
		}
		if err := addRev(ctx, tx, c.ID, c.Rev, b, now); err != nil {
			return err
		}
		if err := dropPins(ctx, tx, &c); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `DELETE FROM workflow_rev WHERE workflow_id = ?1 AND rev <= ?2 AND rev NOT IN (SELECT workflow_rev FROM run WHERE workflow_id = ?1)`, c.ID, c.Rev-keepRevs)
		return err
	})
}

func addRev(ctx context.Context, tx *sql.Tx, id string, rev int, b []byte, now int64) error {
	sum := sha256.Sum256(b)
	_, err := tx.ExecContext(ctx, `INSERT INTO workflow_rev (workflow_id, rev, graph_json, sha256, saved_at) VALUES (?, ?, ?, ?, ?)`, id, rev, string(b), hex.EncodeToString(sum[:]), now)
	return err
}

// dropPins forgets the pins of nodes that are gone or became another kind.
func dropPins(ctx context.Context, tx *sql.Tx, w *Workflow) error {
	rows, err := tx.QueryContext(ctx, `SELECT node_id, node_type FROM node_pin WHERE workflow_id = ?`, w.ID)
	if err != nil {
		return err
	}
	defer rows.Close()
	old := map[string]string{}
	for rows.Next() {
		var id, kind string
		if err := rows.Scan(&id, &kind); err != nil {
			return err
		}
		old[id] = kind
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, n := range w.Nodes {
		if old[n.ID] == n.Type {
			delete(old, n.ID)
		}
	}
	for id := range old {
		if _, err := tx.ExecContext(ctx, `DELETE FROM node_pin WHERE workflow_id = ? AND node_id = ?`, w.ID, id); err != nil {
			return err
		}
	}
	return nil
}

// Get returns a version of a workflow; 0 is the newest. One that comes with the app is in the language of the app, and so is a copy made of it.
func (l library) Get(ctx context.Context, id string, rev int) (*Workflow, error) {
	var raw string
	err := l.db.QueryRowContext(ctx, `SELECT r.graph_json FROM workflow w JOIN workflow_rev r ON r.workflow_id = w.id AND r.rev = CASE WHEN ?2 = 0 THEN w.head_rev ELSE ?2 END WHERE w.id = ?1`, id, rev).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNoWorkflow
	}
	if err != nil {
		return nil, err
	}
	w, err := Decode([]byte(raw))
	if err != nil || l.origin[id] == nil {
		return w, err
	}
	return lang.Data(w), nil
}

// List returns all workflows, the one changed last first.
func (l library) List(ctx context.Context) ([]Info, error) {
	rows, err := l.db.QueryContext(ctx, `SELECT id, source, name, coalesce(graph_json ->> '$.about', ''), coalesce(graph_json ->> '$.icon', ''), coalesce(graph_json ->> '$.group', ''), coalesce(graph_json ->> '$.base', ''), coalesce(json_array_length(graph_json, '$.nodes'), 0), head_rev, created_at, updated_at,
		(SELECT json_group_array(name) FROM (SELECT coalesce(nullif(value ->> '$.params.name', ''), value ->> '$.title', '') AS name FROM json_each(graph_json, '$.nodes') WHERE value ->> '$.type' LIKE 'in.%' ORDER BY value ->> '$.type' LIKE 'in.file%' OR value ->> '$.type' LIKE 'in.media%' OR value ->> '$.type' LIKE 'in.image%' DESC, key)),
		(SELECT json_group_array(coalesce(nullif(value ->> '$.params.name', ''), value ->> '$.title', '')) FROM json_each(graph_json, '$.nodes') WHERE value ->> '$.type' LIKE 'out.%'),
		(SELECT json_group_array(DISTINCT substr(value ->> '$.type', 1, instr(value ->> '$.type' || '@', '@') - 1)) FROM json_each(graph_json, '$.nodes'))
		FROM workflow JOIN workflow_rev ON workflow_id = id AND rev = head_rev ORDER BY updated_at DESC, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Info{}
	for rows.Next() {
		var i Info
		var made, changed int64
		var takes, gives, types string
		if err := rows.Scan(&i.ID, &i.Source, &i.Name, &i.About, &i.Icon, &i.Group, &i.Base, &i.Nodes, &i.Rev, &made, &changed, &takes, &gives, &types); err != nil {
			return nil, err
		}
		if err := errors.Join(json.Unmarshal([]byte(takes), &i.Takes), json.Unmarshal([]byte(gives), &i.Gives), json.Unmarshal([]byte(types), &i.Types)); err != nil {
			return nil, err
		}
		if l.origin[i.Base] == nil {
			i.Base = ""
		}
		i.CreatedAt, i.UpdatedAt = time.Unix(made, 0), time.Unix(changed, 0)
		if i.Source == BuiltIn {
			i = lang.Data(i)
		}
		out = append(out, i)
	}
	return out, rows.Err()
}

func (l library) tx(ctx context.Context, f func(*sql.Tx) error) error {
	tx, err := l.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := f(tx); err != nil {
		return err
	}
	return tx.Commit()
}
