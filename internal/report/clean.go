package report

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"unicode"

	"localai/internal/lang"
)

// How much of a report is kept. A report may come from a model or from a file somebody was sent.
const (
	MaxBytes   = 4 << 20
	maxBlocks  = 60
	maxFigures = 12
	maxFacts   = 12
	maxSeries  = 6
	maxPoints  = 62
	maxParts   = 24
	maxColumns = 20
	maxRows    = 5000
	maxItems   = 200
	maxSigners = 6
	maxTitle   = 200
	maxCell    = 500
	maxText    = 20_000
	maxNotices = 60
	maxMethods = 60

	// MaxViews is how many choices the switch of a page has.
	MaxViews = 6
)

var ErrTooLarge = errors.New("report: too large")
var ErrNotAReport = errors.New("report: not a report")

// Parse reads a report that nobody checked. Fields it does not know are ignored and a value of the wrong type is left out,
// so that one bad block does not cost the whole report. What is over a limit is cut and said in a note.
func Parse(raw []byte) (Report, error) {
	if len(raw) > MaxBytes {
		return Report{}, ErrTooLarge
	}
	var r Report
	if err := json.Unmarshal(raw, &r); err != nil {
		if _, wrongType := errors.AsType[*json.UnmarshalTypeError](err); !wrongType {
			return Report{}, ErrNotAReport
		}
	}
	if raw = []byte(strings.TrimSpace(string(raw))); len(raw) == 0 || raw[0] != '{' {
		return Report{}, ErrNotAReport
	}
	return r.clean(), nil
}

// line makes a text safe to stand on one line: no control characters, no line breaks, not longer than most.
func line(s string, most int) string { return text(strings.Join(strings.Fields(s), " "), most) }

// text keeps line breaks.
func text(s string, most int) string {
	s = strings.Map(func(r rune) rune {
		if r == '\n' || r == '\t' {
			return r
		}
		if unicode.IsControl(r) || r == '\u2028' || r == '\u2029' || r == '\ufeff' || unicode.Is(unicode.Bidi_Control, r) {
			return -1
		}
		return r
	}, strings.ToValidUTF8(strings.ReplaceAll(s, "\r\n", "\n"), ""))
	s = strings.TrimSpace(s)
	if r := []rune(s); len(r) > most {
		s = strings.TrimSpace(string(r[:most])) + "…"
	}
	return s
}

func cut[T any](list []T, most int) ([]T, int) {
	if len(list) > most {
		return list[:most], len(list) - most
	}
	return list, 0
}

func tone(s string) string {
	switch s {
	case Good, Bad, Warn, Neutral:
		return s
	}
	return ""
}

// add puts a sentence behind a note.
func add(note, more string) string { return strings.TrimSpace(note + " " + more) }

func left(n int, what string) string {
	return lang.T("Còn %d %s không hiện ở đây.", n, lang.Count(n, what))
}

// clean brings a report into the form the page is drawn from: texts cut and made harmless, lists within their limits, and every block
// that has nothing to show left out.
func (r Report) clean() Report {
	h := r.Head
	out := Report{Head: Head{Title: line(h.Title, maxTitle), Subtitle: line(h.Subtitle, maxTitle), Organisation: line(h.Organisation, maxTitle),
		Period: line(h.Period, maxTitle), Compare: line(h.Compare, maxTitle), PreparedBy: line(h.PreparedBy, maxTitle), Day: line(h.Day, 40)}}
	for _, f := range h.Facts {
		if f = (Fact{line(f.Label, maxTitle), line(f.Value, maxCell)}); f.Label != "" && f.Value != "" && len(out.Head.Facts) < maxFacts {
			out.Head.Facts = append(out.Head.Facts, f)
		}
	}
	blocks, _ := cut(r.Blocks, maxBlocks)
	for _, b := range blocks {
		if b, ok := b.clean(); ok {
			out.Blocks = append(out.Blocks, b)
		}
	}
	for _, n := range r.Notices {
		if n, ok := n.clean(); ok && len(out.Notices) < maxNotices {
			out.Notices = append(out.Notices, n)
		}
	}
	for _, m := range r.Methods {
		if m = (Explained{line(m.Name, maxTitle), line(m.About, maxCell)}); m.Name != "" && m.About != "" && len(out.Methods) < maxMethods {
			out.Methods = append(out.Methods, m)
		}
	}
	views, _ := cut(r.Views, MaxViews)
	for _, v := range views {
		v.Report.Views = nil
		out.Views = append(out.Views, View{line(v.Label, 60), v.Report.clean()})
	}
	return out
}

