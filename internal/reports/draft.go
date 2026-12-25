package reports

import (
	"context"
	"crypto/rand"
	"slices"
	"sync"

	"localai/internal/report"
)

const mostUndo = 100

// draft is a template while it is changed. Nothing is stored before Keep: a template of the app becomes a copy only then.
type draft struct {
	id   string
	from *session // the tables it is looked at with
	job  job

	mu       sync.Mutex // for all below; taken before the lock of the session
	k        kept       // what Keep stores
	isNew    bool
	before   []report.Template
	touched  string // the block that was changed last
	proposal *Proposal
	proposed report.Template
}

func (d *Desk) draft(id string) (*draft, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	i := slices.IndexFunc(d.drafts, func(x *draft) bool { return x.id == id })
	if i < 0 {
		return nil, ErrNoDraft
	}
	return d.drafts[i], nil
}

// drafted is the template a draft shows: with the proposal of the assistant while that waits.
func (d *Desk) drafted(id string) (report.Template, error) {
	x, err := d.draft(id)
	if err != nil {
		return report.Template{}, err
	}
	x.mu.Lock()
	defer x.mu.Unlock()
	return x.shown(), nil
}

func (x *draft) shown() report.Template {
	if x.proposal != nil {
		return x.proposed
	}
	return x.k.Template
}

// Draft begins to change a template, on the open table of a session or on invented data.
func (d *Desk) Draft(ctx context.Context, template, sessionID string) (Draft, error) {
	k, err := d.find(ctx, template)
	if err != nil {
		return Draft{}, err
	}
	var s *session
	if sessionID != "" {
		if s, err = d.session(sessionID); err != nil {
			return Draft{}, err
		}
	} else if s, err = d.example(k); err != nil {
		return Draft{}, err
	}
	x := &draft{id: rand.Text(), from: s, k: k}
	if k.source == builtin {
		x.k, x.isNew = copyOf(k), true
		if x.k.Name, err = d.freeName(ctx, k.Name); err != nil {
			return Draft{}, err
		}
	}
	s.mu.Lock()
	l := s.look(x.k.Template, Query{}, d.today()) // the general template gets the blocks it chose for this table
	s.mu.Unlock()
	x.k.Template = l.Editable()
	d.mu.Lock()
	if d.drafts = append(d.drafts, x); len(d.drafts) > mostDrafts {
		d.drafts[0].job.end()
		d.drafts = slices.Delete(d.drafts, 0, 1)
	}
	d.mu.Unlock()
	x.mu.Lock()
	defer x.mu.Unlock()
	return d.describe(x), nil
}

// Current is a draft as it is now, with what the assistant proposes. It changes nothing.
func (d *Desk) Current(id string) (Draft, error) {
	x, err := d.draft(id)
	if err != nil {
		return Draft{}, err
	}
	x.mu.Lock()
	defer x.mu.Unlock()
	return d.describe(x), nil
}

// book reads the tables for the template of a draft.
func (d *Desk) book(x *draft, t report.Template) *report.Book {
	x.from.mu.Lock()
	defer x.from.mu.Unlock()
	d.speak(x.from)
	return x.from.look(t, Query{}, d.today()).book
}

// describe says what the editor shows. The caller holds the draft.
func (d *Desk) describe(x *draft) Draft {
	t := x.shown()
	book := d.book(x, t)
	k := x.k
	k.Template = t
	out := Draft{ID: x.id, Template: k.card(), Changed: len(x.before) > 0, Blocks: book.Outline(t), Metrics: book.Metrics(t), Roles: []Named{}, Grains: report.Grains(), Tops: report.Tops(),
		Accent: t.Accent, Accents: report.Accents(), Filters: list(t.Filters), Switch: t.Switch, Proposal: x.proposal, CanUndo: len(x.before) > 0}
	if out.Accent == "" {
		out.Accent = out.Accents[0]
	}
	if t.Period != nil {
		out.Period = t.Period.Preset
	}
	for _, g := range book.Groups(t, "") {
		out.Roles = append(out.Roles, Named{g.Role, g.Name})
	}
	return out
}

// Change makes one checked change.
func (d *Desk) Change(id string, c report.Change) (Draft, error) {
	x, err := d.draft(id)
	if err != nil {
		return Draft{}, err
	}
	x.mu.Lock()
	defer x.mu.Unlock()
	if x.proposal != nil {
		return Draft{}, ErrWaiting
	}
	t, err := d.book(x, x.k.Template).With(x.k.Template, c)
	if err != nil {
		return Draft{}, err
	}
	x.take(t)
	x.touched = c.Block
	return d.describe(x), nil
}

// take makes a template the one of the draft. The one before can be gone back to.
func (x *draft) take(t report.Template) {
	if x.before = append(x.before, x.k.Template); len(x.before) > mostUndo {
		x.before = slices.Delete(x.before, 1, 2) // the first one stays: it tells whether anything is changed
	}
	x.k.Template = t
}

// Undo goes back by one change. What the assistant did and the person kept is one.
func (d *Desk) Undo(id string) (Draft, error) {
	x, err := d.draft(id)
	if err != nil {
		return Draft{}, err
	}
	x.mu.Lock()
	defer x.mu.Unlock()
	if x.proposal != nil {
		return Draft{}, ErrWaiting
	}
	if n := len(x.before); n > 0 {
		x.k.Template, x.before = x.before[n-1], x.before[:n-1]
	}
	return d.describe(x), nil
}

// Keep stores a draft and ends it. The table it was looked at with goes on with the new template.
func (d *Desk) Keep(ctx context.Context, id string) (Card, error) {
	x, err := d.draft(id)
	if err != nil {
		return Card{}, err
	}
	x.mu.Lock()
	defer x.mu.Unlock()
	if x.proposal != nil {
		return Card{}, ErrWaiting
	}
	if x.isNew {
		x.k, err = d.add(ctx, x.k)
	} else {
		err = d.store(ctx, x.k)
	}
	if err != nil {
		return Card{}, err
	}
	x.isNew = false
	x.from.mu.Lock()
	x.from.tpl = x.k
	x.from.mu.Unlock()
	d.Drop(id)
	return x.k.card(), nil
}

// Drop forgets a draft. It is no error when it is gone already.
func (d *Desk) Drop(id string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.drafts = slices.DeleteFunc(d.drafts, func(x *draft) bool {
		if x.id == id {
			x.job.end()
		}
		return x.id == id
	})
}

// Accept keeps what the assistant changed, or gives it up.
func (d *Desk) Accept(id string, keep bool) (Draft, error) {
	x, err := d.draft(id)
	if err != nil {
		return Draft{}, err
	}
	x.mu.Lock()
	defer x.mu.Unlock()
	if x.proposal != nil {
		if keep {
			x.take(x.proposed)
		}
		x.proposal, x.proposed = nil, report.Template{}
	}
	return d.describe(x), nil
}
