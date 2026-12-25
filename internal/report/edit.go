package report

import (
	"cmp"
	"slices"
	"strconv"
	"strings"

	"localai/internal/lang"
)

// Change is one change of a template. The clicks of a person and the assistant both go through it.
type Change struct {
	Op    string `json:"op"`    // title, form, metric, by, split, figure, grain, top, half, hide, show, move, add, remove, period, filters, switch, accent or name
	Block string `json:"block"` // the id of a block; add: the one it goes behind, or empty for the end
	Value string `json:"value"`
	To    int    `json:"to"` // move: the place among the blocks, from 0

	Metric string `json:"metric,omitempty"` // add: what the new block shows; empty for what suits the table
	By     string `json:"by,omitempty"`
	Form   string `json:"form,omitempty"`
}

// Refused is a change that cannot be made, with the reason in words for the person or the assistant.
type Refused struct{ Text string }

func (r *Refused) Error() string { return r.Text }

// refuse looks its text up.
func refuse(format string, a ...any) error { return &Refused{lang.T(format, a...)} }

const (
	mostFigures = 8
	autoForm    = "auto"
)

// Tops are the numbers of groups offered.
func Tops() []int { return []int{5, 8, 10, 15, 20} }

// Grains are the lengths of time offered.
func Grains() []string { return []string{autoForm, "day", "week", "month", "quarter", "year"} }

// Accents are the colours offered. The first is the usual one.
func Accents() []string {
	return []string{usualAccent, "#1f5fa8", "#0f6e6e", "#3f7a35", "#7a3e9d", "#b0305c"}
}

// Editable returns the template as a person changes it: every block has an id.
func (t Template) Editable() Template {
	t.Blocks = slices.Clone(t.Blocks)
	n := 0
	for i := range t.Blocks {
		for t.Blocks[i].ID == "" {
			n++
			if id := "b" + strconv.Itoa(n); !slices.ContainsFunc(t.Blocks, func(s Step) bool { return s.ID == id }) {
				t.Blocks[i].ID = id
			}
		}
	}
	return t
}

// With returns the template with one change, or why it cannot be made. The template itself stays as it is.
func (k *Book) With(t Template, c Change) (Template, error) {
	t.Blocks = slices.Clone(t.Blocks)
	value := strings.TrimSpace(c.Value)
	at := slices.IndexFunc(t.Blocks, func(s Step) bool { return s.ID == c.Block && c.Block != "" })
	switch c.Op {
	case "period", "filters", "switch", "accent", "name":
		if err := k.whole(&t, c.Op, value); err != nil {
			return t, err
		}
		return t, checked(t)
	case "add":
		s, err := k.newBlock(t, c)
		if err != nil {
			return t, err
		}
		if at < 0 {
			at = len(t.Blocks) - 1
		}
		t.Blocks = slices.Insert(t.Blocks, at+1, s)
		return t, checked(t)
	}
	if at < 0 {
		return t, refuse("Báo cáo không có phần này.")
	}
	s := t.Blocks[at]
	var err error
	switch c.Op {
	case "title":
		if value = line(value, maxTitle); value == "" {
			return t, refuse("Bạn hãy đặt tên cho phần này.")
		}
		s.Title, s.Named = value, true
	case "hide", "show":
		s.Hidden = c.Op == "hide"
	case "remove":
		if t.Blocks = slices.Delete(t.Blocks, at, at+1); len(t.Blocks) == 0 {
			return t, refuse("Báo cáo cần ít nhất một phần.")
		}
		return t, checked(t)
	case "move":
		t.Blocks = slices.Delete(t.Blocks, at, at+1)
		t.Blocks = slices.Insert(t.Blocks, min(max(c.To, 0), len(t.Blocks)), s)
		return t, nil
	case "half":
		if value != "true" && value != "false" {
			return t, refuse("Độ rộng chỉ có thể là nửa trang (true) hoặc cả trang (false).")
		}
		s.Half = value == "true"
	case "top":
		n, no := strconv.Atoi(value)
		if no != nil || n < 1 || n > 50 {
			return t, refuse("Số mục hiện ra phải từ 1 đến 50.")
		}
		if s.top() == 0 {
			return t, refuse("Phần này không chọn được số mục hiện ra.")
		}
		s.Top = n
	case "grain":
		if s.grain() == "" {
			return t, refuse("Phần này không có biểu đồ theo thời gian.")
		}
		if !slices.Contains(Grains(), value) {
			return t, refuse("Chỉ chia được theo: %s.", strings.Join(Grains(), ", "))
		}
		if s.Grain = value; value == autoForm {
			s.Grain = ""
		}
	case "form":
		err = k.reform(t, &s, value)
	case "metric":
		err = k.remeasure(t, &s, value)
	case "by":
		err = k.regroup(t, &s, value)
	case "split":
		err = k.resplit(t, &s, value)
	case "figure":
		err = k.figure(t, &s, value)
	default:
		return t, refuse("Không có thao tác «%s».", line(c.Op, 40))
	}
	if err != nil {
		return t, err
	}
	t.Blocks[at] = s
	return t, checked(t)
}

