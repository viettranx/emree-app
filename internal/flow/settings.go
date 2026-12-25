package flow

import (
	"bytes"
	"encoding/json"
	"math"
	"regexp"
	"slices"
	"strings"

	"localai/internal/lang"
)

// Setting is one row in the panel of a node.
type Setting struct {
	ID       string            `json:"id"`
	Title    string            `json:"title_vi"`
	Hint     string            `json:"hint_vi,omitempty"`
	Advanced bool              `json:"advanced,omitempty"`
	Control  string            `json:"control"`
	Default  any               `json:"default,omitempty"`
	English  any               `json:"-"` // the default when the app speaks English, where that is another choice
	Required bool              `json:"required,omitempty"`
	Portable bool              `json:"portable,omitempty"` // may be fed by a wire into the port with its id
	Min      *float64          `json:"min,omitempty"`
	Max      *float64          `json:"max,omitempty"` // for texts the most letters, for rows the most rows
	Whole    bool              `json:"whole,omitempty"`
	Unit     string            `json:"unit_vi,omitempty"`
	Options  []Option          `json:"options,omitempty"`
	ShowIf   map[string]string `json:"show_if,omitempty"` // other settings and the value they must have

	More func() []Option           `json:"-"` // further options that come and go while the app runs, such as what the person made
	Body func(value string) string `json:"-"` // what an option of More stands for: a call gets it as a text setting with "_body" behind the id, so another content is another call
}

// choices are the options there are now, in the language of the app. What More gives may be named by the person and stays as it is.
func (s *Setting) choices() []Option {
	if s.More == nil {
		return lang.Data(s.Options)
	}
	return slices.Concat(lang.Data(s.Options), s.More())
}

// Option is a choice in a list.
type Option struct {
	ID    string `json:"id"`
	Title string `json:"title_vi"`
}

// The controls that exist. Each reads its own shape of value.
const (
	CtlText       = "text"
	CtlTextarea   = "textarea"
	CtlPrompt     = "prompt" // a list of Segment
	CtlNumber     = "number"
	CtlToggle     = "toggle"
	CtlSelect     = "select"
	CtlSegmented  = "segmented"
	CtlRows       = "rows"       // a list of texts
	CtlFields     = "fields"     // a list of Field
	CtlConditions = "conditions" // a list of Condition
	CtlScalar     = "scalar"     // a text, a number or yes and no
	CtlSlider     = "slider"     // a number between Min and Max
	CtlMulti      = "multi"      // a list of options
	CtlModel      = "model"      // the id of a model; empty: the usual one for the role of the node
	CtlShape      = "shape"      // a list of Field that a model fills in; these can also be groups
	CtlColumns    = "columns"    // a list of names of columns
	CtlPairs      = "pairs"      // a list of Pair
	CtlSorts      = "sorts"      // a list of Sort
	CtlSums       = "sums"       // a list of Sum
	CtlCalc       = "calc"       // one Calc
)

// portKinds are the controls whose value may come through a wire, and what they take.
var portKinds = map[string]Kind{CtlText: Text, CtlTextarea: Text, CtlPrompt: Text, CtlSelect: Text, CtlSegmented: Text, CtlNumber: Number, CtlSlider: Number, CtlToggle: Bool, CtlColumns: Text, CtlPairs: Text, CtlSums: Text}

// wired turns a text that came through a wire into the value of a setting for columns. People write the names of columns with commas or line breaks between them,
// "a = b" for a column with another name in the second table, and only the name for a sum.
func (s *Setting) wired(text string) (json.RawMessage, bool) {
	var names []string
	var pairs []Pair
	var sums []Sum
	for _, n := range strings.FieldsFunc(text, func(r rune) bool { return strings.ContainsRune("\n,;", r) }) {
		if n = strings.TrimSpace(n); n == "" {
			continue
		}
		from, to, two := strings.Cut(n, "=")
		if from, to = strings.TrimSpace(from), strings.TrimSpace(to); !two {
			to = from
		}
		names, pairs, sums = append(names, n), append(pairs, Pair{from, to}), append(sums, Sum{Op: "sum", Column: n})
	}
	switch s.Control {
	case CtlColumns:
		return must(names), true
	case CtlPairs:
		return must(pairs), true
	case CtlSums:
		return must(sums), true
	}
	return nil, false
}

