package report

import (
	"embed"
	"encoding/json"
	"slices"
	"sync"

	"localai/internal/flow"
	"localai/internal/lang"
)

// Format is the version of the template files this program reads.
const Format = 1

// Template describes a kind of report as data: the tables it reads, the few short texts a model writes, and the blocks in their order.
// A block with a Field is written by the model; every other block is computed from a table by code.
type Template struct {
	Format int         `json:"format"`
	ID     string      `json:"id"`
	Name   string      `json:"name"`
	About  string      `json:"about"`
	Icon   string      `json:"icon,omitempty"`  // of its card in the app
	Needs  []string    `json:"needs,omitempty"` // what the card says about the file, in words
	Wants  []string    `json:"wants,omitempty"`
	Base   string      `json:"base,omitempty"` // an own copy: the built-in template it was made from
	Title  string      `json:"title"`          // of the report, when the caller gives none
	Tables []TableSpec `json:"tables"`
	Period *Period     `json:"period,omitempty"` // without it the report is about everything in the tables
	Fields []Field     `json:"fields"`
	Head   []FactStep  `json:"head,omitempty"`
	Blocks []Step      `json:"blocks"`

	Auto    bool     `json:"auto,omitempty"`    // the blocks are chosen for each table by For
	Accent  string   `json:"accent,omitempty"`  // the colour of the page, when it is not the usual one
	Filters []string `json:"filters,omitempty"` // roles offered as filters; when empty every column that suits
	Switch  string   `json:"switch,omitempty"`  // a saved page can be switched by this role, or by "period"
}

// TableSpec is a table a template can read. None is required: blocks whose table is missing are left out.
type TableSpec struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	About    string   `json:"about,omitempty"`
	Roles    []string `json:"roles"`              // by their ids in the dictionary; when two fit a column equally well the first one gets it
	Main     []string `json:"main,omitempty"`     // the report is about these; a table needs at least one of them
	Needs    []List   `json:"needs,omitempty"`    // each of these must have a column, or one of several; one of Main when empty
	Words    []string `json:"words,omitempty"`    // roles that may hold words in place of a number or a day: "thứ sáu tuần sau"
	Snapshot bool     `json:"snapshot,omitempty"` // how things stand at one moment: never cut to a period
}

// Field is a short text the model writes, in the form the extraction node takes its fields.
// A text may hold several points, one on each line.
type Field struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Kind  string `json:"kind"`
	About string `json:"about,omitempty"`
	Free  bool   `json:"free,omitempty"`
	Was   string `json:"was,omitempty"` // an earlier title, under which copies of a workflow still hand it over
}

// Listed says whether a field is shown as separate points, so that whoever writes it must keep them apart.
func (t Template) Listed(field string) bool {
	return slices.ContainsFunc(t.Blocks, func(s Step) bool {
		return s.Field == field && (s.Kind == KindPoints || s.Kind == KindTasks || s.Kind == KindTimeline)
	})
}

// FactStep puts a field into the head of the report.
type FactStep struct {
	Label string `json:"label"`
	Field string `json:"field"`
}

// List is one id or several of which the first that has a column counts: "day" or ["product", "category"].
type List []string

// UnmarshalJSON takes one text for a list of one.
func (l *List) UnmarshalJSON(b []byte) error {
	var one string
	if json.Unmarshal(b, &one) == nil {
		if *l = nil; one != "" {
			*l = List{one}
		}
		return nil
	}
	return json.Unmarshal(b, (*[]string)(l))
}

