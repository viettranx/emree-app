package report

import (
	"cmp"
	"slices"
	"strings"

	"localai/internal/lang"
)

// What an editor shows of a template: its blocks, and what each can be changed to with the columns there are.

// Outline is one block as an editor lists it. A share is a chart there, and a text of the model a remark.
type Outline struct {
	ID      string   `json:"id"`
	Kind    string   `json:"kind"`
	Title   string   `json:"title"`
	Icon    string   `json:"icon"`
	Hidden  bool     `json:"hidden"`
	Missing string   `json:"missing"` // the columns without which it cannot be made
	Form    string   `json:"form"`
	Forms   []string `json:"forms"`
	Metric  string   `json:"metric"`
	By      string   `json:"by"`
	Split   string   `json:"split"`
	Grain   string   `json:"grain"`
	Top     int      `json:"top"`
	Half    bool     `json:"half"`
	Figures []string `json:"figures"`
}

// Choosable is a number a block can show.
type Choosable struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Area string `json:"area"`
}

// Group is a column rows can be grouped by.
type Group struct {
	Role, Name string
	Day        bool
}

// families are the groups of the metrics. Their names are looked up where they are offered.
var families = []struct{ prefix, name string }{{"sales", "Bán hàng"}, {"cust", "Khách hàng"}, {"stock", "Tồn kho"}, {"debt", "Công nợ"}, {"cash", "Thu chi"}, {"bud", "Ngân sách"},
	{"ads", "Quảng cáo"}, {"hr", "Chấm công"}, {"pay", "Lương"}, {"task", "Công việc"}}

func family(id string) string { head, _, _ := strings.Cut(id, "."); return head }

// Outline lists the blocks of a template.
func (k *Book) Outline(t Template) []Outline {
	out := []Outline{}
	for _, s := range t.Blocks {
		o := Outline{ID: s.ID, Kind: s.Kind, Hidden: s.Hidden, Half: s.Half, Missing: k.Missing(t, s), Forms: k.forms(t, s), Metric: s.metric(), Grain: s.grain(), Top: s.top(), Figures: []string{}}
		o.Icon = map[string]string{KindFigures: "hash", KindText: "sticky-note", KindPanels: "rows-3", KindWaterfall: "trending-down", KindTable: "table-2", KindProgress: "flag", KindWatch: "lightbulb",
			KindPoints: "lightbulb", KindTasks: "list-checks", KindTimeline: "list", KindNote: "sticky-note", KindSignatures: "list"}[s.Kind]
		o.Icon = cmp.Or(o.Icon, "chart-column")
		sheet := k.sheetOf(t, s.Table)
		if s.Title != "" && sheet != nil && o.Missing == "" {
			o.Title = sheet.title(s.Title, s.By)
		} else {
			o.Title = k.plainTitle(s)
		}
		switch s.Kind {
		case KindShare:
			o.Kind, o.Form = KindChart, cmp.Or(s.Form, "share")
		case KindChart:
			o.Form = cmp.Or(s.Form, autoForm)
		case KindProgress:
			o.Form = "progress"
		case KindText:
			o.Kind = "remark"
		case KindTable:
			if o.Form = "table"; len(s.By) == 0 {
				o.Form = ""
			}
		case KindFigures:
			for _, m := range s.Figures {
				o.Figures = append(o.Figures, m.id())
			}
		}
		if len(o.Forms) == 0 {
			o.Form = ""
		}
		if sheet != nil && (s.Kind == KindChart || s.Kind == KindShare || s.Kind == KindTable || s.Kind == KindProgress) {
			o.By, _ = sheet.first(s.By)
			o.Split, _ = sheet.first(s.Split)
		}
		if !k.dated(t, s) {
			o.Grain = ""
		}
		out = append(out, o)
	}
	return out
}

// TitleOf is the title of a block in words, with or without the columns it names.
func (k *Book) TitleOf(s Step) string { return k.plainTitle(s) }

