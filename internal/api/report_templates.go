package api

import (
	"context"
	"encoding/json"
	"strings"

	"localai/internal/flow"
	"localai/internal/flow/nodes"
	"localai/internal/report"
)

// carriedTemplates is the key under which the file of a workflow holds the report templates it uses.
const carriedTemplates = "report_templates"

// reportNodes calls f with the template of each node that makes a report, and stores what it returns.
func reportNodes(w *flow.Workflow, f func(id string) string) {
	for i, n := range w.Nodes {
		id := ""
		if !strings.HasPrefix(n.Type, "report.data@") || json.Unmarshal(n.Params[nodes.ReportTemplate], &id) != nil {
			continue
		}
		if next := f(id); next != id {
			w.Nodes[i].Params[nodes.ReportTemplate], _ = json.Marshal(next)
		}
	}
}

// packReports puts the templates of the person that a workflow uses into its file.
func (c *Core) packReports(ctx context.Context, w *flow.Workflow) error {
	var ids []string
	reportNodes(w, func(id string) string { ids = append(ids, id); return id })
	list, err := c.reports.Carry(ctx, ids)
	if err != nil || len(list) == 0 {
		return err
	}
	raw, err := json.Marshal(list)
	if err != nil {
		return err
	}
	extra := map[string]json.RawMessage{carriedTemplates: raw}
	for k, v := range w.Extra {
		if k != carriedTemplates {
			extra[k] = v
		}
	}
	w.Extra = extra
	return nil
}

// unpackReports keeps the templates that came with a workflow and points its nodes at them. Undo takes them back.
func (c *Core) unpackReports(ctx context.Context, w *flow.Workflow) (undo func(), err error) {
	raw, ok := w.Extra[carriedTemplates]
	if !ok {
		return func() {}, nil
	}
	delete(w.Extra, carriedTemplates)
	var all map[string]json.RawMessage
	if json.Unmarshal(raw, &all) != nil {
		return nil, report.ErrTemplate
	}
	used := map[string]json.RawMessage{}
	reportNodes(w, func(id string) string {
		if t, ok := all[id]; ok {
			used[id] = t
		}
		return id
	})
	ids, err := c.reports.TakeIn(ctx, used)
	if err != nil {
		return nil, err
	}
	reportNodes(w, func(id string) string {
		if next := ids[id]; next != "" {
			return next
		}
		return id
	})
	return func() { c.reports.Forget(ctx, ids) }, nil
}
