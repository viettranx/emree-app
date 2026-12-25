package reports

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"sync"

	"localai/internal/lang"
	"localai/internal/report"
)

// Sheet is a table of a file with the name of its sheet.
type Sheet struct {
	Name string
	report.Table
}

const (
	samplesShown = 3
	mostNamed    = 4 // sheets a note names
	sampleFile   = "Số liệu mẫu"
)

// session is a file that is open with a template.
type session struct {
	id     string
	file   string
	sample bool
	job    job

	mu      sync.Mutex // for all below
	lang    string     // in which all that was found, and invented data, is written
	sheets  []Sheet
	own     int            // sheets of the first file; those of other files come behind them
	more    map[int]string // the file of each sheet that was added
	tpl     kept
	at      map[string]int               // the table of the template to its sheet
	said    map[string]map[string]string // by table: role to column as the person said; an empty column is not to be used
	found   map[string]report.Assignment
	fields  map[string]any // the texts of invented data
	book    *report.Book
	remarks map[string]map[string]any // by query
	guesses map[string][]Guessed      // what the model thinks, by what it was asked
}

func (d *Desk) session(id string) (*session, error) {
	d.mu.Lock()
	i := slices.IndexFunc(d.sessions, func(s *session) bool { return s.id == id })
	if i < 0 {
		d.mu.Unlock()
		return nil, ErrClosed
	}
	s := d.sessions[i]
	d.sessions = append(slices.Delete(d.sessions, i, i+1), s)
	d.mu.Unlock()
	s.mu.Lock()
	defer s.mu.Unlock()
	d.speak(s)
	return s, nil
}

// speak puts what is open into the language of the app when that was changed meanwhile. What the person said stays. The caller holds the session.
func (d *Desk) speak(s *session) {
	if s.lang == lang.Code() {
		return
	}
	s.lang = lang.Code()
	if s.tpl.source == builtin {
		s.tpl.Template, _ = report.Find(s.tpl.ID)
	}
	s.job.end()
	s.found, s.book, s.remarks, s.guesses = nil, nil, nil, nil
	if s.sample {
		if fresh, err := d.example(s.tpl); err == nil {
			s.file, s.sheets, s.at, s.said, s.fields = fresh.file, fresh.sheets, fresh.at, fresh.said, fresh.fields
		}
	}
}

func (d *Desk) hold(s *session) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.closed {
		return ErrClosed
	}
	if d.sessions = append(d.sessions, s); len(d.sessions) > mostSessions {
		d.sessions[0].job.end()
		d.sessions = slices.Delete(d.sessions, 0, 1)
	}
	return nil
}

// CloseSession forgets a table.
func (d *Desk) CloseSession(id string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.sessions = slices.DeleteFunc(d.sessions, func(s *session) bool {
		if s.id == id {
			s.job.end()
		}
		return s.id == id
	})
}