const (
	maxText = 200_000 // letters in a setting without its own limit
	maxRows = 200
)

// Segment is a piece of a text with variables: Text, the value of the port Var, the Field of a record, or something the app fills in.
type Segment struct {
	Text   string `json:"text,omitempty"`
	Var    string `json:"var,omitempty"` // a port that exists because it is named here; it starts with "v_"
	Field  string `json:"field,omitempty"`
	Auto   string `json:"auto,omitempty"` // date, month or index
	Label  string `json:"label,omitempty"`
	Format string `json:"format,omitempty"` // empty, upper, date or number
	Empty  string `json:"empty,omitempty"`  // what stands there when there is no value
}

func (s Segment) isText() bool { return s.Var == "" && s.Field == "" && s.Auto == "" }

// Field is something the person fills in.
type Field struct {
	ID       string   `json:"id"`
	Title    string   `json:"title"`
	Kind     string   `json:"kind"` // text, number, bool, date or choice; in a shape also money and group
	Required bool     `json:"required,omitempty"`
	Options  []string `json:"options,omitempty"`
	About    string   `json:"about,omitempty"`  // more words for the model
	Free     bool     `json:"free,omitempty"`   // a text in the model's own words, of which only the numbers must be in the source
	Fields   []Field  `json:"fields,omitempty"` // of a group: the parts of each row
}

// Pair ties one name to another: a column to its new name, a column of one table to that of another, or a word to its translation.
type Pair struct {
	From string `json:"from"`
	To   string `json:"to"`
}

// Sort is a column to put rows in order by.
type Sort struct {
	Column string `json:"column"`
	Desc   bool   `json:"desc,omitempty"`
}

// Sum works out one number for each group of rows.
type Sum struct {
	Op     string `json:"op"` // sum, count, avg, max or min
	Column string `json:"column"`
	Name   string `json:"name,omitempty"` // of the new column
}

// Calc is a calculation with two columns, or a column and a number.
type Calc struct {
	Left  Term   `json:"left"`
	Op    string `json:"op"` // add, sub, mul, div, percent or join
	Right Term   `json:"right"`
}

// Term is a column or a number.
type Term struct {
	Column string   `json:"column,omitempty"`
	Number *float64 `json:"number,omitempty"`
}

// Named says whether the term is exactly one of the two.
func (t Term) Named() bool { return (t.Column != "") != (t.Number != nil) }

var varShape = regexp.MustCompile(`^v_[A-Za-z0-9_-]{1,60}$`)

func list[T any](ok func(T) bool) func(*Setting, json.RawMessage) bool {
	return func(s *Setting, raw json.RawMessage) bool {
		var l []T
		return json.Unmarshal(raw, &l) == nil && len(l) <= s.most(maxRows) && !slices.ContainsFunc(l, func(x T) bool { return !ok(x) })
	}
}

func words(s *Setting, raw json.RawMessage) bool {
	v, ok := NewValue(Text, raw)
	return ok && len([]rune(v.Text())) <= s.most(maxText)
}

func option(s *Setting, raw json.RawMessage) bool {
	var v string
	return json.Unmarshal(raw, &v) == nil && slices.ContainsFunc(s.choices(), func(o Option) bool { return o.ID == v })
}

