// Package report turns figures into one HTML file that opens offline: a report is a head and an ordered list of blocks, a template says which
// blocks to compute from a table and which few short texts a model writes, and the page is drawn by code.
package report

import (
	"encoding/json"
	"strings"

	"localai/internal/parsers"
)

// Report is the one structure every report has. Everything is optional: what is missing leaves no trace on the page.
type Report struct {
	Head    Head        `json:"head"`
	Blocks  []Block     `json:"blocks"`
	Notices []Notice    `json:"notices,omitempty"` // everything the checks found; most of it also stands under the block it is about
	Methods []Explained `json:"methods,omitempty"` // how the numbers on the page are computed
	Views   []View      `json:"views,omitempty"`   // the same report for other parts of the tables; the page then begins with a switch between them
}

// View is one choice of the switch of a page.
type View struct {
	Label  string `json:"label"`
	Report Report `json:"report"`
}

// Head is what stands above the blocks.
type Head struct {
	Title        string `json:"title,omitempty"`
	Subtitle     string `json:"subtitle,omitempty"`
	Organisation string `json:"organisation,omitempty"`
	Period       string `json:"period,omitempty"`
	Compare      string `json:"compare,omitempty"` // what the period is compared with
	PreparedBy   string `json:"prepared_by,omitempty"`
	Day          string `json:"day,omitempty"`   // 2026-12-24
	Facts        []Fact `json:"facts,omitempty"` // further lines, such as the place of a meeting
}

type Fact struct {
	Label string `json:"label"`
	Value string `json:"value"`
}

// The kinds of block.
const (
	KindFigures    = "figures"    // key figures, each with its change against an earlier period
	KindChart      = "chart"      // columns, lines or ranked bars
	KindShare      = "share"      // one whole split into parts
	KindAgeing     = "ageing"     // debts by how long they are overdue
	KindProgress   = "progress"   // what was reached against a plan
	KindPanels     = "panels"     // two measures of different units, one drawing above the other over the same time
	KindWaterfall  = "waterfall"  // how one amount becomes another, step by step
	KindWatch      = "watch"      // only in templates: groups that rose or fell most; on the page these are points
	KindTable      = "table"      // a table with totals and states
	KindPoints     = "points"     // highlights, risks, decisions
	KindTasks      = "tasks"      // things to do with a person and a day
	KindTimeline   = "timeline"   // what happens when
	KindText       = "text"       // paragraphs in a small Markdown
	KindNote       = "note"       // small print
	KindSignatures = "signatures" // who signs
)

// Block is one part of the page. Kind says which of the fields below are read.
type Block struct {
	Kind  string `json:"kind"`
	Title string `json:"title,omitempty"`
	Note  string `json:"note,omitempty"` // small print under the block, such as the rows that could not be read
	Half  bool   `json:"half,omitempty"` // shares a line with the next half block where the page is wide

	ID     string `json:"id,omitempty"`     // of the step it was made from
	Role   string `json:"role,omitempty"`   // what its labels are values of, so that the app can filter by one of them
	Split  string `json:"split,omitempty"`  // the same for the names of its series
	Detail bool   `json:"detail,omitempty"` // shows rows of the table as they are
	Key    []Item `json:"key,omitempty"`    // table, tasks: the rows that matter most, chosen from all of them

	// figures
	Figures []Figure `json:"figures,omitempty"`
	Compare string   `json:"compare,omitempty"` // what the earlier figures are of: "tháng 11/2026"

	// chart
	Form   string   `json:"form,omitempty"` // column, stack, mirror, line, calendar, bar, donut or tree
	Unit   string   `json:"unit,omitempty"` // of chart, share, ageing and progress: "đ", "%" or a word
	Labels []string `json:"labels,omitempty"`
	First  string   `json:"first,omitempty"` // calendar: the day of the first label, "2026-12-01"
	Series []Series `json:"series,omitempty"`
	Open   bool     `json:"open,omitempty"` // the last week or month is not over, so its values are not whole yet

	// share, ageing, progress
	Parts []Part `json:"parts,omitempty"`

	// table
	Trends  [][]Num  `json:"trends,omitempty"` // of each row, a small line in a column of its own
	TrendOf string   `json:"trend_of,omitempty"`
	Columns []Column `json:"columns,omitempty"`
	Rows    [][]any  `json:"rows,omitempty"`   // a cell is a text, a number, true, false or null; a day is "2026-12-31"
	Totals  []any    `json:"totals,omitempty"` // one cell per column, over all rows of the source
	Count   int      `json:"count,omitempty"`  // the rows of the source, when Rows or Items hold only the first of them

	// points, tasks, timeline
	Items []Item `json:"items,omitempty"`
	Tone  string `json:"tone,omitempty"` // of points without a tone of their own

	// text, note
	Text string `json:"text,omitempty"`

	// signatures
	Signers []Signer `json:"signers,omitempty"`
}