// Step makes one block. In a title, {role} stands for the name of the column that has the role, and {by} for the one the block is grouped by.
// The conditions of a step choose the rows of the whole block.
type Step struct {
	ID     string `json:"id,omitempty"` // names a block of an own template while it is edited
	Hidden bool   `json:"hidden,omitempty"`
	Named  bool   `json:"named,omitempty"` // the person wrote the title: it stays when the content becomes another one

	Kind  string `json:"kind"`
	Title string `json:"title,omitempty"`
	Half  bool   `json:"half,omitempty"`
	Tone  string `json:"tone,omitempty"`
	Field string `json:"field,omitempty"` // the model's text; without it the block is computed
	Table string `json:"table,omitempty"` // the first table of the template when empty

	Figures []Measure `json:"figures,omitempty"`

	Measure            // chart, share, ageing, progress: what is computed
	Form    string     `json:"form,omitempty"`    // chart: column, stack, line, bar, or the one that suits when empty; share: a strip when empty, or donut
	By      List       `json:"by,omitempty"`      // the role to group by; a day is grouped by the grain
	Grain   string     `json:"grain,omitempty"`   // day, week, month, quarter, year, weekday or hour; when empty the one that gives a readable number of points
	Split   List       `json:"split,omitempty"`   // chart: a second role, one series for each of its largest values
	History bool       `json:"history,omitempty"` // chart, panels over time: the last twelve weeks or months up to the end of the period, not the period alone
	Top     int        `json:"top,omitempty"`     // the largest groups; the others become one
	Running bool       `json:"running,omitempty"` // each point adds to the one before
	Series  []Measure  `json:"series,omitempty"`  // several measures in one chart
	Target  *Measure   `json:"target,omitempty"`  // progress: the plan
	Edges   []int      `json:"edges,omitempty"`   // ageing: the days where a bucket ends
	Watch   []string   `json:"watch,omitempty"`   // watch: the roles whose groups are looked at
	Steps   []Fall     `json:"steps,omitempty"`   // waterfall: the amounts from the first to the last; without them the change of a measure by group
	Columns []Measure  `json:"columns,omitempty"` // table
	Classes bool       `json:"classes,omitempty"` // table of groups: what has been reached so far in percent, and the group A, B or C
	Share   bool       `json:"share,omitempty"`   // table of groups: a column with each group's part of the whole
	Sort    string     `json:"sort,omitempty"`    // table of rows: a role, with a minus for the largest first
	Limit   int        `json:"limit,omitempty"`
	Signers []FactStep `json:"signers,omitempty"`
}

// Fall is one step of a waterfall: an amount that is added, one that is taken away, or a total to stand on.
type Fall struct {
	Measure
	Total bool `json:"total,omitempty"`
	Down  bool `json:"down,omitempty"`
	Taken bool `json:"taken,omitempty"` // only when the amounts turned out to have the discount taken off already
	By    List `json:"by,omitempty"`    // one step for each of the largest groups
}

// Measure is one computed number, or one column of a table. It is a metric of the library, or written out here.
// Where a role is expected, "@Phí ship" is a column by its own name.
type Measure struct {
	Metric string           `json:"metric,omitempty"` // the id of a metric; label, unit and kind may be given besides, and further conditions
	Label  string           `json:"label,omitempty"`
	Op     string           `json:"op,omitempty"`      // sum (when empty), count, avg, min, max, median, last, distinct, distinct_new, distinct_repeat, latest_day, row, div or sub
	Of     []string         `json:"of,omitempty"`      // roles to add up in each row; "-paid" takes away, "paid?" may be missing
	Role   string           `json:"role,omitempty"`    // distinct: the role to count, and with a question mark the rows are counted when it is missing; table of rows: the role to show
	A      string           `json:"a,omitempty"`       // div, sub: the ids of two metrics
	B      string           `json:"b,omitempty"`       //
	BTable string           `json:"b_table,omitempty"` // the table B is computed from, when it is another one
	Scale  float64          `json:"scale,omitempty"`   // div, sub: times this; 1 when empty
	Days   bool             `json:"days,omitempty"`    // div: times the days of the period of B
	Where  string           `json:"where,omitempty"`   // only rows in a state: done, open, doing, late, soon, owed, overdue, due_soon, sold, cancelled, returned, occupied, low, out, or "+role" for a role above zero
	Filter []flow.Condition `json:"filter,omitempty"`  // only rows whose roles meet the conditions; the field is a role
	Latest bool             `json:"latest,omitempty"`  // only the rows of the latest day: a stock is not added up over days
	Calc   string           `json:"calc,omitempty"`    // table of rows: due_state or task_state
	Unit   string           `json:"unit,omitempty"`    // "none" takes away the unit of a metric
	Kind   string           `json:"kind,omitempty"`    // of a column
	Table  string           `json:"table,omitempty"`   // a figure may read another table than its block

	Compare string `json:"compare,omitempty"` // of a figure: "before" sets it against the earlier period, as metrics do unless this is "none"
	Trend   bool   `json:"trend,omitempty"`   // a figure, or each row of a table of groups, with a small line of the last months
	UpIsBad bool   `json:"up_is_bad,omitempty"`
	Sum     bool   `json:"sum,omitempty"` // total the column
}