var controls = map[string]func(s *Setting, raw json.RawMessage) bool{
	CtlText:      words,
	CtlTextarea:  words,
	CtlSelect:    option,
	CtlSegmented: option,
	CtlNumber:    amount,
	CtlSlider:    amount,
	CtlModel:     func(_ *Setting, raw json.RawMessage) bool { return words(&Setting{Max: new(200.0)}, raw) },
	CtlMulti: func(s *Setting, raw json.RawMessage) bool {
		return list(func(id string) bool { return option(s, must(id)) })(s, raw)
	},
	CtlColumns: list(short),
	CtlPairs:   list(func(p Pair) bool { return short(p.From) && len([]rune(p.To)) <= maxLabel }),
	CtlSorts:   list(func(x Sort) bool { return short(x.Column) }),
	CtlSums: list(func(x Sum) bool {
		return slices.Contains([]string{"sum", "count", "avg", "max", "min"}, x.Op) && short(x.Column) && len([]rune(x.Name)) <= maxLabel
	}),
	CtlCalc: func(_ *Setting, raw json.RawMessage) bool {
		var c Calc
		return json.Unmarshal(raw, &c) == nil && c.Left.Named() && c.Right.Named() && slices.Contains([]string{"add", "sub", "mul", "div", "percent", "join"}, c.Op)
	},
	CtlShape: func(s *Setting, raw json.RawMessage) bool {
		var l []Field
		return json.Unmarshal(raw, &l) == nil && len(l) <= s.most(maxShape) && fillable(l, true)
	},
	CtlToggle: func(_ *Setting, raw json.RawMessage) bool { _, ok := NewValue(Bool, raw); return ok },
	CtlScalar: func(_ *Setting, raw json.RawMessage) bool { return scalar(raw) && len(raw) <= maxText },
	CtlPrompt: func(s *Setting, raw json.RawMessage) bool {
		n := 0
		return list(func(g Segment) bool {
			n += len([]rune(g.Text))
			return n <= s.most(maxText) && (g.Var == "" || varShape.MatchString(g.Var)) && slices.Contains([]string{"", "date", "month", "index"}, g.Auto) && slices.Contains([]string{"", "upper", "date", "number"}, g.Format)
		})(&Setting{}, raw)
	},
	CtlRows: list(func(s string) bool { return len([]rune(s)) <= 1000 }),
	CtlFields: func(s *Setting, raw json.RawMessage) bool {
		seen := map[string]bool{}
		return list(func(f Field) bool {
			ok := idShape.MatchString(f.ID) && !seen[f.ID] && f.Title != "" && slices.Contains([]string{"text", "number", "bool", "date", "choice"}, f.Kind) && (f.Kind == "choice") == (len(f.Options) > 0)
			seen[f.ID] = true
			return ok
		})(s, raw)
	},
	CtlConditions: list(func(c Condition) bool {
		return slices.Contains([]string{"eq", "ne", "gt", "lt", "contains", "empty"}, c.Op) && (c.Op == "empty" || scalar(c.Value))
	}),
}

const (
	maxLabel = 200 // letters of a name
	maxShape = 40  // fields of a record
)

func short(s string) bool { return s != "" && len([]rune(s)) <= maxLabel }

func amount(s *Setting, raw json.RawMessage) bool {
	v, ok := NewValue(Number, raw)
	var n float64
	return ok && v.Into(&n) == nil && (s.Min == nil || n >= *s.Min) && (s.Max == nil || n <= *s.Max) && (!s.Whole || n == math.Trunc(n))
}

// fillable checks the fields of a shape. Their titles are the names in the record, so each one can only be there once.
func fillable(list []Field, groups bool) bool {
	seen := map[string]bool{}
	for _, f := range list {
		ok := short(f.Title) && !seen[f.Title] && len([]rune(f.About)) <= 1000 && (f.Kind == "choice") == (len(f.Options) > 0) && len(f.Options) <= maxRows && (f.Kind == "group") == (len(f.Fields) > 0) && !slices.ContainsFunc(f.Options, func(o string) bool { return !short(o) })
		seen[f.Title] = true
		if !ok || !slices.Contains([]string{"text", "number", "money", "bool", "date", "choice", "group"}, f.Kind) || f.Kind == "group" && (!groups || len(f.Fields) > maxShape || !fillable(f.Fields, false)) {
			return false
		}
	}
	return true
}

