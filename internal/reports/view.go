package reports

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"maps"
	"slices"

	"localai/internal/lang"
	"localai/internal/report"
)

const (
	rowsAlone   = 100 // of a table, when the page has one view
	rowsOfMany  = 50
	largePage   = 1 << 20 // phones open more than this slowly
	largestPage = 4 << 20
	mostNotes   = 8
)

// look is one report of a session: the template, the book and what to ask it.
type look struct {
	report.Template
	book   *report.Book
	in     report.Input
	accent string
}

// look prepares the tables for a query. The caller holds the session.
func (s *session) look(t report.Template, q Query, today string) look {
	if s.found == nil {
		s.assign()
	}
	t, tables := t.For(s.sources())
	if s.book == nil || !s.book.Holds(t) {
		s.book = report.Read(t, tables, today)
	}
	in := report.Input{Today: today, Tables: tables, Where: map[string][]string{}, NoDetail: !q.Detail, Rows: rowsAlone, Fields: s.fields,
		Period: report.Period{Preset: q.Period, From: q.From, To: q.To, Compare: q.Compare}}
	for role, values := range q.Where {
		if len(values) > 0 {
			in.Where[role] = values
		}
	}
	if r := s.remarks[q.key()]; r != nil {
		in.Fields = maps.Clone(r)
	}
	return look{t, s.book, in, t.Accent}
}

// key names the numbers of a query: what does not change them is left out.
func (q Query) key() string {
	where := map[string][]string{}
	for role, values := range q.Where {
		if len(values) > 0 {
			where[role] = slices.Sorted(slices.Values(values))
		}
	}
	b, _ := json.Marshal([]any{q.Period, q.From, q.To, q.Compare, where})
	return string(b)
}

func (q Query) check() error {
	total := 0
	for role, values := range q.Where {
		total += len(role) + len(values)
	}
	if len(q.Where) > 20 || total > 2000 {
		return ErrColumn
	}
	if err := (report.Period{Preset: q.Period, Compare: q.Compare}).Valid(); err != nil {
		return ErrColumn
	}
	return nil
}