// plainTitle names a block whose columns are not there: the places for their names are filled with those of the roles.
func (k *Book) plainTitle(s Step) string {
	title := s.Title
	for _, role := range slices.Concat(s.By, s.Split) {
		title = strings.ReplaceAll(title, "{"+role+"}", small(NameOf(role)))
	}
	if len(s.By) > 0 {
		title = strings.ReplaceAll(title, "{by}", small(NameOf(s.By[0])))
	}
	return cmp.Or(title, map[string]string{KindFigures: lang.T("Các số chính"), KindSignatures: lang.T("Chỗ ký tên"), KindNote: lang.As("report", "Ghi chú")}[s.Kind], lang.T("Biểu đồ"))
}

func (k *Book) sheetOf(t Template, table string) *sheet {
	if table == "" && len(t.Tables) > 0 {
		table = t.Tables[0].ID
	}
	return k.sheets[table]
}

// dated says whether a block goes along the time.
func (k *Book) dated(t Template, s Step) bool {
	sheet := k.sheetOf(t, s.Table)
	if sheet == nil {
		return len(s.By) > 0 && kindOf(s.By[0]) == isDate
	}
	by, _ := sheet.first(s.By)
	return sheet.kinds[by] == isDate
}

// forms are those a block can be drawn in, by what it shows.
func (k *Book) forms(t Template, s Step) []string {
	f := metrics().formula(s.Measure)
	whole := f.adds() && f.Unit != "%"
	switch {
	case len(s.By) == 0:
		return []string{}
	case s.Kind == KindTable:
		return []string{"table"}
	case s.Kind == KindProgress:
		return []string{"progress"}
	case s.Kind != KindChart && s.Kind != KindShare:
		return []string{}
	case len(s.Series) == 2 && !s.Running && k.dated(t, s):
		return []string{autoForm, "column", "mirror", "line"}
	case len(s.Series) > 0 || s.Running:
		return []string{autoForm, "column", "line"}
	case k.dated(t, s):
		if whole && k.bestSplit(t, s) != "" {
			return []string{autoForm, "column", "stack", "line", "calendar"}
		}
		if whole {
			return []string{autoForm, "column", "line", "calendar"}
		}
		return []string{autoForm, "column", "line"}
	case s.Split != nil && s.Form != "tree":
		return []string{autoForm, "bar"}
	case whole:
		return []string{autoForm, "bar", "share", "donut", "tree"}
	}
	return []string{autoForm, "bar"}
}

// bestSplit is the column a stack is divided by when nobody chose one: what it has, or the one with the fewest values.
func (k *Book) bestSplit(t Template, s Step) string {
	if sheet := k.sheetOf(t, s.Table); sheet != nil {
		if role, ok := sheet.first(s.Split); ok && role != "" {
			return role
		}
	}
	if s.Table != "" && len(t.Tables) > 0 && s.Table != t.Tables[0].ID {
		return ""
	}
	t.Filters = nil
	best, least := "", 13
	for _, d := range k.dimensions(t) {
		if len(d.Values) < least && !slices.Contains(s.By, d.Role) {
			best, least = d.Role, len(d.Values)
		}
	}
	return best
}

// metric names the one number of a block. Blocks with several have none.
func (s Step) metric() string {
	if s.Kind != KindChart && s.Kind != KindShare && s.Kind != KindProgress || len(s.Series) > 0 || s.Target != nil {
		return ""
	}
	return s.Measure.id()
}

func (s Step) top() int {
	switch {
	case s.Kind == KindTable && len(s.By) > 0, s.Kind == KindProgress:
		return cmp.Or(s.Top, 10)
	case s.Kind == KindChart && len(s.By) > 0 && kindOf(s.By[0]) != isDate, s.Kind == KindShare && s.Form == "":
		return cmp.Or(s.Top, 8)
	case s.Form == "tree":
		return cmp.Or(s.Top, mostTiles)
	}
	return 0
}

func (s Step) grain() string {
	if s.Kind != KindChart && s.Kind != KindPanels || len(s.By) == 0 || s.Grain == "weekday" || s.Grain == "hour" || s.Form == "calendar" {
		return ""
	}
	return cmp.Or(s.Grain, autoForm)
}

