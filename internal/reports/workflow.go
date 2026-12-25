package reports

import (
	"context"
	"encoding/json"

	"localai/internal/flow"
	"localai/internal/report"
)

// What workflows use of the templates of the person.

const mostCarried = 20 // templates in the file of a workflow

// TemplateOptions lists the templates of the person as the options of a setting.
func (d *Desk) TemplateOptions() []flow.Option {
	own, err := d.owned(context.Background())
	if err != nil {
		return nil
	}
	out := make([]flow.Option, len(own))
	for i, k := range own {
		out[i] = flow.Option{ID: k.ID, Title: k.Name}
	}
	return out
}

// TemplateBody is the content of a template of the person, and empty for one of the app.
func (d *Desk) TemplateBody(id string) string {
	k, err := d.find(context.Background(), id)
	if err != nil || k.source == builtin {
		return ""
	}
	return body(k.Template)
}

// Carry returns the templates of the person among some ids, for the file of a workflow that uses them.
func (d *Desk) Carry(ctx context.Context, ids []string) (map[string]json.RawMessage, error) {
	out := map[string]json.RawMessage{}
	for _, id := range ids {
		k, err := d.find(ctx, id)
		if err != nil || k.source == builtin { // one that is gone was a problem of the workflow before
			continue
		}
		raw, err := report.Encode(k.Template)
		if err != nil {
			return nil, err
		}
		out[id] = raw
	}
	return out, nil
}

// TakeIn keeps the templates that came with the file of a workflow and returns their new ids by the old ones. When one is refused, none is kept.
func (d *Desk) TakeIn(ctx context.Context, carried map[string]json.RawMessage) (map[string]string, error) {
	if len(carried) > mostCarried {
		return nil, report.ErrTemplate
	}
	read := map[string]report.Template{}
	for id, raw := range carried {
		t, err := report.Decode(raw)
		if err != nil {
			return nil, err
		}
		read[id] = t
	}
	ids := map[string]string{}
	for id, t := range read {
		k, err := d.keepForeign(ctx, t)
		if err != nil {
			d.Forget(ctx, ids)
			return nil, err
		}
		ids[id] = k.ID
	}
	return ids, nil
}

// Forget takes back what TakeIn kept, when the workflow itself could not be stored.
func (d *Desk) Forget(ctx context.Context, ids map[string]string) {
	for _, id := range ids {
		_ = d.Delete(context.WithoutCancel(ctx), id)
	}
}
