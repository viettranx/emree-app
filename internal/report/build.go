package report

import (
	"cmp"
	"maps"
	"regexp"
	"slices"
	"strings"
	"time"

	"localai/internal/lang"
)

// Input is what a report is built from.
type Input struct {
	Head    Head              // what the caller knows; the template and the tables fill in the rest
	Tables  map[string]Source // by the id of the template's table
	Fields  map[string]any    // the model's texts by the id or the title of the field: a text, or a list of texts or of records
	Today   string            // 2026-12-24: the day debts and tasks are measured against. Without it nothing is late or due, and no period depends on it
	Period  Period            // what is empty is taken from the template
	Compare string            // what a second table for the period before is of: "tháng 11/2026"
	Rows    int               // the most rows a table shows; 100 when zero

	Where    map[string][]string // only rows with one of these texts in a role
	NoDetail bool                // leaves out the blocks that show rows as they are
}

const usualRows = 100

type builder struct {
	t       Template
	in      Input
	today   time.Time
	sheets  map[string]*sheet
	earlier map[string]*sheet // the same tables for what the report is compared with
	lead    string            // the table that sets the period; empty when the report is about everything
	now     span              // the period, up to the last day with rows
	then    span              // what it is compared with, when there are rows for it
	latest  time.Time         // the last day of the lead table
	period  string
	compare string
	said    map[string]bool
	report  Report
	shown   []formula // the formulas of the block that is being made
}

// Build fills a template. It never fails: a block whose table, column or text is missing is left out, and rows that could not be read are counted in a note.
func Build(t Template, in Input) Report {
	t, in.Tables = t.For(in.Tables)
	return Read(t, in.Tables, in.Today).Build(t, in)
}

// Build makes the report of a book. The template may have other blocks than the one the book was read for, as long as Holds says so.
func (k *Book) Build(t Template, in Input) Report {
	b := k.builder(t, in)
	r := &b.report
	r.Head = in.Head
	r.Head.Title, r.Head.Period = cmp.Or(r.Head.Title, t.Title), b.period
	if r.Head.Day == "" && !b.today.IsZero() {
		r.Head.Day = b.today.Format(time.DateOnly)
	}
	for _, f := range t.Head {
		r.Head.Facts = append(r.Head.Facts, Fact{f.Label, strings.Join(b.lines(f.Field), ", ")})
	}
	r.Head.Facts = append(r.Head.Facts, b.onlyFacts()...)
	for _, step := range t.Blocks {
		if step.Hidden || b.in.NoDetail && step.detail() {
			continue
		}
		if block, ok := b.finished(step); ok {
			r.Blocks = append(r.Blocks, block)
		}
	}
	if len(r.Blocks) > 0 {
		b.notes() // what made a block go away is said at the foot
	}
	return r.clean()
}

// finished makes a block with its title and its notes. It is false when there is nothing to show.
func (b *builder) finished(step Step) (Block, bool) {
	b.shown = nil
	block, ok := b.block(step)
	if !ok {
		return block, false
	}
	block.Kind, block.ID, block.Half, block.Detail = cmp.Or(block.Kind, step.Kind), step.ID, step.Half, step.detail()
	if block.Title == "" {
		block.Title = step.Title
		if s := b.sheet(step.Table); s != nil {
			block.Title = s.title(step.Title, step.By)
		}
	}
	if _, any := block.clean(); !any { // its notes wait for a block that is shown
		return block, false
	}
	block.Note = add(block.Note, b.notes())
	b.explain()
	return block, true
}

// detail says whether a step shows rows of a table as they are.
func (s Step) detail() bool {
	return !s.ByModel() && (s.Kind == KindTable && len(s.By) == 0 || s.Kind == KindTasks || s.Kind == KindTimeline)
}

// ownColumns lists the columns a template reads by their own names.
func (t Template) ownColumns() (out []string) {
	keep := func(ids ...string) {
		for _, id := range ids {
			if id, _, _ = term(id); strings.HasPrefix(id, "@") && !slices.Contains(out, id) {
				out = append(out, id)
			}
		}
	}
	for _, step := range t.Blocks {
		keep(step.By...)
		keep(step.Split...)
		keep(step.Watch...)
		keep(step.Sort)
		for _, f := range step.Steps {
			keep(f.By...)
		}
		for _, m := range step.measures() {
			keep(m.Of...)
			keep(m.Role, strings.TrimPrefix(m.Where, "+"))
			for _, c := range m.Filter {
				keep(c.Field)
			}
		}
	}
	return out
}

// measures lists everything a step computes.
func (s Step) measures() []Measure {
	out := slices.Concat([]Measure{s.Measure}, s.Figures, s.Series, s.Columns)
	if s.Target != nil {
		out = append(out, *s.Target)
	}
	for _, f := range s.Steps {
		out = append(out, f.Measure)
	}
	return out
}