// id names a measure for the editor: a metric of the library, the sum of one column, or the number of rows.
func (m Measure) id() string {
	switch {
	case m.Metric != "":
		return m.Metric
	case m.Op == "count":
		return "count"
	case (m.Op == "" || m.Op == "sum") && len(m.Of) == 1 && m.Where == "":
		return "sum:" + m.Of[0]
	}
	return "own:" + line(m.Label, 60)
}

// measureOf makes the measure an id stands for, when the table of the block can compute it.
func (k *Book) measureOf(t Template, s Step, id string) (Measure, error) {
	list := k.metricsOf(t, s.Table)
	i := slices.IndexFunc(list, func(c Choosable) bool { return c.ID == id })
	if i < 0 {
		var names []string
		for _, c := range list {
			names = append(names, c.ID+" ("+c.Name+")")
		}
		return Measure{}, refuse("Với tệp này chỉ tính được: %s.", strings.Join(names, ", "))
	}
	if of, ok := strings.CutPrefix(id, "sum:"); ok {
		m := Measure{Of: []string{of}, Label: list[i].Name}
		if sheet := k.sheetOf(t, s.Table); sheet != nil && (sheet.kinds[of] == isMoney || trait{ref: of, name: list[i].Name}.isMoney()) {
			m.Unit = "đ"
		}
		return m, nil
	}
	if id == "count" {
		return Measure{Op: "count", Label: list[i].Name}, nil
	}
	return Measure{Metric: id}, nil
}

// Metrics lists the numbers the first table can give.
func (k *Book) Metrics(t Template) []Choosable { return k.metricsOf(t, "") }

func (k *Book) metricsOf(t Template, table string) []Choosable {
	out := []Choosable{}
	s := k.sheetOf(t, table)
	if s == nil {
		return out
	}
	s = s.fresh()
	s.peers = map[string]*sheet{}
	for id, x := range k.sheets {
		s.peers[id] = x.fresh()
	}
	for _, x := range metrics().list {
		f := metrics().formula(Measure{Metric: x.ID})
		if !s.ready(f) || f.two() || f.Op == "row" {
			continue
		}
		c := Choosable{ID: x.ID, Name: f.Label}
		for _, y := range families {
			if y.prefix == family(x.ID) {
				c.Area = lang.As("area", y.name)
			}
		}
		out = append(out, c)
	}
	known := len(out) > 0
	for _, step := range t.Blocks { // the sums that the blocks have already, such as those the general template chose
		for _, m := range step.measures() {
			id := m.id()
			if (strings.HasPrefix(id, "sum:") || id == "count") && s.ready(metrics().formula(m)) && !slices.ContainsFunc(out, func(c Choosable) bool { return c.ID == id }) {
				name := m.Label
				if of, ok := strings.CutPrefix(id, "sum:"); ok {
					name = cmp.Or(m.Label, s.names[of], NameOf(of))
				}
				out = append(out, Choosable{id, name, lang.T("Cột của bảng")})
			}
		}
	}
	if !known && !slices.ContainsFunc(out, func(c Choosable) bool { return c.ID == "count" }) {
		out = append(out, Choosable{"count", own("Số dòng"), lang.T("Cột của bảng")})
	}
	return out
}

// Groups lists the columns a table can be grouped by.
func (k *Book) Groups(t Template, table string) (out []Group) {
	s := k.sheetOf(t, table)
	if s == nil {
		return nil
	}
	ids := make([]string, 0, 80)
	for _, r := range roles().Roles {
		ids = append(ids, r.ID)
	}
	for _, id := range append(ids, k.own...) {
		if !s.has(id) || slices.Contains(notToGroup, id) {
			continue
		}
		if kind := s.kinds[id]; kind == isDate || words(kind) {
			out = append(out, Group{id, cmp.Or(s.names[id], NameOf(id)), kind == isDate})
		}
	}
	return out
}

var notToGroup = []string{"order", "doc", "note", "currency", "sku"}