// Tones say whether something is good news.
const (
	Good    = "good"
	Bad     = "bad"
	Warn    = "warn"
	Neutral = "neutral"
)

// Figure is one key number, or a short text in its place.
type Figure struct {
	Label    string `json:"label,omitempty"`
	Value    Num    `json:"value,omitzero"`
	Text     string `json:"text,omitempty"` // shown when there is no value
	Unit     string `json:"unit,omitempty"`
	Previous Num    `json:"previous,omitzero"`
	UpIsBad  bool   `json:"up_is_bad,omitempty"` // a cost: more of it is bad news
	Neutral  bool   `json:"neutral,omitempty"`   // more of it is neither good nor bad news
	Hint     string `json:"hint,omitempty"`
	Trend    []Num  `json:"trend,omitempty"` // a small line under the figure
}

type Series struct {
	Name   string `json:"name,omitempty"`
	Values []Num  `json:"values"`
	Unit   string `json:"unit,omitempty"` // panels: each has its own
	Form   string `json:"form,omitempty"`
}

// Part is a slice of a whole, a bucket of debts, or a goal with what was reached.
type Part struct {
	Label  string `json:"label,omitempty"`
	Value  Num    `json:"value,omitzero"`
	Target Num    `json:"target,omitzero"` // progress only
	Group  string `json:"group,omitempty"` // tree: parts of one group have one colour
	Count  int    `json:"count,omitempty"` // how many rows are in it
	Total  bool   `json:"total,omitempty"` // waterfall: an amount to stand on, not a change
	Tone   string `json:"tone,omitempty"`  // ageing: neutral for what is not overdue
}

// The kinds of column.
const (
	ColText    = "text"
	ColNumber  = "number"
	ColMoney   = "money"
	ColPercent = "percent"
	ColDay     = "day"
	ColStatus  = "status" // a word drawn as a badge
	ColClass   = "class"  // A, B or C
)

type Column struct {
	Title string            `json:"title,omitempty"`
	Kind  string            `json:"kind,omitempty"`
	Sum   bool              `json:"sum,omitempty"`   // total it when Totals is not given and every row is there
	Tones map[string]string `json:"tones,omitempty"` // status: the tone of a word, when the usual reading is wrong
}

type Item struct {
	Text   string `json:"text,omitempty"`
	Detail string `json:"detail,omitempty"`
	Tone   string `json:"tone,omitempty"`
	Who    string `json:"who,omitempty"`
	Due    string `json:"due,omitempty"`  // a day, or words such as "thứ sáu tuần sau"
	Done   bool   `json:"done,omitempty"` // tasks
	When   string `json:"when,omitempty"` // timeline: a day or words
}

type Signer struct {
	Role string `json:"role,omitempty"`
	Name string `json:"name,omitempty"`
}

// Num is a number that may be missing.
type Num struct {
	V  float64
	OK bool
}

// N makes a number that is there.
func N(v float64) Num { return Num{V: v, OK: true} }

func (n Num) MarshalJSON() ([]byte, error) {
	if !n.OK {
		return []byte("null"), nil
	}
	return json.Marshal(n.V)
}

// UnmarshalJSON also takes a number written as people write it, "1.250.000 đ". Anything else is a missing number and never an error.
func (n *Num) UnmarshalJSON(b []byte) error {
	var v any
	if json.Unmarshal(b, &v) != nil {
		return nil
	}
	n.V, n.OK = number(v)
	return nil
}

// number reads a cell. A text is read the Vietnamese way first.
func number(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, x == x && x-x == 0 // neither NaN nor infinite
	case string:
		x = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(x), "%"))
		if f, ok := parsers.Number(x, parsers.CommaIsDot); ok {
			return f, true
		}
		if f, ok := parsers.Number(x, parsers.DotIsDot); ok {
			return f, true
		}
	}
	return 0, false
}

func parsersDay(s string) (string, bool) { return parsers.Day(s, false) }
