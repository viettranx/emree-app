package report

import (
	"cmp"
	"fmt"
	"math"
	"strings"

	"localai/internal/lang"
)

const (
	mostTold = 12 // lines of a block that a model is told
)

// Words writes the computed parts of a report as short lines, for a model that is to comment on them. Every comparison is worked out here, because small models calculate wrongly.
func Words(r Report) string {
	var b strings.Builder
	if r.Head.Period != "" {
		b.WriteString(lang.T("Kỳ báo cáo: %s\n", r.Head.Period))
	}
	if r.Head.Compare != "" {
		b.WriteString(lang.T("So với: %s\n", r.Head.Compare))
	}
	line := func(label, text string) {
		fmt.Fprintf(&b, "- %s: %s\n", strings.Join(strings.Fields(label), " "), text)
	}
	for _, k := range r.Blocks {
		var before = b.Len()
		if title := k.Title; title != "" || k.Kind == KindFigures {
			title = cmp.Or(title, lang.T("Số chính"))
			fmt.Fprintf(&b, "\n%s\n", title)
		}
		start := b.Len()
		for _, x := range k.Key {
			b.WriteString("- " + x.Text + "\n")
		}
		// partly says when a list goes on, so that nobody takes the lines for all there is.
		partly := func(all int, what string) {
			if all > mostTold {
				b.WriteString(lang.T("(Chỉ nêu %d trong %d %s)\n", mostTold, all, what))
			}
		}
		switch k.Kind {
		case KindFigures:
			for _, f := range k.Figures {
				if !f.Value.OK {
					continue
				}
				text := both(f.Value.V, f.Unit)
				if v := figure(f, k.Compare); v.Delta != nil {
					moved := strings.ToLower(v.Delta.Text)
					if lang.IsEnglish() { // "1.2B" is no "1.2b"
						moved = small(v.Delta.Text)
					}
					switch v.Delta.Dir {
					case "up":
						moved = lang.T("tăng %s", moved)
					case "down":
						moved = lang.T("giảm %s", moved)
					}
					text += ", " + moved + " " + v.Delta.Against
				}
				if f.Hint != "" && len(f.Trend) == 0 { // a line under the figure is nothing to talk about
					text += ", " + f.Hint
				}
				line(f.Label, text)
			}
		case KindChart, KindPanels:
			from, what := max(0, len(k.Labels)-mostTold), lang.T("mốc, là các mốc cuối")
			if k.Form == "bar" { // the largest come first
				from, what = 0, lang.Count(2, "mục")
			}
			partly(len(k.Labels), what)
			for i := from; i < min(from+mostTold, len(k.Labels)); i++ {
				var parts []string
				for _, s := range k.Series {
					if i < len(s.Values) && s.Values[i].OK {
						parts = append(parts, strings.TrimSpace(s.Name+" "+both(s.Values[i].V, cmp.Or(s.Unit, k.Unit))))
					}
				}
				if len(parts) > 0 {
					line(k.Labels[i], strings.Join(parts, "; "))
				}
			}
		case KindShare, KindAgeing, KindProgress:
			whole := 0.0
			for _, p := range k.Parts {
				whole += p.Value.V
			}
			for _, p := range k.Parts[:min(len(k.Parts), mostTold)] {
				if !p.Value.OK {
					continue
				}
				text := both(p.Value.V, k.Unit)
				if k.Kind == KindProgress && p.Target.OK && p.Target.V != 0 {
					text += lang.T(", đạt %s%% của %s", Plain(p.Value.V/p.Target.V*100, 1), both(p.Target.V, k.Unit))
				} else if k.Kind != KindProgress && whole != 0 {
					text += lang.T(", chiếm %s%%", Plain(p.Value.V/whole*100, 1))
				}
				line(p.Label, text)
			}
			partly(len(k.Parts), lang.Count(2, "mục"))
		case KindWaterfall:
			for _, p := range k.Parts {
				text := both(p.Value.V, k.Unit)
				if !p.Total && p.Value.V > 0 {
					text = "+" + text
				}
				line(p.Label, text)
			}
		case KindPoints: // without texts of a model these are what code found
			for _, x := range k.Items[:min(len(k.Items), mostTold)] {
				b.WriteString("- " + x.Text + "\n")
			}
			partly(len(k.Items), lang.Count(2, "mục"))
		case KindTable:
			for _, row := range k.Rows[:min(len(k.Rows), mostTold)] {
				var cells []string
				for i, c := range row {
					if text := told(c, k.Columns, i); text != "" {
						cells = append(cells, text)
					}
				}
				b.WriteString("- " + strings.Join(cells, "; ") + "\n")
			}
			partly(k.Count, lang.Count(2, "dòng"))
		case KindTasks, KindTimeline:
			today, dated := dayOf(r.Head.Day)
			partly(k.Count, lang.Count(2, "mục"))
			for _, x := range k.Items[:min(len(k.Items), mostTold)] {
				state := ""
				if due, ok := dayOf(x.Due); x.Done {
					state = lang.T("đã xong")
				} else if ok && dated && due.Before(today) {
					late := int(today.Sub(due).Hours() / 24)
					state = lang.T("trễ %d %s", late, lang.Count(late, "ngày"))
				}
				var rest []string
				for _, s := range []string{x.Detail, x.Who, Day(x.Due), Day(x.When), state} {
					if s != "" {
						rest = append(rest, s)
					}
				}
				line(x.Text, strings.Join(rest, "; "))
			}
		}
		if b.Len() == start { // nothing under the title
			text := b.String()[:before]
			b.Reset()
			b.WriteString(text)
		}
	}
	return strings.TrimSpace(b.String())
}

func both(v float64, unit string) string {
	full := Full(v, unit)
	if s := Short(v, unit); s != full && math.Abs(v) >= 1e6 {
		return s + " (" + full + ")"
	}
	return full
}

func told(cell any, columns []Column, i int) string {
	kind, title := "", ""
	if i < len(columns) {
		kind, title = columns[i].Kind, columns[i].Title
	}
	text := ""
	switch x := cell.(type) {
	case float64:
		text = Full(x, map[string]string{ColMoney: "đ", ColPercent: "%"}[kind])
	case string:
		text = strings.Join(strings.Fields(Day(x)), " ")
	}
	if text == "" || i == 0 {
		return text
	}
	return title + " " + text
}
