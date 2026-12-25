package report

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"

	"localai/internal/lang"
	"localai/internal/parsers"
)

// The kinds of a role. They say what a cell must look like, and how a column is drawn.
const (
	isMoney   = "money"
	isNumber  = "number"
	isPercent = "percent"
	isDate    = "date"
	isText    = "text"
	isCode    = "code" // a name that may consist of digits, such as an order number
	isStatus  = "status"
)

func numeric(kind string) bool { return kind == isMoney || kind == isNumber || kind == isPercent }

// Role is a meaning a column can have. There is one dictionary of them, so that a word means the same in every template.
type Role struct {
	ID    string   `json:"id"`
	Name  string   `json:"name"`
	Kind  string   `json:"kind"`
	About string   `json:"about,omitempty"`
	Names []string `json:"names,omitempty"` // other names people give the column, the likeliest first
	En    []string `json:"en,omitempty"`    // the same in English. Every name is known whatever the language of the app is
	Not   []string `json:"not,omitempty"`   // words in a name that speak against the role
	From  []Rule   `json:"from,omitempty"`  // how to work it out when no column has it; the first rule that can be used counts
}

// Rule works one role out from others, row by row. The operations are a closed list.
type Rule struct {
	Op string `json:"op"` // same, times, minus, days, hour or weekday
	A  string `json:"a"`
	B  string `json:"b,omitempty"` // with a question mark it may be missing
}

var ruleOps = []string{"same", "times", "minus", "days", "hour", "weekday"}

// Profile is an export of a known program. Confirmed is set only after a look at a real file: the names of the others are known from
// pages or from memory, so they help to choose and never outweigh what is in the cells.
type Profile struct {
	ID        string            `json:"id"`
	Name      string            `json:"name"`
	Confirmed bool              `json:"confirmed"`
	Source    string            `json:"source"`  // file, page or memory: where the names come from
	Headers   []string          `json:"headers"` // all of these together tell the export from others
	Roles     map[string]string `json:"roles"`   // column to role
}

type dictionary struct {
	Roles    []Role    `json:"roles"`
	Profiles []Profile `json:"profiles"`
	at       map[string]int
	names    [][]nameForm // of each role: its name, its other names, and the English ones
	not      [][]string
}

// nameForm is a name in the two forms it is compared in: without accents, because many files have none, and with them,
// because "thuế" and "thuê" are different words.
type nameForm struct {
	plain, accented string
	own             bool // the name the app itself uses, in one of its languages
}

//go:embed roles.json
var rolesFile []byte

var roles = sync.OnceValue(func() *dictionary {
	d, err := newDictionary(rolesFile)
	if err != nil {
		panic(err) // the file is ours
	}
	return d
})

func strict(raw []byte, into any) error {
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	return d.Decode(into)
}

func newDictionary(raw []byte) (*dictionary, error) {
	d := &dictionary{at: map[string]int{}}
	if err := strict(raw, d); err != nil {
		return nil, err
	}
	kinds := []string{isMoney, isNumber, isPercent, isDate, isText, isCode, isStatus}
	for i, r := range d.Roles {
		if _, twice := d.at[r.ID]; twice || r.ID == "" || r.Name == "" || !slices.Contains(kinds, r.Kind) {
			return nil, fmt.Errorf("role %q: no name, an unknown kind, or there twice", r.ID)
		}
		d.at[r.ID] = i
		var forms []nameForm
		for _, n := range slices.Concat([]string{r.Name}, r.Names, []string{lang.ToEnglish("column", r.Name)}, r.En) {
			forms = append(forms, formOf(n))
		}
		forms[0].own, forms[1+len(r.Names)].own = true, true
		var not []string
		for _, n := range r.Not {
			not = append(not, plainName(n))
		}
		d.names, d.not = append(d.names, forms), append(d.not, not)
	}
	known := func(id string) bool { _, ok := d.at[strings.TrimSuffix(id, "?")]; return ok }
	for _, r := range d.Roles {
		for _, f := range r.From {
			if !slices.Contains(ruleOps, f.Op) || !known(f.A) || f.B != "" && !known(f.B) {
				return nil, fmt.Errorf("role %q: a rule nobody knows", r.ID)
			}
		}
	}
	for _, p := range d.Profiles {
		if len(p.Headers) < 3 {
			return nil, fmt.Errorf("profile %q: too few headers to tell it from other files", p.ID)
		}
		for _, id := range p.Roles {
			if !known(id) {
				return nil, errors.New("profile " + p.ID + ": unknown role " + id)
			}
		}
	}
	return d, nil
}

