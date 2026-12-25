package downloads

import (
	"context"
	"fmt"
	"slices"
)

type row struct {
	model, file, sha256       string
	url, validator, bad, code string
	done, total               int64
	state                     State
}

// rows returns the unfinished files of one model, or of all when id is empty.
func (m *Manager) rows(ctx context.Context, id string) ([]row, error) {
	q, err := m.o.Store.DB.QueryContext(ctx, `SELECT target, file, sha256, url, validator, bad_url, error, bytes_done, bytes_total, state FROM download WHERE ? IN ('', target) ORDER BY id`, id)
	if err != nil {
		return nil, fmt.Errorf("read the downloads: %w", err)
	}
	defer q.Close()
	var out []row
	for q.Next() {
		var r row
		if err := q.Scan(&r.model, &r.file, &r.sha256, &r.url, &r.validator, &r.bad, &r.code, &r.done, &r.total, &r.state); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, q.Err()
}

// List returns the unfinished downloads, one line for each model.
func (m *Manager) List(ctx context.Context) ([]Progress, error) {
	rows, err := m.rows(ctx, "")
	if err != nil {
		return nil, err
	}
	out := []Progress{}
	for _, r := range rows {
		if !slices.ContainsFunc(out, func(p Progress) bool { return p.ID == r.model }) {
			out = append(out, m.sum(rows, r.model))
		}
	}
	return out, nil
}

// weight orders states: the model shows the one that matters most among its files.
var weight = map[State]int{Running: 6, Checking: 5, Waiting: 4, Failed: 3, Queued: 2, Paused: 1}

func (m *Manager) sum(rows []row, id string) Progress {
	p := Progress{ID: id}
	left := int64(0)
	for _, r := range rows {
		if r.model != id {
			continue
		}
		p.Total += r.total
		left += r.total - r.done
		if weight[r.state] > weight[p.State] {
			p.State, p.Code = r.state, Code(r.code)
		}
	}
	// Files that are complete have no row any more, so the whole comes from the catalogue.
	if mod := m.o.Catalogue().Find(id); mod != nil {
		p.Total = max(p.Total, mod.Size())
	}
	p.Done = p.Total - left
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.cur != nil && m.cur.model == id && p.State == Running {
		p.Done, p.Speed = m.cur.shown.Done, m.cur.shown.Speed
	}
	return p
}

// report sends the present state of one model.
func (m *Manager) report(ctx context.Context, id string) {
	if rows, err := m.rows(ctx, id); err == nil && len(rows) > 0 {
		m.o.Emit(m.sum(rows, id))
	}
}
