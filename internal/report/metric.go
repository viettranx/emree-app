package report

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"slices"
	"sync"

	"localai/internal/flow"
)

// Metric is a named number: what it is called, how it is computed from roles, and which mistakes it is known for.
// Its id is a contract with templates that people keep: a changed meaning gets a new id, and an old id never goes away.
type Metric struct {
	ID    string   `json:"id"`
	Name  string   `json:"name"`
	About string   `json:"about"`            // one plain sentence, printed on the page
	Good  string   `json:"good"`             // whether more is good news: up, down or none
	Needs []string `json:"needs,omitempty"`  // roles without which it is left out
	Wants []string `json:"wants,omitempty"`  // roles that make it more exact
	Check []string `json:"checks,omitempty"` // the checks to run when it is used; those of a whole table always run
	Measure
}

//go:embed metrics.json
var metricsFile []byte

type library struct {
	list []Metric
	at   map[string]int
}

var metrics = sync.OnceValue(func() *library {
	l, err := newLibrary(metricsFile)
	if err != nil {
		panic(err) // the file is ours
	}
	return l
})

// Metrics returns the library, in its order and with its Vietnamese names.
func Metrics() []Metric { return slices.Clone(metrics().list) }

var ops = []string{"", "sum", "count", "avg", "min", "max", "median", "last", "distinct", "distinct_new", "distinct_repeat", "latest_day", "row", "div", "sub"}

// deepest is how many divisions or differences may stand on each other. More is no longer a number anybody can explain.
const deepest = 2

func newLibrary(raw []byte) (*library, error) {
	l := &library{at: map[string]int{}}
	if err := strict(raw, &l.list); err != nil {
		return nil, err
	}
	for i, m := range l.list {
		if _, twice := l.at[m.ID]; twice || m.ID == "" || m.Name == "" || m.About == "" || m.Metric != "" || !slices.Contains([]string{"up", "down", "none"}, m.Good) {
			return nil, fmt.Errorf("metric %q: incomplete, or there twice", m.ID)
		}
		l.at[m.ID] = i
	}
	for _, m := range l.list {
		for _, r := range slices.Concat(m.Needs, m.Wants) {
			if _, ok := RoleOf(r); !ok {
				return nil, fmt.Errorf("metric %s: unknown role %q", m.ID, r)
			}
		}
		for _, c := range m.Check {
			if says[c] == nil && hides[c] == nil {
				return nil, fmt.Errorf("metric %s: unknown check %q", m.ID, c)
			}
		}
		if err := l.valid(m.Measure); err != nil {
			return nil, fmt.Errorf("metric %s: %w", m.ID, err)
		}
	}
	return l, nil
}

// depth counts the divisions that stand on each other. A metric that needs itself is refused.
func (l *library) depth(m Measure, on []string) (int, error) {
	if m.Metric != "" {
		i, ok := l.at[m.Metric]
		if !ok {
			return 0, fmt.Errorf("unknown metric %q", m.Metric)
		}
		if slices.Contains(on, m.Metric) {
			return 0, fmt.Errorf("%q needs itself", m.Metric)
		}
		return l.depth(l.list[i].Measure, append(on, m.Metric))
	}
	if m.Op != "div" && m.Op != "sub" {
		return 0, nil
	}
	most := 0
	for _, id := range []string{m.A, m.B} {
		if id == "" {
			return 0, fmt.Errorf("%s needs two metrics", m.Op)
		}
		n, err := l.depth(Measure{Metric: id}, on)
		if err != nil {
			return 0, err
		}
		most = max(most, n)
	}
	if most+1 > deepest {
		return 0, fmt.Errorf("more than %d divisions stand on each other", deepest)
	}
	return most + 1, nil
}

// formula is a measure with its metrics looked up.
type formula struct {
	Measure
	id     string // of the metric
	about  string
	good   string
	needs  []string
	checks []string
	also   []string           // states besides Where
	and    [][]flow.Condition // conditions besides Filter
	a, b   *formula
}

// formula looks a measure up. The library and the templates were checked when they were loaded, so what is not there makes a formula that is never ready.
func (l *library) formula(m Measure) formula {
	f := formula{Measure: m}
	if m.Metric != "" {
		i, ok := l.at[m.Metric]
		if !ok {
			return formula{Measure: Measure{Op: "unknown"}}
		}
		x := l.list[i]
		f = l.formula(x.Measure)
		f.id, f.about, f.good, f.needs, f.checks = x.ID, own(x.About), x.Good, x.Needs, x.Check
		f.Label, f.Sum, f.Table, f.Trend, f.Kind = m.Label, m.Sum, m.Table, m.Trend, m.Kind
		if f.Label == "" {
			f.Label = own(x.Name)
		}
		if m.Unit == "none" {
			f.Unit = ""
		} else if m.Unit != "" {
			f.Unit = m.Unit
		}
		if f.UpIsBad = x.Good == "down"; m.UpIsBad {
			f.UpIsBad = true
		}
		if f.Compare == "" {
			f.Compare = "before"
		}
		if m.Compare != "" {
			f.Compare = m.Compare
		}
		if m.Where != "" {
			f.also = append(f.also, m.Where)
		}
		if len(m.Filter) > 0 {
			f.and = append(f.and, m.Filter)
		}
		return f
	}
	if m.A != "" && m.B != "" {
		a, b := l.formula(Measure{Metric: m.A}), l.formula(Measure{Metric: m.B})
		f.a, f.b = &a, &b
	}
	return f
}

// adds says whether the values of groups add up to the value of all of them. Rates and distinct counts do not.
func (f formula) adds() bool { return f.Op == "" || f.Op == "sum" || f.Op == "count" }

// two says whether the formula reads a second table, which has no rows that belong to a group of the first.
func (f formula) two() bool {
	return f.BTable != "" || f.a != nil && (f.a.two() || f.b.two())
}

// column says how the values of a formula are drawn in a table.
func (f formula) column() string {
	switch {
	case f.Kind != "":
		return f.Kind
	case IsMoney(f.Unit):
		return ColMoney
	case f.Unit == "%":
		return ColPercent
	}
	return ColNumber
}

// decodeTemplate reads a template and refuses one that could not be computed.
func decodeTemplate(raw []byte) (Template, error) {
	var head struct {
		Format int `json:"format"`
	}
	if err := json.Unmarshal(raw, &head); err != nil {
		return Template{}, err
	}
	if head.Format != Format { // said before anything else: a newer file may have keys this program does not know
		return Template{}, fmt.Errorf("format %d, this program reads %d", head.Format, Format)
	}
	var t Template
	if err := strict(raw, &t); err != nil {
		return Template{}, err
	}
	return t, t.valid()
}