func (n Notice) clean() (Notice, bool) {
	out := Notice{Check: line(n.Check, 40), Outcome: n.Outcome, Table: line(n.Table, 40), Role: line(n.Role, 40), Text: line(n.Text, maxCell)}
	if out.Outcome != Ask && out.Outcome != Hide {
		out.Outcome = Say
	}
	choices, _ := cut(n.Choices, maxColumns)
	for _, c := range choices {
		choice := Choice{Column: line(c.Column, maxTitle)}
		samples, _ := cut(c.Samples, samplesShown)
		for _, s := range samples {
			choice.Samples = append(choice.Samples, line(s, 60))
		}
		out.Choices = append(out.Choices, choice)
	}
	return out, out.Text != ""
}

func (b Block) clean() (Block, bool) {
	out := Block{Kind: b.Kind, Title: line(b.Title, maxTitle), Note: line(b.Note, maxCell), Half: b.Half,
		ID: line(b.ID, 40), Role: line(b.Role, maxTitle), Split: line(b.Split, maxTitle), Detail: b.Detail}
	switch b.Kind {
	case KindFigures:
		out.Compare = line(b.Compare, maxTitle)
		for _, f := range b.Figures {
			f.Label, f.Text, f.Unit, f.Hint = line(f.Label, maxTitle), line(f.Text, 60), line(f.Unit, 20), line(f.Hint, maxTitle)
			f.Trend, _ = cut(f.Trend, maxPoints)
			if f.Value.OK || f.Text != "" {
				out.Figures = append(out.Figures, f)
			}
		}
		var more int
		if out.Figures, more = cut(out.Figures, maxFigures); more > 0 {
			out.Note = add(out.Note, left(more, "số liệu"))
		}
		return out, len(out.Figures) > 0
	case KindChart:
		return b.cleanChart(out)
	case KindPanels:
		out, ok := b.cleanChart(out)
		out.Form, out.Series = "", out.Series[:min(len(out.Series), 2)]
		return out, ok
	case KindWaterfall:
		out.Unit = line(b.Unit, 20)
		for _, p := range b.Parts {
			if p.Label, p.Tone = line(p.Label, maxTitle), tone(p.Tone); p.Value.OK && p.Label != "" && len(out.Parts) < maxSteps {
				out.Parts = append(out.Parts, p)
			}
		}
		return out, len(out.Parts) > 1
	case KindShare, KindAgeing, KindProgress:
		if out.Unit = line(b.Unit, 20); b.Kind == KindShare && (b.Form == "donut" || b.Form == "tree") {
			out.Form = b.Form
		}
		for _, p := range b.Parts {
			p.Label, p.Group, p.Tone, p.Count = line(p.Label, maxTitle), line(p.Group, maxTitle), tone(p.Tone), max(p.Count, 0)
			if !p.Value.OK || p.Label == "" || b.Kind != KindProgress && p.Value.V == 0 {
				continue
			}
			if b.Kind != KindProgress && p.Value.V < 0 { // a whole has no negative parts: ranked bars can show them
				chart := b
				chart.Kind, chart.Form, chart.Parts, chart.Labels, chart.Series = KindChart, "bar", nil, nil, []Series{{}}
				for _, p := range b.Parts {
					chart.Labels, chart.Series[0].Values = append(chart.Labels, p.Label), append(chart.Series[0].Values, p.Value)
				}
				return chart.clean()
			}
			out.Parts = append(out.Parts, p)
		}
		var more int
		if out.Parts, more = cut(out.Parts, maxParts); more > 0 {
			out.Note = add(out.Note, left(more, "mục"))
		}
		if len(out.Parts) < 2 || out.Form == "donut" && len(out.Parts) > mostInRing {
			out.Form = ""
		}
		return out, len(out.Parts) > 0
	case KindTable:
		return b.cleanTable(out)
	case KindPoints, KindTasks, KindTimeline:
		out.Tone, out.Key, out.Items = tone(b.Tone), cleanItems(b.Key), cleanItems(b.Items)
		out.Count = max(b.Count, len(out.Items))
		var more int
		if out.Items, more = cut(out.Items, maxItems); more > 0 {
			out.Note = add(out.Note, left(more, "mục"))
		}
		return out, len(out.Items) > 0
	case KindText, KindNote:
		out.Text = text(b.Text, maxText)
		return out, out.Text != ""
	case KindSignatures:
		for _, s := range b.Signers {
			if s = (Signer{line(s.Role, maxTitle), line(s.Name, maxTitle)}); (s.Role != "" || s.Name != "") && len(out.Signers) < maxSigners {
				out.Signers = append(out.Signers, s)
			}
		}
		return out, len(out.Signers) > 0
	}
	return out, false
}