// checked is the last guard: whatever the change was, the template must still be one that can be read again.
func checked(t Template) error {
	if len(t.Blocks) > mostSteps {
		return refuse("Báo cáo có nhiều nhất %d phần.", mostSteps)
	}
	if t.Check() != nil {
		return refuse("Thay đổi này không hợp với phần đang chọn.")
	}
	return nil
}

func (k *Book) whole(t *Template, op, value string) error {
	switch op {
	case "name":
		if value = line(value, maxTitle); value == "" {
			return refuse("Bạn hãy đặt tên cho mẫu.")
		}
		t.Name = value
	case "accent":
		if !hexColour.MatchString(value) {
			return refuse("Màu phải viết như %s.", strings.Join(Accents(), ", "))
		}
		t.Accent = value
	case "period":
		var ids []string
		for _, p := range Presets() {
			if p.ID != "custom" {
				ids = append(ids, p.ID)
			}
		}
		if t.Period == nil {
			return refuse("Mẫu này không chia theo kỳ.")
		}
		if !slices.Contains(ids, value) {
			return refuse("Kỳ chỉ nhận: %s.", strings.Join(ids, ", "))
		}
		p := *t.Period
		p.Preset, t.Period = value, &p
	case "filters":
		var list []string
		for id := range strings.SplitSeq(value, ",") {
			if id = strings.TrimSpace(id); id == "" || slices.Contains(list, id) {
				continue
			}
			if err := k.isDimension(*t, id); err != nil {
				return err
			}
			list = append(list, id)
		}
		t.Filters = list
	case "switch":
		if value != "" && value != SwitchPeriod {
			if err := k.isDimension(*t, value); err != nil {
				return err
			}
		} else if value == SwitchPeriod && t.Period == nil {
			return refuse("Mẫu này không chia theo kỳ.")
		}
		t.Switch = value
	}
	return nil
}

func (k *Book) isDimension(t Template, role string) error {
	t.Filters = nil
	dims := k.dimensions(t)
	if slices.ContainsFunc(dims, func(d Dimension) bool { return d.Role == role }) {
		return nil
	}
	var ids []string
	for _, d := range dims {
		ids = append(ids, d.Role+" ("+d.Name+")")
	}
	return refuse("Chỉ lọc được theo: %s.", cmp.Or(strings.Join(ids, ", "), lang.T("chưa có cột nào hợp")))
}

// reform gives a chart another form. A share is a chart too for a person.
func (k *Book) reform(t Template, s *Step, form string) error {
	forms := k.forms(t, *s)
	if !slices.Contains(forms, form) {
		return refuse("Phần này chỉ vẽ được dạng: %s.", cmp.Or(strings.Join(forms, ", "), lang.T("đang có")))
	}
	if s.Kind != KindChart && s.Kind != KindShare {
		return nil
	}
	if s.Form == "tree" { // its split only gives the colours
		s.Split = nil
	}
	s.Kind, s.Form, s.Running = KindChart, form, false
	switch form {
	case autoForm:
		s.Form = ""
	case "share":
		s.Kind, s.Form = KindShare, ""
	case "donut":
		s.Kind = KindShare
	case "tree":
		s.Kind, s.Split = KindShare, nil
		if sheet := k.sheetOf(t, s.Table); sheet != nil && sheet.has("category") && !slices.Contains(s.By, "category") {
			s.Split = List{"category"}
		}
		return nil
	case "calendar":
		s.Split, s.Grain, s.History = nil, "", false
	case "column":
		s.Split = nil
	case "stack":
		if len(s.Split) == 0 {
			s.Split = List{k.bestSplit(t, *s)}
		}
	}
	if s.Kind == KindShare || form == "bar" {
		s.Split = nil
	}
	return nil
}

func (k *Book) remeasure(t Template, s *Step, id string) error {
	if s.metric() == "" {
		return refuse("Phần này không đổi được số liệu.")
	}
	m, err := k.measureOf(t, *s, id)
	if err != nil {
		return err
	}
	old := metrics().formula(s.Measure)
	f := metrics().formula(m)
	if family(old.id) != family(f.id) { // what chose the rows of the old number says nothing about the new one
		m.Where, m.Filter = "", nil
	} else if old.id != "" {
		m.Where, m.Filter = s.Where, s.Filter
	}
	s.Measure = m
	if !f.adds() || f.Unit == "%" {
		if s.Kind == KindShare || s.Form == "stack" || s.Form == "calendar" {
			s.Kind, s.Form, s.Split = KindChart, "", nil
		}
		s.Running = false
	}
	k.name(t, s)
	return nil
}