// ByModel says whether the model writes this block.
func (s Step) ByModel() bool { return s.Field != "" }

// Earlier is the id of the table that holds the period before. It has the roles of the template's first table.
const Earlier = "previous"

//go:embed templates/*.json
var files embed.FS

var loaded = sync.OnceValue(func() []Template {
	names, err := files.ReadDir("templates")
	if err != nil {
		panic(err)
	}
	var list []Template
	for _, n := range names {
		raw, err := files.ReadFile("templates/" + n.Name())
		if err != nil {
			panic(err)
		}
		t, err := decodeTemplate(raw)
		if err != nil { // a mistake of ours
			panic(n.Name() + ": " + err.Error())
		}
		list = append(list, t)
	}
	return list
})

// Templates returns the templates that come with the app, in the order they are offered and in the language of the app.
func Templates() []Template {
	list := Originals()
	for i, t := range list {
		list[i] = t.spoken()
	}
	return list
}

// Originals returns the same templates as they are in the files, in Vietnamese. A list that is made when the program starts, and one that is
// compared with what was kept before, must not depend on the language.
func Originals() []Template { return slices.Clone(loaded()) }

// Find returns a template by its id, in the language of the app.
func Find(id string) (Template, bool) {
	t, ok := Original(id)
	return t.spoken(), ok
}

// Original is Find for a template as it is in its file.
func Original(id string) (Template, bool) {
	for _, t := range loaded() {
		if t.ID == id {
			return t, true
		}
	}
	return Template{}, false
}

// own looks up a text of a template or of a metric. A few of their words mean something else in other parts of the app.
func own(text string) string { return lang.As("report", text) }

// spoken puts a template of the app into its language. Units stay as they are, because the way they are written depends on the number before them.
// The titles of fields are looked up as everywhere else: workflows give the texts under them.
func (t Template) spoken() Template {
	if !lang.IsEnglish() {
		return t
	}
	each := func(list []string) []string {
		out := slices.Clone(list)
		for i, x := range out {
			out[i] = own(x)
		}
		return out
	}
	labels := func(list []FactStep) []FactStep {
		out := slices.Clone(list)
		for i, x := range out {
			out[i].Label = own(x.Label)
		}
		return out
	}
	measures := func(list []Measure) []Measure {
		out := slices.Clone(list)
		for i, m := range out {
			out[i].Label = own(m.Label)
		}
		return out
	}
	t.Name, t.About, t.Title, t.Needs, t.Wants, t.Head = lang.T(t.Name), own(t.About), own(t.Title), each(t.Needs), each(t.Wants), labels(t.Head)
	t.Tables, t.Fields, t.Blocks = slices.Clone(t.Tables), slices.Clone(t.Fields), slices.Clone(t.Blocks)
	for i, s := range t.Tables {
		t.Tables[i].Name, t.Tables[i].About = own(s.Name), own(s.About)
	}
	for i, f := range t.Fields {
		t.Fields[i].Title, t.Fields[i].About = lang.T(f.Title), own(f.About)
	}
	for i, s := range t.Blocks {
		s.Title, s.Label, s.Signers = own(s.Title), own(s.Label), labels(s.Signers)
		s.Figures, s.Series, s.Columns = measures(s.Figures), measures(s.Series), measures(s.Columns)
		if s.Target != nil {
			target := *s.Target
			target.Label = own(target.Label)
			s.Target = &target
		}
		s.Steps = slices.Clone(s.Steps)
		for k, f := range s.Steps {
			s.Steps[k].Label = own(f.Label)
		}
		t.Blocks[i] = s
	}
	return t
}