func (b *builder) sheet(id string) *sheet {
	if id == "" && len(b.t.Tables) > 0 {
		id = b.t.Tables[0].ID
	}
	return b.sheets[id]
}

// notes collects what has to be said by now, once: under the block, and all of it at the foot of the page.
func (b *builder) notes() string {
	var out []string
	for i, t := range b.t.Tables {
		for _, now := range []bool{true, false} {
			s := b.earlier[t.ID]
			if now {
				s = b.sheets[t.ID]
			}
			if s == nil || now && t.ID == Earlier {
				continue
			}
			for _, n := range s.told(!now) {
				if !now && n.Check != "unreadable_cells" { // the rest was said about this period
					continue
				}
				if now && i > 0 && n.Check != "unreadable_cells" && n.Check != "no_days" {
					n.Text = t.Name + ": " + n.Text
				}
				if !b.said[n.Text] {
					b.said[n.Text] = true
					out, b.report.Notices = append(out, n.Text), append(b.report.Notices, n)
				}
			}
		}
	}
	return strings.Join(out, " ")
}

// formula looks a measure up and remembers it for the foot of the page.
func (b *builder) formula(m Measure) formula {
	f := metrics().formula(m)
	b.shown = append(b.shown, f)
	return f
}

// explain lists how the metrics of a block are computed. A metric that is there already is not listed again.
func (b *builder) explain() {
	for _, f := range b.shown {
		if f.id == "" || b.said[f.id] {
			continue
		}
		b.said[f.id] = true
		b.report.Methods = append(b.report.Methods, Explained{f.Label, f.about + "."})
	}
}

// title writes the names of columns into a title: "Doanh thu theo {staff}".
func (s *sheet) title(title string, by List) string {
	for {
		a := strings.IndexByte(title, '{')
		z := strings.IndexByte(title, '}')
		if a < 0 || z < a {
			return title
		}
		role := title[a+1 : z]
		if role == "by" {
			role, _ = s.first(by)
		}
		title = title[:a] + small(s.names[role]) + title[z+1:]
	}
}

// isoDay is how some models write a day, whatever they were given.
var isoDay = regexp.MustCompile(`\b\d{4}-\d{2}-\d{2}\b`)

// lines returns the points of a field: the lines of a text, or the texts of a list.
func (b *builder) lines(field string) []string {
	v, ok := b.in.Fields[field]
	if !ok {
		for _, f := range b.t.Fields {
			if f.ID == field {
				if v, ok = b.in.Fields[f.Title]; !ok && f.Was != "" {
					v, ok = b.in.Fields[f.Was]
				}
				for _, title := range slices.Sorted(maps.Keys(b.in.Fields)) { // a workflow keeps the titles of the language it was made in
					if !ok && (lang.Same(title, f.Title) || f.Was != "" && lang.Same(title, f.Was)) {
						v, ok = b.in.Fields[title], true
					}
				}
			}
		}
	}
	var out []string
	keep := func(s string) {
		s = strings.TrimSpace(s)
		for _, mark := range []string{"- ", "* ", "• ", "– "} {
			s = strings.TrimPrefix(s, mark)
		}
		if s = strings.TrimSpace(s); s != "" && !unknown(s) {
			out = append(out, isoDay.ReplaceAllStringFunc(s, func(d string) string { return Day(d) }))
		}
	}
	switch x := v.(type) {
	case string:
		for l := range strings.Lines(x) {
			keep(l)
		}
	case []string:
		for _, l := range x {
			keep(l)
		}
	case []any:
		for _, item := range x {
			switch y := item.(type) {
			case string:
				keep(y)
			case map[string]any: // a record of a group: its texts in the order of their names
				var parts []string
				for _, k := range slices.Sorted(maps.Keys(y)) {
					if t, isText := y[k].(string); isText && strings.TrimSpace(t) != "" {
						parts = append(parts, strings.TrimSpace(t))
					}
				}
				keep(strings.Join(parts, " – "))
			}
		}
	}
	return out
}

// written makes the blocks whose words come from the model or the caller.
func (b *builder) written(step Step) (Block, bool) {
	lines := b.lines(step.Field)
	switch step.Kind {
	case KindText, KindNote:
		return Block{Text: strings.Join(lines, "\n\n")}, true
	case KindPoints, KindTasks, KindTimeline:
		out := Block{Tone: step.Tone}
		for _, l := range lines {
			out.Items = append(out.Items, Item{Text: l})
		}
		return out, true
	case KindSignatures:
		var out Block
		for _, f := range step.Signers {
			name := strings.Join(b.lines(f.Field), ", ")
			if f.Field == "prepared_by" {
				name = b.in.Head.PreparedBy
			}
			out.Signers = append(out.Signers, Signer{Role: f.Label, Name: name})
		}
		return out, true
	}
	return Block{}, false
}