// Open reads the tables of a file with a template.
func (d *Desk) Open(ctx context.Context, template, file string, sheets []Sheet) (Opened, error) {
	k, err := d.find(ctx, template)
	if err != nil {
		return Opened{}, err
	}
	s := &session{id: rand.Text(), lang: lang.Code(), file: file, sheets: sheets, own: len(sheets), tpl: k}
	if err := d.hold(s); err != nil {
		return Opened{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.place()
	if err := d.recall(ctx, s); err != nil {
		return Opened{}, err
	}
	return d.opened(ctx, s)
}

// Switch looks at the same open file with another template. What its columns mean is found out anew; what the person said for columns like these is remembered.
// Drafts on this file end, because they were made for the tables of the template before.
func (d *Desk) Switch(ctx context.Context, id, template string) (Opened, error) {
	s, err := d.session(id)
	if err != nil {
		return Opened{}, err
	}
	if s.sample {
		return Opened{}, ErrSample
	}
	k, err := d.find(ctx, template)
	if err != nil {
		return Opened{}, err
	}
	d.mu.Lock()
	d.drafts = slices.DeleteFunc(d.drafts, func(x *draft) bool {
		if x.from == s {
			x.job.end()
		}
		return x.from == s
	})
	d.mu.Unlock()
	s.mu.Lock()
	defer s.mu.Unlock()
	s.job.end()
	s.tpl, s.remarks = k, nil
	s.sheets, s.more = s.sheets[:s.own], nil // what was added was for the other template
	s.place()
	if err := d.recall(ctx, s); err != nil {
		return Opened{}, err
	}
	return d.opened(ctx, s)
}

// Sample opens a template with invented data.
func (d *Desk) Sample(ctx context.Context, template string) (Opened, error) {
	k, err := d.find(ctx, template)
	if err != nil {
		return Opened{}, err
	}
	s, err := d.example(k)
	if err != nil {
		return Opened{}, err
	}
	if err := d.hold(s); err != nil {
		return Opened{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return d.opened(ctx, s)
}

func (d *Desk) example(k kept) (*session, error) {
	id := k.ID
	if k.source != builtin {
		id = k.Base
	}
	e, ok := report.ExampleOf(id, d.today())
	s := &session{id: rand.Text(), lang: lang.Code(), file: lang.T(sampleFile), sample: true, tpl: k, at: map[string]int{}, said: map[string]map[string]string{}, fields: e.Fields}
	if !ok { // a template of a stranger without a base: its columns are not known, so there is nothing to invent
		return s, ErrNoBase
	}
	for _, spec := range k.Tables {
		if t, ok := e.Tables[spec.ID]; ok {
			s.at[spec.ID] = len(s.sheets)
			s.sheets = append(s.sheets, Sheet{spec.Name, t})
		}
	}
	if _, ok := s.at[k.Tables[0].ID]; !ok {
		return s, ErrNoBase
	}
	return s, nil
}

// place finds the sheet for each table of the template. One sheet is only ever one table, and sheets are never added up:
// a file often has the same rows once more as a summary.
func (s *session) place() {
	s.at, s.said = map[string]int{}, map[string]map[string]string{}
	used := map[int]bool{}
	for i, spec := range s.tpl.Tables {
		if spec.ID == report.Earlier && i > 0 {
			continue
		}
		best, top := -1, 0
		for n, sheet := range s.sheets {
			if used[n] {
				continue
			}
			named := s.names(spec, sheet.Name)
			if !named && s.taken(i, sheet.Name) {
				continue // its name says that it is another table
			}
			a := spec.Assign(sheet.Table, report.Choices{})
			lacks := len(spec.Missing(a.Roles))
			if i > 0 && (lacks > 0 || !named && s.like(i)) {
				continue
			}
			score := 1
			for _, role := range spec.Roles {
				if a.Roles[role] != "" {
					score++
				}
			}
			if score -= 5 * lacks; named {
				score += 100
			}
			if best < 0 || score > top {
				best, top = n, score
			}
		}
		if best < 0 && i == 0 {
			best = 0
		}
		if best >= 0 {
			s.at[spec.ID], used[best] = best, true
		}
	}
}

// names says whether a sheet is called like a table: "Phải trả T12" is the one for "Bảng phải trả", and so is "Payables Dec", whatever the
// language of the app is.
func (s *session) names(spec report.TableSpec, sheet string) bool {
	names := []string{spec.Name}
	id := s.tpl.Base
	if s.tpl.source == builtin {
		id = s.tpl.ID
	}
	if t, ok := report.Original(id); ok {
		if i := slices.IndexFunc(t.Tables, func(x report.TableSpec) bool { return x.ID == spec.ID }); i >= 0 {
			names = append(names, t.Tables[i].Name, lang.ToEnglish("report", t.Tables[i].Name))
		}
	}
	sheet = " " + report.PlainName(sheet) + " "
	return slices.ContainsFunc(names, func(n string) bool {
		n = strings.TrimSuffix(strings.TrimPrefix(report.PlainName(n), "bang "), " table")
		return n != "" && strings.Contains(sheet, " "+n+" ")
	})
}

func (s *session) taken(but int, sheet string) bool {
	for i, spec := range s.tpl.Tables {
		if i != but && s.names(spec, sheet) {
			return true
		}
	}
	return false
}

// like says whether a table is about the same as the first one. Only the name of a sheet can tell those apart.
func (s *session) like(i int) bool {
	return slices.Equal(s.tpl.Tables[i].Main, s.tpl.Tables[0].Main)
}

// spec is a table of the template. The one for the period before has the columns of the first one.
func (s *session) spec(i int) report.TableSpec {
	spec := s.tpl.Tables[i]
	if spec.ID == report.Earlier && i > 0 {
		main := s.tpl.Tables[0]
		spec.Roles, spec.Main, spec.Words, spec.Needs = main.Roles, main.Main, main.Words, main.Needs
	}
	return spec
}

// second finds a table of the template that is not the first one.
func (s *session) second(id string) (int, error) {
	if s.sample {
		return 0, ErrSample
	}
	i := slices.IndexFunc(s.tpl.Tables, func(t report.TableSpec) bool { return t.ID == id })
	if i < 1 {
		return 0, ErrTable
	}
	return i, nil
}

// remembered is the name under which the answers about the columns of a table are kept.
func (s *session) remembered(table string) string {
	if table == report.Earlier {
		return s.tpl.Tables[0].ID
	}
	return table
}

// Add fills a second table of the template from a file of its own. The best sheet of the file is taken; the first file stays as it is.
func (d *Desk) Add(ctx context.Context, id, table, file string, sheets []Sheet) (Opened, error) {
	s, err := d.session(id)
	if err != nil {
		return Opened{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	i, err := s.second(table)
	if err != nil {
		return Opened{}, err
	}
	spec, best, top := s.spec(i), 0, 0
	for n, x := range sheets {
		a := spec.Assign(x.Table, report.Choices{})
		score := len(a.Roles) - 5*len(spec.Missing(a.Roles))
		if s.names(spec, x.Name) {
			score += 100
		}
		if n == 0 || score > top {
			best, top = n, score
		}
	}
	s.remove(table)
	if s.more == nil {
		s.more = map[int]string{}
	}
	s.at[table] = len(s.sheets)
	s.more[len(s.sheets)] = file
	s.sheets = append(s.sheets, sheets[best])
	if err := d.recall(ctx, s, table); err != nil {
		return Opened{}, err
	}
	return d.opened(ctx, s)
}

// Remove leaves a second table out, also one that stands in the first file.
func (d *Desk) Remove(ctx context.Context, id, table string) (Opened, error) {
	s, err := d.session(id)
	if err != nil {
		return Opened{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := s.second(table); err != nil {
		return Opened{}, err
	}
	s.remove(table)
	return d.opened(ctx, s)
}

func (s *session) remove(table string) {
	s.job.end()
	s.remarks = nil
	if n, ok := s.at[table]; ok && n >= s.own {
		s.sheets[n].Table = report.Table{} // its place stays, so that the others keep theirs
		delete(s.more, n)
	}
	delete(s.at, table)
	delete(s.said, table)
}

func (d *Desk) recall(ctx context.Context, s *session, tables ...string) error {
	for id, n := range s.at {
		if len(tables) > 0 && !slices.Contains(tables, id) {
			continue
		}
		var raw string
		err := d.o.DB.QueryRowContext(ctx, `SELECT coalesce(max(roles_json), '') FROM report_columns WHERE table_id = ? AND headers = ?`, s.remembered(id), report.HeadersKey(s.sheets[n].Columns)).Scan(&raw)
		if err != nil {
			return err
		}
		said := map[string]string{}
		if raw != "" && json.Unmarshal([]byte(raw), &said) == nil {
			s.said[id] = said
		}
	}
	return nil
}

// assign finds out what the columns mean. What the person said not to use stays unused.
func (s *session) assign() {
	s.found, s.book = map[string]report.Assignment{}, nil
	for i := range s.tpl.Tables {
		spec := s.spec(i)
		n, ok := s.at[spec.ID]
		if !ok {
			continue
		}
		said := s.said[spec.ID]
		if spec.ID == report.Earlier && i > 0 { // two periods are only compared by the same columns
			said = map[string]string{}
			for role, column := range s.found[s.tpl.Tables[0].ID].Roles {
				if slices.Contains(s.sheets[n].Columns, column) {
					said[role] = column
				}
			}
			maps.Copy(said, s.said[spec.ID])
		}
		a := spec.Assign(s.sheets[n].Table, report.Choices{Said: said})
		a.Drop(said)
		s.found[spec.ID] = a
	}
}

func (s *session) sources() map[string]report.Source {
	out := map[string]report.Source{}
	for id, a := range s.found {
		out[id] = report.Source{Table: s.sheets[s.at[id]].Table, Roles: a.Roles, Notices: a.Notices}
	}
	return out
}

// Assign takes what the person says about the columns of a table: role to column, or to nothing. An empty table is the main one.
func (d *Desk) Assign(ctx context.Context, id, of string, columns map[string]string, remember bool) (Opened, error) {
	s, err := d.session(id)
	if err != nil {
		return Opened{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if of == "" {
		of = s.tpl.Tables[0].ID
	}
	n, ok := s.at[of]
	if !ok {
		return Opened{}, ErrTable
	}
	table := s.sheets[n].Table
	said := maps.Clone(s.said[of])
	if said == nil {
		said = map[string]string{}
	}
	for role, column := range columns {
		if _, ok := report.RoleOf(role); !ok || column != "" && !slices.Contains(table.Columns, column) {
			return Opened{}, ErrColumn
		}
		for other, c := range said { // a column means one thing
			if c != "" && c == column && other != role {
				delete(said, other)
			}
		}
		said[role] = column
	}
	s.said[of], s.remarks = said, nil
	s.job.end()
	if remember && !s.sample {
		raw, err := json.Marshal(said)
		if err != nil {
			return Opened{}, err
		}
		_, err = d.o.DB.ExecContext(ctx, `INSERT INTO report_columns (table_id, headers, roles_json, used_at) VALUES (?, ?, ?, ?)
			ON CONFLICT (table_id, headers) DO UPDATE SET roles_json = excluded.roles_json, used_at = excluded.used_at`, s.remembered(of), report.HeadersKey(table.Columns), string(raw), d.o.Now().UnixMilli())
		if err != nil {
			return Opened{}, err
		}
	}
	return d.opened(ctx, s)
}

// opened says what was found. The caller holds the session.
func (d *Desk) opened(ctx context.Context, s *session) (Opened, error) {
	s.assign()
	out := Opened{Session: s.id, Template: s.tpl.card(), File: s.file, Sample: s.sample, Tables: []TableNeed{}, Instead: []Instead{}}
	for i := range s.tpl.Tables {
		out.Tables = append(out.Tables, s.need(i))
	}
	main := out.Tables[0]
	out.Rows, out.From, out.To, out.Columns, out.Roles, out.Ask, out.Missing, out.Ready = main.Rows, main.From, main.To, main.Columns, main.Roles, main.Ask, main.Missing, main.Ready
	if len(out.Missing) > 0 {
		out.Instead = s.others(s.sheets[s.at[main.ID]].Table)
	}
	return out, ctx.Err()
}

// need says what was found for one table of the template.
func (s *session) need(i int) TableNeed {
	spec := s.spec(i)
	out := TableNeed{ID: spec.ID, Name: spec.Name, About: spec.About, Optional: i > 0, Columns: []Column{}, Roles: []Role{}, Ask: []Question{}, Missing: []Named{}, Unknown: []string{}, Said: map[string]string{}}
	n, ok := s.at[spec.ID]
	if !ok {
		return out
	}
	table, a := s.sheets[n].Table, s.found[spec.ID]
	out.Filled, out.File, out.Sheet, out.Rows = true, s.file, s.sheets[n].Name, len(table.Rows)
	if file, ok := s.more[n]; ok {
		out.Added, out.File = true, file
	}
	maps.Copy(out.Said, s.said[spec.ID])
	out.Unknown = unknown(table, a.Roles)
	samples := map[string][]string{}
	for i, c := range table.Columns {
		samples[c] = report.Samples(table, i, samplesShown)
		out.Columns = append(out.Columns, Column{c, list(samples[c])})
	}
	for _, id := range spec.Roles {
		r := Role{ID: id, Name: report.NameOf(id), Needed: spec.Asks(id), Column: a.Roles[id]}
		if l := samples[r.Column]; len(l) > 0 {
			r.Sample = l[0]
		}
		out.Roles = append(out.Roles, r)
	}
	for _, n := range a.Notices {
		// Only what the report stands on is worth a question. About the rest the page has a note.
		if n.Outcome == report.Ask && len(n.Choices) > 1 && (spec.Asks(n.Role) || slices.Contains(spec.Main, n.Role)) {
			out.Ask = append(out.Ask, question(n, table))
		}
	}
	for _, l := range spec.Missing(a.Roles) {
		out.Missing = append(out.Missing, Named{l[0], l.Names()})
	}
	out.From, out.To = report.Days(table, a.Roles["day"])
	out.Ready = len(out.Missing)+len(out.Ask) == 0
	return out
}

// unknown are the columns whose names say nothing to the app. Those it knows for something else are not among them.
func unknown(t report.Table, roles map[string]string) []string {
	out := []string{}
	for i, c := range t.Columns {
		known := false
		for _, column := range roles {
			known = known || column == c
		}
		if !known && len(report.Samples(t, i, 1)) > 0 {
			out = append(out, c)
		}
	}
	return out
}

func question(n report.Notice, t report.Table) Question {
	q := Question{Role: n.Role, Name: report.NameOf(n.Role), Choices: []Choice{}}
	for i, c := range n.Choices {
		x := Choice{Column: c.Column, Best: i == 0, Samples: []Sample{}}
		switch {
		case n.Check == "discount" && i == 0:
			x.Hint = lang.T("Có vẻ đã trừ giảm giá, nên chọn")
		case n.Check == "discount" && i == 1:
			x.Hint = lang.T("Có vẻ chưa trừ giảm giá")
		case n.Check == "tax" && i == 0:
			x.Hint = lang.T("Có vẻ đã gồm thuế, nên chọn")
		case n.Check == "tax" && i == 1:
			x.Hint = lang.T("Có vẻ chưa gồm thuế")
		}
		q.Choices = append(q.Choices, x)
	}
	for _, row := range report.TellingRows(t, n.Choices, samplesShown) {
		for i := range q.Choices {
			q.Choices[i].Samples = append(q.Choices[i].Samples, Sample{row.Label, row.Values[i]})
		}
	}
	return q
}

// others lists the templates of the app that the table is enough for, and behind them the one that takes every table.
func (s *session) others(table report.Table) []Instead {
	type fit struct {
		Instead
		score int
	}
	var out []fit
	for _, t := range report.Templates() {
		if t.ID == s.tpl.ID || t.ID == s.tpl.Base || t.ID == anyTable || len(t.Head) > 0 {
			continue
		}
		spec := t.Tables[0]
		a := spec.Assign(table, report.Choices{})
		if len(spec.Missing(a.Roles)) > 0 {
			continue
		}
		x := fit{Instead: Instead{Template: kept{Template: t, source: builtin}.card(), Fits: true, Has: []string{}}}
		for _, id := range spec.Roles {
			if a.Roles[id] == "" {
				continue
			}
			if x.score++; spec.Asks(id) {
				x.Has = append(x.Has, a.Roles[id])
			}
		}
		out = append(out, x)
	}
	slices.SortStableFunc(out, func(a, b fit) int { return b.score - a.score })
	var l []Instead
	for _, x := range out[:min(len(out), 2)] {
		l = append(l, x.Instead)
	}
	if t, ok := report.Find(anyTable); ok && s.tpl.ID != anyTable && s.tpl.Base != anyTable {
		l = append(l, Instead{Template: kept{Template: t, source: builtin}.card(), Has: []string{}})
	}
	return list(l)
}

// sheetNote says which sheet the report is made of when the file has more of them.
func (s *session) sheetNote() string {
	if s.sample || s.own < 2 {
		return ""
	}
	var used, left []string
	for n, x := range s.sheets[:s.own] {
		is := false
		for _, at := range s.at {
			is = is || at == n
		}
		if is {
			used = append(used, lang.T("«%s»", x.Name))
		} else {
			left = append(left, lang.T("«%s»", x.Name))
		}
	}
	if len(left) == 0 {
		return ""
	}
	more := ""
	if len(left) > mostNamed {
		left, more = left[:mostNamed], "…"
	}
	return lang.T("Số liệu lấy từ trang tính %s. Trang chưa dùng: %s.", strings.Join(used, ", "), strings.Join(left, ", ")+more)
}