func cleanItems(list []Item) (out []Item) {
	for _, i := range list {
		i = Item{Text: text(i.Text, 2000), Detail: text(i.Detail, 2000), Tone: tone(i.Tone), Who: line(i.Who, maxTitle), Due: line(i.Due, 60), Done: i.Done, When: line(i.When, 60)}
		if i.Text != "" {
			out = append(out, i)
		}
	}
	return out
}

func (b Block) cleanChart(out Block) (Block, bool) {
	out.Form, out.Unit = b.Form, line(b.Unit, 20)
	labels, more := cut(b.Labels, maxPoints)
	out.Open = b.Open && more == 0
	for _, l := range labels {
		out.Labels = append(out.Labels, line(l, maxTitle))
	}
	if more > 0 {
		out.Note = add(out.Note, left(more, "điểm"))
	}
	for _, s := range b.Series {
		if s.Name, s.Unit = line(s.Name, maxTitle), line(s.Unit, 20); s.Form != "line" && s.Form != "" {
			s.Form = "column"
		}
		s.Values, _ = cut(append([]Num(nil), s.Values...), len(out.Labels))
		for len(s.Values) < len(out.Labels) {
			s.Values = append(s.Values, Num{})
		}
		has := false
		for _, v := range s.Values {
			has = has || v.OK
		}
		if has && len(out.Series) < maxSeries {
			out.Series = append(out.Series, s)
		}
	}
	below := slices.ContainsFunc(out.Series, func(s Series) bool {
		return slices.ContainsFunc(s.Values, func(v Num) bool { return v.OK && v.V < 0 })
	})
	switch _, dated := dayOf(b.First); {
	case out.Form == "calendar" && dated && len(out.Series) == 1 && len(out.Labels) <= mostDays && !below:
		out.First = b.First
	case out.Form == "mirror" && len(out.Series) == 2 && !below:
	case out.Form != "column" && out.Form != "line" && out.Form != "bar" && out.Form != "stack":
		out.Form = "column"
	}
	if out.Form == "stack" && len(out.Series) < 2 {
		out.Form = "column"
	}
	if out.Form == "bar" && len(out.Series) > 1 {
		out.Form = "column"
	}
	return out, len(out.Series) > 0
}

func (b Block) cleanTable(out Block) (Block, bool) {
	key, _ := cut(b.Key, maxFacts)
	out.Key = cleanItems(key)
	cols, _ := cut(b.Columns, maxColumns)
	for _, c := range cols {
		c.Title = line(c.Title, maxTitle)
		switch c.Kind {
		case ColNumber, ColMoney, ColPercent, ColDay, ColStatus, ColClass:
		default:
			c.Kind = ColText
		}
		out.Columns = append(out.Columns, c)
	}
	if len(out.Columns) == 0 {
		return out, false
	}
	row := func(r []any) []any {
		full := make([]any, len(out.Columns))
		for i := range min(len(r), len(full)) {
			switch x := r[i].(type) {
			case string:
				full[i] = line(x, maxCell)
			case float64, bool:
				full[i] = x
			}
		}
		return full
	}
	rows, _ := cut(b.Rows, maxRows)
	for _, r := range rows {
		out.Rows = append(out.Rows, row(r))
	}
	out.Count = max(b.Count, len(b.Rows))
	if len(b.Trends) == len(b.Rows) && len(b.Trends) > 0 {
		out.TrendOf = line(b.TrendOf, 60)
		for _, t := range b.Trends[:len(out.Rows)] {
			t, _ = cut(t, maxPoints)
			out.Trends = append(out.Trends, t)
		}
	}
	if len(b.Totals) > 0 {
		out.Totals = row(b.Totals)
	} else if out.Count == len(out.Rows) && len(out.Rows) > 0 { // rows are missing otherwise, and a total of some of them would be a wrong one
		unread := 0
		for i, c := range out.Columns {
			if !c.Sum {
				continue
			}
			if out.Totals == nil {
				out.Totals = make([]any, len(out.Columns))
			}
			sum := 0.0
			for _, r := range out.Rows {
				if v, ok := number(r[i]); ok {
					sum += v
				} else if r[i] != nil && r[i] != "" {
					unread++
				}
			}
			out.Totals[i] = sum
		}
		if unread > 0 {
			out.Note = add(out.Note, lang.T("%d %s không phải là số nên chưa được cộng vào dòng tổng cộng.", unread, lang.Count(unread, "ô")))
		}
	}
	return out, true // a table without rows says that there are none
}