// View makes the report for the page in the app.
func (d *Desk) View(ctx context.Context, id string, q Query) (Page, error) {
	s, err := d.session(id)
	if err != nil {
		return Page{}, err
	}
	if err := q.check(); err != nil {
		return Page{}, err
	}
	var t report.Template
	if q.Draft != "" { // before the session is locked: a draft locks them the other way round
		if t, err = d.drafted(q.Draft); err != nil {
			return Page{}, err
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if q.Draft == "" {
		t = s.tpl.Template
	}
	l := s.look(t, q, d.today())
	k := l.book.Look(l.Template, l.in)
	p := Page{File: s.file, Period: k.Period, Compare: k.Compare, Periods: []Period{}, Compares: []Compare{}, Dimensions: []Dimension{}, Notes: []Note{}, Remark: "none"}
	if s.remarks[q.key()] != nil {
		p.Remark = "ready"
	}
	for _, x := range k.Periods {
		p.Periods = append(p.Periods, Period{x.ID, x.Name, x.Days})
	}
	for _, x := range k.Compares {
		p.Compares = append(p.Compares, Compare{Period{x.ID, x.Name, x.Days}, x.None})
	}
	for _, x := range k.Dimensions {
		p.Dimensions = append(p.Dimensions, Dimension{x.Role, x.Name, list(x.Values)})
	}
	if k.Empty {
		p.Title = l.Title
		p.Empty = &Empty{From: k.From, To: k.To, First: k.First, Last: k.Last, Nearest: []Nearest{}}
		for _, n := range k.Nearest {
			p.Empty.Nearest = append(p.Empty.Nearest, Nearest{n.Name, n.From, n.To})
		}
		return p, ctx.Err()
	}
	r := l.book.Build(l.Template, l.in)
	p.Title = r.Head.Title
	if note := s.sheetNote(); note != "" {
		p.Notes = append(p.Notes, Note{note, "neutral"})
	}
	for _, n := range r.Notices {
		if tone := map[bool]string{true: "warn", false: "neutral"}[n.Outcome == report.Hide]; len(p.Notes) < mostNotes {
			p.Notes = append(p.Notes, Note{n.Text, tone})
		}
	}
	theme := "light"
	if q.Dark {
		theme = "dark"
	}
	var b bytes.Buffer
	if err := report.Render(&b, r, report.Options{Accent: l.accent, App: true, Edit: q.Draft != "", Theme: theme, Rows: rowsAlone}); err != nil {
		return p, err
	}
	p.HTML = b.String()
	p.Size = b.Len()
	if l.Switch != "" {
		views, _ := l.views()
		p.Size *= max(1, len(views)) // near enough for a warning, without making all of them
	}
	p.Large = p.Size > largePage
	return p, ctx.Err()
}

type oneView struct {
	label string
	in    report.Input
}

// views are the choices of the switch of a saved page, and a line about those that did not fit.
func (l look) views() (out []oneView, more string) {
	base := l.in
	base.Rows = rowsOfMany
	switch l.Switch {
	case "":
		return nil, ""
	case report.SwitchPeriod:
		k := l.book.Look(l.Template, l.in)
		label := lang.T("Kỳ đang xem")
		if i := slices.IndexFunc(k.Periods, func(r report.Range) bool { return r.ID == k.Period }); i >= 0 {
			label = cmp.Or(k.Periods[i].Days, label)
		}
		before := l.book.Before(l.Template, l.in, report.MaxViews-1)
		if len(before) == 0 {
			return nil, ""
		}
		if before[0].Unit == "month" {
			label = cmp.Or(report.MonthOf(k.From), label)
		}
		out = append(out, oneView{label, base})
		for _, x := range before {
			in := base
			in.Fields = nil // the remark is about the first one
			in.Period.Preset, in.Period.From, in.Period.To = "custom", x.From, x.To
			out = append(out, oneView{x.Name, in})
		}
		return out, ""
	}
	values := l.book.Largest(l.Template, l.in, l.Switch)
	if len(values) < 2 {
		return nil, ""
	}
	out = append(out, oneView{lang.T("Tất cả"), base})
	for i, v := range values {
		if i == report.MaxViews-1 {
			more = lang.T("Còn %d %s khác, mở app để xem.", len(values)-i, inside(l.book.Name(l.Template, l.Switch)))
			break
		}
		in := base
		in.Fields = nil
		in.Where = maps.Clone(base.Where)
		in.Where[l.Switch] = []string{v}
		out = append(out, oneView{v, in})
	}
	return out, more
}

// File makes the page as a file for others: it holds nothing but what stands on it. For printing it has one view and no switch.
func (d *Desk) File(ctx context.Context, id string, q Query, print bool) (name string, page []byte, err error) {
	s, err := d.session(id)
	if err != nil {
		return "", nil, err
	}
	if err := q.check(); err != nil {
		return "", nil, err
	}
	var t report.Template
	if q.Draft != "" {
		if t, err = d.drafted(q.Draft); err != nil {
			return "", nil, err
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if q.Draft == "" {
		t = s.tpl.Template
	}
	l := s.look(t, q, d.today())
	if l.book.Look(l.Template, l.in).Empty {
		return "", nil, ErrNothing
	}
	r := l.book.Build(l.Template, l.in)
	o := report.Options{Accent: l.accent, Rows: rowsAlone}
	if print {
		o.Theme = "light"
	} else {
		views, more := l.views()
		for _, v := range views {
			if ctx.Err() != nil {
				return "", nil, ctx.Err()
			}
			r.Views = append(r.Views, report.View{Label: v.label, Report: l.book.Build(l.Template, v.in)})
		}
		if o.More = more; len(views) > 0 {
			o.Rows = rowsOfMany
		}
	}
	o.Contents = contents(r)
	var b bytes.Buffer
	if err := report.Render(&b, r, o); err != nil {
		return "", nil, err
	}
	if b.Len() > largestPage {
		return "", nil, ErrLarge
	}
	name = r.Head.Title
	if r.Head.Period != "" {
		name += " " + r.Head.Period
	}
	return fileName(name) + ".html", b.Bytes(), nil
}

// contents tells the reader of a file what is in it.
func contents(r report.Report) string {
	n := 0
	of := []report.Report{r}
	if len(r.Views) > 0 {
		of = nil
		for _, v := range r.Views {
			of = append(of, v.Report)
		}
	}
	for _, x := range of {
		for _, b := range x.Blocks {
			if b.Detail {
				n += len(b.Rows) + len(b.Items)
			}
		}
	}
	if n == 0 {
		return lang.T("Tệp này chỉ gồm số tổng hợp, không có dòng chi tiết.")
	}
	return lang.T("Tệp này gồm số tổng hợp và %s %s. Không có dữ liệu nào khác.", report.Plain(float64(n), 0), lang.Count(n, "dòng chi tiết"))
}
