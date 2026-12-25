package report

import (
	"math"
	"strconv"

	"localai/internal/lang"
)

// The heights of two drawings over one time axis.
const (
	upperPanel = 130
	lowerPanel = 84
)

// panels draws each measure with its own scale, one above the other. The time stands under the lower one.
func (v *blockView) panels(b Block) {
	if len(b.Labels) < 2 || len(b.Series) < 2 {
		one := b
		one.Kind, one.Form, one.Unit = KindChart, b.Series[0].Form, b.Series[0].Unit
		one.Series = b.Series[:1]
		v.chart(one)
		return
	}
	widest := 0
	for i, s := range b.Series {
		p := blockView{Title: s.Name}
		height, colour := float64(upperPanel), ""
		if i > 0 {
			height, colour = lowerPanel, "c2"
		}
		p.draw(Block{Form: s.Form, Unit: s.Unit, Labels: b.Labels, Open: b.Open, Series: []Series{{Values: s.Values}}}, height, colour)
		if i == 0 {
			p.Plot.Height -= plotBottom - 6
			for k := range p.Plot.Slots {
				p.Plot.Slots[k].Label = ""
			}
		}
		for k := range p.Plot.Slots {
			if p.Plot.Slots[k].Show != "-" {
				p.Plot.Slots[k].Guide = plotTop + height
			}
		}
		widest = max(widest, p.Plot.AxisWidth)
		v.Panels = append(v.Panels, p)
	}
	for _, p := range v.Panels { // both begin at the same place, so that a month stands under itself
		p.Plot.AxisWidth, p.Plot.AxisText = widest, widest-8
	}
	v.Twin, v.Lines, v.Long = v.twin(b), 14, true
}

type stepView struct {
	Class, Label, Text, X, W, Mid string
	Y, H, TextY                   float64
	Total                         bool
	Link                          *linkView
	RowX, RowW                    string // the same step as a row, for a narrow page
}

type linkView struct {
	X1, X2 string
	Y      float64
}

// fall draws a waterfall. Every step says its amount with its sign, so that no colour has to be told from another.
func (v *blockView) fall(b Block) {
	type box struct{ lo, hi, end float64 }
	boxes := make([]box, len(b.Parts))
	at, lo, hi := 0.0, 0.0, 0.0
	for i, p := range b.Parts {
		from := at
		if at += p.Value.V; p.Total {
			from, at = 0, p.Value.V
		}
		boxes[i] = box{min(from, at), max(from, at), at}
		lo, hi = min(lo, boxes[i].lo), max(hi, boxes[i].hi)
	}
	if hi == lo {
		hi = lo + 1
	}
	y := func(x float64) float64 { return math.Round((plotTop+(hi-x)/(hi-lo)*plotHeight)*10) / 10 }
	v.FallHeight, v.FallZero = plotTop+plotHeight+2, y(0)
	slot := 100 / float64(len(b.Parts))
	v.Narrow = "n1"
	for k, w := range tableWidths[1:3] {
		if float64(len(b.Parts))*92 > w-40 {
			v.Narrow = "n" + strconv.Itoa(k+2)
		}
	}
	total, change := 0.0, 0.0
	for _, p := range b.Parts {
		if p.Total {
			total = max(total, math.Abs(p.Value.V))
		} else {
			change = max(change, math.Abs(p.Value.V))
		}
	}
	if change < total/20 { // hairlines between two walls: rows show them as well as it goes
		v.Narrow = "n0"
	}
	t := Block{Columns: []Column{{}, {Title: lang.As("report", "Số tiền"), Kind: kindOfUnit(b.Unit)}}}
	if !IsMoney(b.Unit) {
		t.Columns[1].Title = lang.T("Số lượng")
	}
	for i, p := range b.Parts {
		s := stepView{Label: p.Label, Text: brief(p.Value.V, b.Unit), Total: p.Total, Class: "tot", X: pct((float64(i) + 0.27) * slot), W: pct(slot * 0.46), Mid: pct((float64(i) + 0.5) * slot),
			Y: y(boxes[i].hi), H: math.Round(max(2, y(boxes[i].lo)-y(boxes[i].hi))*10) / 10}
		s.RowX, s.RowW = pct((boxes[i].lo-lo)/(hi-lo)*100), pct(max(0.6, (boxes[i].hi-boxes[i].lo)/(hi-lo)*100))
		if s.TextY = math.Round((s.Y-7)*10) / 10; !p.Total {
			if p.Value.V > 0 {
				s.Text = "+" + s.Text
			}
			switch {
			case p.Tone == Good:
				s.Class = "up"
			case p.Tone == Bad:
				s.Class = "dn"
			case p.Value.V > 0:
				s.Class = "flat"
			default:
				s.Class = "flat2"
			}
		}
		if i < len(b.Parts)-1 {
			s.Link = &linkView{pct((float64(i) + 0.73) * slot), pct((float64(i) + 1.27) * slot), y(boxes[i].end)}
		}
		v.Steps = append(v.Steps, s)
		t.Rows = append(t.Rows, []any{p.Label, p.Value.V})
	}
	v.Twin, v.Lines = table(t, len(t.Rows)), 9
	t.Title = b.Title
	v.Twin.fit(t)
}

type arcView struct {
	Class, Dash, Offset string
}

// ring draws the parts as a ring beside the list that names them in the same order.
func (v *blockView) ring(b Block) {
	const radius = 78.0
	round, whole, at := 2*math.Pi*radius, 0.0, 0.0
	for _, p := range b.Parts {
		whole += p.Value.V
	}
	if whole <= 0 || len(b.Parts) != len(v.Parts) || v.Whole == nil {
		return
	}
	two := func(x float64) string { return strconv.FormatFloat(x, 'f', 2, 64) }
	for i, p := range b.Parts {
		share := p.Value.V / whole
		length := max(1, share*round-3)
		v.Ring = append(v.Ring, arcView{Class: v.Parts[i].Class, Dash: two(length) + " " + two(round-length), Offset: two(-at * round)})
		at += share
	}
	v.Whole.Value, v.Lines = brief(whole, b.Unit), 10
}
