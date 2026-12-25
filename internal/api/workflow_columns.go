package api

import (
	"context"
	"io"
	"path"
	"slices"
	"strings"

	"localai/internal/flow"
	"localai/internal/flow/nodes"
	"localai/internal/report"
	"localai/internal/reports"
)

// Columns says what the app takes the columns of the chosen files for, before a run makes a report of them. The files are given by their FormNode; report is what FormNode.Report names.
// The answer is an open table of ReportsService: Assign there changes a column, and Close forgets it. What the person chose then goes into the form of Start under the report node: for each TableNeed its id with what it has as Said.
// Data is empty while the first table is not chosen, or is no Excel or CSV file.
func (s *WorkflowService) Columns(ctx context.Context, id string, reportNode string, files map[string]flow.FileRef) Result[*reports.Opened] {
	return with(s.core, "Columns", func() (*reports.Opened, error) {
		w, err := s.core.flows.Get(ctx, id, 0)
		if err != nil {
			return nil, err
		}
		settings := func(id string) flow.Settings {
			for _, n := range w.Nodes {
				if raw, ok := s.core.nodes.Settings(n); ok && n.ID == id {
					return raw
				}
			}
			return nil
		}
		set := settings(reportNode)
		template, err := s.core.reports.Find(ctx, set.Text(nodes.ReportTemplate))
		if err != nil {
			return nil, err
		}
		var opened *reports.Opened
		list := nodes.ReportFiles(w)
		slices.SortStableFunc(list, func(a, b nodes.ReportFile) int { return a.Table - b.Table })
		for _, at := range list {
			f, chosen := files[at.File]
			if at.Report != reportNode || at.Table >= len(template.Tables) || !chosen || !slices.Contains(tableEndings, strings.ToLower(path.Ext(f.Name))) {
				continue
			}
			if opened == nil && at.Table > 0 {
				break
			}
			g, err := s.table(ctx, settings(at.Read), f)
			if err != nil {
				return nil, err
			}
			var o reports.Opened
			spec, sheets := template.Tables[at.Table], []reports.Sheet{{Table: report.Table{Columns: g.Columns, Rows: g.Rows}}}
			if opened == nil {
				o, err = s.core.reports.Open(ctx, template.ID, f.Name, sheets)
			} else {
				o, err = s.core.reports.Add(ctx, opened.Session, spec.ID, f.Name, sheets)
			}
			if err != nil {
				return nil, err
			}
			if said := nodes.Said(spec, g, set.Pairs("columns")); len(said) > 0 { // the workflow itself says something about them
				if o, err = s.core.reports.Assign(ctx, o.Session, spec.ID, said, false); err != nil {
					return nil, err
				}
			}
			opened = &o
		}
		return opened, nil
	})
}

// table reads a chosen file as the run will.
func (s *WorkflowService) table(ctx context.Context, set flow.Settings, f flow.FileRef) (flow.Grid, error) {
	r, err := s.core.flows.File(f)
	if err != nil {
		return flow.Grid{}, err
	}
	defer r.Close()
	b, err := io.ReadAll(io.LimitReader(r, maxTableFile+1))
	if err != nil {
		return flow.Grid{}, err
	}
	if len(b) > maxTableFile {
		return flow.Grid{}, flow.Fail("file_too_big")
	}
	worker, err := s.core.newWorker()
	if err != nil {
		return flow.Grid{}, err
	}
	return nodes.ReadTable(ctx, worker, set, f.Name, b)
}