// RoleOf returns a role of the dictionary, with its name in the language of the app.
func RoleOf(id string) (Role, bool) {
	r, ok := roleAt(id)
	r.Name = lang.As("column", r.Name)
	if r.About != "" {
		r.About = lang.T(r.About)
	}
	return r, ok
}

// roleAt is RoleOf without the language.
func roleAt(id string) (Role, bool) {
	d := roles()
	i, ok := d.at[id]
	if !ok {
		return Role{}, false
	}
	return d.Roles[i], true
}

func kindOf(role string) string {
	r, _ := roleAt(role)
	return r.Kind
}

// Role finds a role by what the person calls it. The roles the table is read for go first, because a word such as "Kế hoạch" has several meanings.
func (t TableSpec) Role(name string) (string, bool) {
	d, form := roles(), plainName(name)
	if form == "" {
		return "", false
	}
	for _, exact := range []bool{true, false} { // its own name before the other names
		for _, id := range t.Roles {
			if d.called(id, form, exact) {
				return id, true
			}
		}
	}
	for _, exact := range []bool{true, false} {
		for _, r := range d.Roles {
			if d.called(r.ID, form, exact) {
				return r.ID, true
			}
		}
	}
	return "", false
}

func (d *dictionary) called(id, form string, ownName bool) bool {
	i, ok := d.at[id]
	if !ok {
		return false
	}
	return slices.ContainsFunc(d.names[i], func(n nameForm) bool { return n.own == ownName && n.plain == form })
}

// Lacks returns the names of the main roles when the table has none of them. Without one there is nothing to report.
func (t TableSpec) Lacks(of map[string]string) (names []string) {
	has := func(id string) bool { return of[id] != "" }
	for _, id := range t.Main {
		if _, derived := ruleFor(id, has); derived || has(id) {
			return nil
		}
		if r, ok := RoleOf(id); ok {
			names = append(names, r.Name)
		}
	}
	return names
}

// Missing returns the needs of a table no column answers: each is a role, or several of which one is enough.
func (t TableSpec) Missing(of map[string]string) (out []List) {
	has := func(id string) bool { return of[id] != "" }
	for _, need := range t.needs() {
		if !slices.ContainsFunc(need, func(id string) bool { _, derived := ruleFor(id, has); return derived || has(id) }) {
			out = append(out, need)
		}
	}
	return out
}

func (t TableSpec) needs() []List {
	if len(t.Needs) == 0 && len(t.Main) > 0 {
		return []List{t.Main}
	}
	return t.Needs
}

// Asks says whether a role is one of those a table needs.
func (t TableSpec) Asks(role string) bool {
	return slices.ContainsFunc(t.needs(), func(l List) bool { return slices.Contains(l, role) })
}

// NameOf is what a role, or a column named by itself, is called.
func NameOf(role string) string {
	if name, own := strings.CutPrefix(role, "@"); own {
		return name
	}
	r, _ := RoleOf(role)
	return r.Name
}

// Names writes a need in words: "Thu hoặc Chi".
func (l List) Names() string {
	var out []string
	for _, id := range l {
		out = append(out, NameOf(id))
	}
	return strings.Join(out, lang.T(" hoặc "))
}

// ruleFor returns the first rule of a role whose sources are there, directly or by a rule of their own.
func ruleFor(id string, has func(string) bool) (Rule, bool) {
	r, _ := roleAt(id)
	there := func(source string) bool {
		if source == "" || strings.HasSuffix(source, "?") || has(source) {
			return true
		}
		s, _ := roleAt(source)
		return slices.ContainsFunc(s.From, func(f Rule) bool { return has(f.A) && (f.B == "" || strings.HasSuffix(f.B, "?") || has(f.B)) })
	}
	for _, f := range r.From {
		if there(f.A) && there(f.B) {
			return f, true
		}
	}
	return Rule{}, false
}

// plainName leaves out accents, signs and what stands in brackets: "Thành tiền (đ)" is "thanh tien".
func plainName(s string) string {
	s, _, _ = strings.Cut(parsers.Fold(s), "(")
	return strings.Join(strings.FieldsFunc(s, func(r rune) bool { return (r < 'a' || r > 'z') && (r < '0' || r > '9') }), " ")
}

func formOf(s string) nameForm {
	before, _, _ := strings.Cut(s, "(")
	return nameForm{plain: plainName(s), accented: strings.Join(strings.Fields(strings.ToLower(before)), " ")}
}

// hasWord says whether words stand in a text as whole words, both in the form of plainName.
func hasWord(text, words string) bool { return strings.Contains(" "+text+" ", " "+words+" ") }