func scalar(raw json.RawMessage) bool {
	for _, k := range []Kind{Text, Number, Bool} {
		if _, ok := NewValue(k, raw); ok {
			return true
		}
	}
	return false
}

func (s *Setting) most(otherwise int) int {
	if s.Max != nil {
		return int(*s.Max)
	}
	return otherwise
}

// def is the default as JSON, in the language of the app; nil when there is none.
func (s *Setting) def() json.RawMessage {
	d := s.start()
	if d == nil {
		return nil
	}
	return must(d)
}

func (s *Setting) start() any {
	if lang.IsEnglish() && s.English != nil {
		return s.English
	}
	return lang.Data(s.Default)
}

func empty(raw json.RawMessage) bool {
	raw = bytes.TrimSpace(raw)
	return len(raw) == 0 || slices.Contains([]string{"null", `""`, "[]"}, string(raw))
}

// check returns why a value does not suit the setting. An empty value is right here; whether one is needed is another question.
func (s *Setting) check(raw json.RawMessage) *Failure {
	if empty(raw) || controls[s.Control](s, raw) {
		return nil
	}
	return Fail("setting_invalid", "port", lang.T(s.Title))
}

// Suits says whether a value may stand in this setting.
func (s *Setting) Suits(raw json.RawMessage) bool { return s.check(raw) == nil }

// Shown says whether the setting counts beside these others. One that is not shown keeps its default.
func (s *Setting) Shown(all Settings) bool { return shown(s, all) }

// Settings are the checked values of one node, with the defaults filled in. A setting without a value is not in it.
type Settings map[string]json.RawMessage

func get[T any](s Settings, id string) (v T) {
	_ = json.Unmarshal(s[id], &v) // checked before; nothing stays the zero value
	return v
}

func (s Settings) Text(id string) string            { return get[string](s, id) }
func (s Settings) Number(id string) float64         { return get[float64](s, id) }
func (s Settings) On(id string) bool                { return get[bool](s, id) }
func (s Settings) Rows(id string) []string          { return get[[]string](s, id) }
func (s Settings) Fields(id string) []Field         { return get[[]Field](s, id) }
func (s Settings) Segments(id string) []Segment     { return get[[]Segment](s, id) }
func (s Settings) Pairs(id string) []Pair           { return get[[]Pair](s, id) }
func (s Settings) Sorts(id string) []Sort           { return get[[]Sort](s, id) }
func (s Settings) Sums(id string) []Sum             { return get[[]Sum](s, id) }
func (s Settings) Calc(id string) Calc              { return get[Calc](s, id) }
func (s Settings) Conditions(id string) []Condition { return get[[]Condition](s, id) }

// Has says whether a setting has a value.
func (s Settings) Has(id string) bool { return !empty(s[id]) }

func shown(s *Setting, all Settings) bool {
	for id, want := range s.ShowIf {
		if v := all[id]; !bytes.Equal(v, must(want)) && string(v) != want {
			return false
		}
	}
	return true
}

// resolve fills in defaults and checks every value. A setting that is not shown keeps its default, whatever the file says.
func (d *Definition) resolve(params map[string]json.RawMessage) (Settings, []*Failure) {
	out, bad := Settings{}, []*Failure(nil)
	for i := range d.Settings { // a setting may only depend on ones above it
		s := &d.Settings[i]
		raw, given := params[s.ID]
		always := slices.Contains([]string{CtlNumber, CtlSlider, CtlToggle, CtlSelect, CtlSegmented}, s.Control) // an empty text can be meant, an empty number cannot
		if !given || !shown(s, out) || always && empty(raw) {
			raw = s.def()
		}
		if f := s.check(raw); f != nil {
			f.Values["setting"] = s.ID
			bad, raw = append(bad, f), s.def()
		}
		if !empty(raw) {
			out[s.ID] = must(raw)
		}
	}
	return out, bad
}

func (d *Definition) setting(id string) *Setting {
	for i := range d.Settings {
		if d.Settings[i].ID == id {
			return &d.Settings[i]
		}
	}
	return nil
}