func (k *Book) regroup(t Template, s *Step, role string) error {
	if len(s.By) == 0 || s.Kind != KindChart && s.Kind != KindShare && s.Kind != KindTable && s.Kind != KindProgress {
		return refuse("Phần này không đổi được cách chia.")
	}
	i := slices.IndexFunc(k.Groups(t, s.Table), func(g Group) bool { return g.Role == role })
	if i < 0 {
		var ids []string
		for _, g := range k.Groups(t, s.Table) {
			ids = append(ids, g.Role+" ("+g.Name+")")
		}
		return refuse("Chỉ chia được theo: %s.", strings.Join(ids, ", "))
	}
	day := k.Groups(t, s.Table)[i].Day
	if day && (s.Kind == KindTable || s.Kind == KindProgress) {
		return refuse("Bảng này không chia theo ngày được. Hãy dùng biểu đồ.")
	}
	was := k.dated(t, *s)
	s.By = List{role}
	if slices.Contains(s.Split, role) {
		s.Split = nil
	}
	if s.Kind == KindChart || s.Kind == KindShare {
		if day != was {
			s.Kind, s.Form, s.Split, s.Running, s.Grain, s.History = KindChart, "", nil, false, "", false
			if !day && s.Top == 0 {
				s.Top = 8
			}
		}
	}
	k.name(t, s)
	return nil
}

func (k *Book) resplit(t Template, s *Step, role string) error {
	if s.Kind != KindChart || len(s.Series) > 0 || !k.dated(t, *s) {
		return refuse("Chỉ biểu đồ theo thời gian mới chia màu được.")
	}
	if role == "" {
		if s.Split = nil; s.Form == "stack" {
			s.Form = ""
		}
	} else {
		if err := k.isDimension(t, role); err != nil {
			return err
		}
		s.Split = List{role}
		if s.Form == "calendar" { // a day of a calendar has one colour
			s.Form = "stack"
		}
	}
	k.name(t, s)
	return nil
}

func (k *Book) figure(t Template, s *Step, id string) error {
	if s.Kind != KindFigures {
		return refuse("Phần này không có các số chính.")
	}
	s.Figures = slices.Clone(s.Figures)
	if i := slices.IndexFunc(s.Figures, func(m Measure) bool { return m.id() == id }); i >= 0 {
		if len(s.Figures) == 1 {
			return refuse("Cần ít nhất một số.")
		}
		s.Figures = slices.Delete(s.Figures, i, i+1)
		return nil
	}
	if len(s.Figures) >= mostFigures {
		return refuse("Phần các số chính có nhiều nhất %d số.", mostFigures)
	}
	m, err := k.measureOf(t, *s, id)
	if err == nil {
		s.Figures = append(s.Figures, m)
	}
	return err
}

func (k *Book) newBlock(t Template, c Change) (Step, error) {
	s := Step{Kind: KindChart, Top: 8}
	for n := len(t.Blocks) + 1; s.ID == "" || slices.ContainsFunc(t.Blocks, func(x Step) bool { return x.ID == s.ID }); n++ {
		s.ID = "b" + strconv.Itoa(n)
	}
	choices, groups := k.Metrics(t), k.Groups(t, "")
	if len(choices) == 0 || len(groups) == 0 {
		return s, refuse("Tệp này chưa có cột nào để vẽ thêm biểu đồ.")
	}
	m, err := k.measureOf(t, s, cmp.Or(c.Metric, choices[0].ID))
	if err != nil {
		return s, err
	}
	s.Measure = m
	by := c.By
	if by == "" {
		i := slices.IndexFunc(groups, func(g Group) bool { return !g.Day })
		by = groups[max(i, 0)].Role
	}
	i := slices.IndexFunc(groups, func(g Group) bool { return g.Role == by })
	if i < 0 {
		s.By = List{groups[0].Role}
		return s, k.regroup(t, &s, by) // which says what there is
	}
	s.By = List{by}
	k.name(t, &s)
	if c.Form != "" {
		err = k.reform(t, &s, c.Form)
	}
	if title := line(c.Value, maxTitle); title != "" {
		s.Title, s.Named = title, true
	}
	return s, err
}

// name writes the title again after the content is another one, unless the person gave it.
func (k *Book) name(t Template, s *Step) {
	if s.Named {
		return
	}
	title := metrics().formula(s.Measure).Label
	if k.dated(t, *s) {
		title = lang.T("%s theo thời gian", title)
	} else if len(s.By) > 0 {
		title = lang.T("%s theo {by}", title)
	}
	if len(s.Split) > 0 {
		title = lang.T("%s và {%s}", title, s.Split[0])
	}
	s.Title = title
}
