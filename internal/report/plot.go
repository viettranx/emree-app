package report

import (
	"cmp"
	"math"
	"slices"
	"strconv"
	"strings"

	"localai/internal/lang"
)

// The sizes of a chart in pixels. Across the page everything is a percentage, so that one drawing fits a phone and a wide screen
// without its text growing or shrinking.
const (
	plotTop    = 24
	plotHeight = 190
	plotBottom = 28
	thickest   = 26 // a column is never wider
)

type plotView struct {
	Height, AxisWidth, AxisText, LabelY int
	Ticks                               []tickView
	Lines                               []lineView
	Slots                               []slotView
}

type tickView struct {
	Y, TextY float64
	Label    string
	Zero     bool
}

type lineView struct {
	Class, Points, Area string
	Last                string // the piece to a value that is not whole yet
}

type slotView struct {
	X, Label, Show string
	Guide          float64 // where a line down to the lowest drawing ends
	Shift          float64 // of the label, to keep a long one inside the page
	Marks          []markView
}

type markView struct {
	Class, Path, Label, Show, Anchor string
	Dot, Open                        bool
	Wide                             string // the class that makes a column wider where the chart is
	Y, LabelX, LabelY                float64
}

// scale finds round steps that cover the values, always with zero among them.
func scale(lo, hi float64) (bottom, top, step float64) {
	lo, hi = min(lo, 0), max(hi, 0)
	if hi == lo {
		hi = 1
	}
	raw := (hi - lo) / 4
	power := math.Pow(10, math.Floor(math.Log10(raw)))
	step = power * 10
	for _, m := range []float64{1, 2, 2.5, 5} {
		if m*power >= raw {
			step = m * power
			break
		}
	}
	return math.Floor(lo/step) * step, math.Ceil(hi/step) * step, step
}

// The widths a chart is given at least, from a phone to a full line of a wide page, and the class that shows a label from each on.
var plotWidths = []struct {
	px    float64
	class string
}{{250, ""}, {380, "w1"}, {545, "w2"}, {730, "w3"}, {900, "w4"}}

// shows gives each of n labels the class that hides it while the chart is too narrow for all of them: every second, fourth or eighth is left,
// counted from the last, which is the newest.
func shows(n int, widest string, marks int) []string {
	need := float64(len([]rune(widest)))*6.6 + 12
	out := make([]string, n)
	for i := range out {
		out[i] = "-"
		for _, w := range plotWidths {
			every := 1
			for float64(every)*w.px/float64(n*marks) < need {
				every *= 2
			}
			if (n-1-i)%every == 0 {
				out[i] = w.class
				break
			}
		}
	}
	return out
}

// room gives each value over a column the class that hides it while the chart is too narrow: a value may lie neither on another one nor on
// a higher column beside it. The last and the highest are placed first. Left says that some have no room at any width. A zero is not written out.
func room(values []Num, texts []string, y func(float64) float64) (show []string, left bool) {
	n := len(values)
	show = make([]string, n)
	var order []int
	for i := n - 1; i >= 0; i-- {
		if show[i] = "-"; values[i].OK && values[i].V != 0 {
			order = append(order, i)
		}
	}
	if len(order) == 0 {
		return show, false
	}
	high := slices.MaxFunc(order, func(a, b int) int { return cmp.Compare(math.Abs(values[a].V), math.Abs(values[b].V)) })
	order = slices.Insert(order, 1, high)
	half := func(i int) float64 { return float64(len([]rune(texts[i])))*3.4 + 2 }
	bar := math.Floor(min(thickest, max(2, 175/float64(n)))) / 2
	for _, w := range plotWidths {
		slot := w.px / float64(n)
		for _, i := range order {
			free := show[i] == "-" && half(i) < (float64(i)+0.5)*slot+4 // the axis stands on the left
			for k := 0; k < n && free; k++ {
				away := math.Abs(float64(k-i)) * slot
				if k == i || !values[k].OK {
					continue
				}
				on := show[k] != "-" && away < half(i)+half(k)+2 && math.Abs(y(values[k].V)-y(values[i].V)) < 16
				under := away < half(i)+bar && (values[i].V > 0 && values[k].V > values[i].V && y(values[i].V)-y(values[k].V) > 4 || values[i].V < 0 && values[k].V < values[i].V && y(values[k].V)-y(values[i].V) > 4)
				free = !on && !under
			}
			if free {
				show[i] = w.class
			}
		}
	}
	return show, slices.ContainsFunc(order, func(i int) bool { return show[i] == "-" })
}

func longest(list []string) string {
	out := ""
	for _, s := range list {
		if len([]rune(s)) > len([]rune(out)) {
			out = s
		}
	}
	return out
}

func px(v float64) string { return strconv.FormatFloat(v, 'f', 1, 64) }

// chart draws columns and lines over time, or ranked bars. One value alone is a figure, not a chart.
func (v *blockView) chart(b Block) {
	n := len(b.Labels)
	if n == 1 {
		v.Kind = KindFigures
		for _, s := range b.Series {
			label := b.Labels[0]
			if len(b.Series) > 1 {
				label = s.Name + ", " + label
			}
			v.Figures = append(v.Figures, figure(Figure{Label: label, Value: s.Values[0], Unit: b.Unit}, ""))
		}
		v.Across = across[len(v.Figures)]
		return
	}
	if b.Form == "bar" {
		v.bars(b)
		return
	}
	if b.Form == "calendar" {
		v.calendar(b)
		return
	}
	v.draw(b, plotHeight, "")
	v.Twin, v.Lines = v.twin(b), 8
}

// draw makes the drawing of columns and lines. It says whether every value is written out. A colour is given for one of several drawings.
func (v *blockView) draw(b Block, plotHeight float64, colour string) bool {
	n, stack, mirror := len(b.Labels), b.Form == "stack", b.Form == "mirror"
	if mirror { // the second one hangs under the line of zero
		down := Series{Name: b.Series[1].Name}
		for _, x := range b.Series[1].Values {
			down.Values = append(down.Values, Num{V: -x.V, OK: x.OK})
		}
		b.Series = []Series{b.Series[0], down}
	}
	lo, hi := 0.0, 0.0
	for i := range n {
		up, down := 0.0, 0.0
		for _, s := range b.Series {
			if x := s.Values[i]; x.OK {
				up, down = up+max(x.V, 0), down+min(x.V, 0)
				lo, hi = min(lo, x.V), max(hi, x.V)
			}
		}
		if stack {
			lo, hi = min(lo, down), max(hi, up)
		}
	}
	bottom, top, step := scale(lo, hi)
	if b.Form != "line" && bottom == -step && -lo < step*0.3 { // a little below zero needs no whole step
		bottom = -step / 2
	}
	if b.Form == "line" && lo < 0 && lo-bottom < (top-bottom)/8 { // room for the value under the lowest point
		bottom -= step
	}
	y := func(x float64) float64 { return plotTop + (top-x)/(top-bottom)*plotHeight }
	p := &plotView{Height: plotTop + int(plotHeight) + plotBottom, LabelY: plotTop + int(plotHeight) + 19}
	var tickLabels []string
	for t := math.Ceil(bottom/step) * step; t <= top+step/2; t += step {
		if math.Abs(t) < step/1e6 {
			t = 0
		}
		p.Ticks = append(p.Ticks, tickView{Y: y(t), TextY: y(t) + 4, Label: brief(shown(t, mirror), b.Unit), Zero: t == 0})
		tickLabels = append(tickLabels, brief(shown(t, mirror), b.Unit))
	}
	p.AxisWidth = int(float64(len([]rune(longest(tickLabels))))*6.4) + 14
	p.AxisText = p.AxisWidth - 8

	many := len(b.Series) > 1
	class := func(k int) string {
		if mirror {
			return []string{"up", "s0"}[k]
		}
		if many {
			return "c" + strconv.Itoa(k+1)
		}
		if colour != "" {
			return colour
		}
		return "s0"
	}
	for k, s := range b.Series {
		if many {
			v.Legend = append(v.Legend, legendView{Class: class(k), Label: s.Name, Only: onlyOf(b.Split, s.Name)})
		}
	}
	x := func(i int) float64 { return (float64(i) + 0.5) / float64(n) * 100 }
	labelShow := shows(n, longest(b.Labels), 1)
	for i, l := range b.Labels {
		p.Slots = append(p.Slots, slotView{X: pct(x(i)), Label: l, Show: labelShow[i]})
		if labelShow[i] == "-" {
			p.Slots[i].Label = ""
		}
	}
	if last := &p.Slots[n-1]; n > 7 && lang.IsEnglish() { // "21–27 Dec" is wider than "21–27/12"
		last.Shift = -math.Round(max(0, float64(len([]rune(last.Label)))*3.3-12))
	}
	// Which values are written out: all of them while they fit, otherwise the last one and the extremes. The table under the chart has every one.
	all := true
	floor, under := make([]float64, n), make([]float64, n) // of a stack: how far it reaches already, above and below the line of zero
	for k, s := range b.Series {
		var texts []string
		for _, x := range s.Values {
			texts = append(texts, brief(x.V, b.Unit))
		}
		show := make([]string, n)
		switch {
		case b.Form != "line" && !stack && !many:
			var some bool
			if show, some = room(s.Values, texts, y); some {
				all = false
			}
		case n <= 24 && !many && colour == "":
			show = shows(n, longest(texts), 1)
			for i := range show { // on a narrow page a value between many points would lie on the line
				if n > 12 && i < n-1 && show[i] != "-" && show[i] != "w3" && show[i] != "w4" {
					show[i] = "w2"
				}
			}
		default:
			all = false
			for i := range show {
				show[i] = "-"
			}
			if !many || b.Form == "line" {
				hiAt, loAt, last := -1, -1, -1
				for i, x := range s.Values {
					if !x.OK {
						continue
					}
					if last = i; hiAt < 0 || x.V > s.Values[hiAt].V {
						hiAt = i
					}
					if loAt < 0 || x.V < s.Values[loAt].V {
						loAt = i
					}
				}
				for _, i := range []int{last, hiAt, loAt} {
					if i >= 0 && (i == last || texts[i] != texts[last]) && (!many || i == last) && s.Values[i].V != 0 && !slices.ContainsFunc([]int{hiAt, loAt, last}, func(k int) bool {
						return k >= 0 && k != i && show[k] == "" && math.Abs(float64(k-i))*plotWidths[0].px/float64(n) < float64(len([]rune(longest(texts))))*6.6+18
					}) {
						show[i] = ""
					}
				}
			}
		}
		if b.Form == "line" {
			var pts []string
			first, lastX := -1.0, 0.0
			for i, val := range s.Values {
				if !val.OK {
					continue
				}
				if first < 0 {
					first = x(i)
				}
				lastX = x(i)
				pts = append(pts, px(x(i))+","+px(y(val.V)))
				m := markView{Class: class(k), Dot: n <= 14 && colour == "" || i == n-1 || show[i] == "", Y: y(val.V), Show: show[i], Anchor: "middle", LabelY: y(val.V) - 10}
				if around := neighbours(s.Values, i); val.V < around && y(val.V)+20 < plotTop+plotHeight { // in a dip the line leaves upwards, so the value stands below
					m.LabelY = y(val.V) + 18
				}
				if show[i] != "-" {
					m.Label = texts[i]
				}
				switch { // at the edges a value in the middle of its point would leave the chart
				case i == 0 && n > 12:
					m.Anchor, m.LabelX = "start", -4
				case i == n-1 && n > 12:
					m.Anchor, m.LabelX = "end", 4
				}
				if colour != "" && i == n-1 {
					m.Anchor, m.LabelX = "end", 8
				}
				if many && m.Label != "" { // the last values of several lines stand beside their ends
					m.Anchor, m.LabelX, m.LabelY = "end", -8, y(val.V)-8
				}
				p.Slots[i].Marks = append(p.Slots[i].Marks, m)
			}
			l := lineView{Class: class(k), Points: strings.Join(pts, " ")}
			whole := l.Points
			if b.Open && len(pts) > 2 && s.Values[n-1].OK {
				l.Points, l.Last = strings.Join(pts[:len(pts)-1], " "), strings.Join(pts[len(pts)-2:], " ")
			}
			if !many && len(pts) > 1 {
				l.Area = px(first) + "," + px(y(0)) + " " + whole + " " + px(lastX) + "," + px(y(0))
			}
			if len(pts) > 1 {
				p.Lines = append(p.Lines, l)
			}
			continue
		}
		if stack {
			width := math.Floor(min(thickest, max(3, 175/float64(n))))
			for i, val := range s.Values {
				if val.OK && val.V > 0 {
					p.Slots[i].Marks = append(p.Slots[i].Marks, markView{Class: class(k), Path: layer(width, y(floor[i]), y(floor[i]+val.V)), Wide: wide(width), Open: b.Open && i == n-1})
					floor[i] += val.V
				} else if val.OK && val.V < 0 { // goods that came back hang under the line
					p.Slots[i].Marks = append(p.Slots[i].Marks, markView{Class: class(k), Path: layer(width, y(under[i]), y(under[i]+val.V)), Wide: wide(width), Open: b.Open && i == n-1})
					under[i] += val.V
				}
			}
			continue
		}
		// On the narrowest page a group of columns takes seven tenths of its place, so that groups stay apart.
		width := math.Floor(min(thickest, max(2, (175/float64(n)-2*float64(len(b.Series)-1))/float64(len(b.Series)))))
		left := -(float64(len(b.Series))*(width+2)-2)/2 + float64(k)*(width+2)
		if mirror {
			width = math.Floor(min(thickest, max(3, 200/float64(n))))
			left = -width / 2
		}
		for i, val := range s.Values {
			if !val.OK {
				continue
			}
			m := markView{Class: class(k), Show: show[i], Anchor: "middle", LabelX: left + width/2, LabelY: y(val.V) - 6}
			if val.V < 0 {
				m.LabelY = y(val.V) + 15
			}
			if show[i] != "-" {
				m.Label = texts[i]
			}
			m.Path, m.Wide, m.Open = column(left, width, y(0), y(val.V)), wide(width), b.Open && i == n-1
			p.Slots[i].Marks = append(p.Slots[i].Marks, m)
		}
	}
	v.Plot = p
	return all
}

// shown is what the axis says: below the line of a mirror there are amounts too, not negative ones.
func shown(v float64, mirror bool) float64 {
	if mirror {
		return math.Abs(v)
	}
	return v
}

// wide makes a column broader on a wider page. Its width is set for the narrowest one.
func wide(width float64) string {
	switch {
	case width <= thickest*0.6:
		return "g2"
	case width <= thickest*0.85:
		return "g1"
	}
	return ""
}

// layer is one part of a stacked column, with a thin gap over the one below it.
func layer(width, from, to float64) string {
	if from-to > 3 {
		from -= 1.5
	} else if to-from > 3 {
		from += 1.5
	}
	return "M" + px(-width/2) + " " + px(from) + "V" + px(to) + "H" + px(width/2) + "V" + px(from) + "Z"
}

// neighbours is the mean of the values beside a point.
func neighbours(values []Num, i int) float64 {
	sum, n := 0.0, 0
	for _, k := range []int{i - 1, i + 1} {
		if k >= 0 && k < len(values) && values[k].OK {
			sum, n = sum+values[k].V, n+1
		}
	}
	if n == 0 {
		return values[i].V
	}
	return sum / float64(n)
}

// column is a bar that is square on the line of zero and round at its end.
func column(left, width, zero, end float64) string {
	if math.Abs(end-zero) < 0.5 {
		return ""
	}
	r := min(4, width/2, math.Abs(end-zero))
	if end > zero { // below zero the bar hangs down
		r = -r
	}
	return "M" + px(left) + " " + px(zero) + "V" + px(end+r) + "Q" + px(left) + " " + px(end) + " " + px(left+math.Abs(r)) + " " + px(end) +
		"H" + px(left+width-math.Abs(r)) + "Q" + px(left+width) + " " + px(end) + " " + px(left+width) + " " + px(end+r) + "V" + px(zero) + "Z"
}

// twin is the table of a chart: every value, also those the drawing has no room to write out.
func (v *blockView) twin(b Block) *tableView {
	t := Block{Columns: []Column{{}}}
	for _, s := range b.Series {
		kind := kindOfUnit(cmp.Or(s.Unit, b.Unit))
		title := s.Name
		if title == "" {
			title = b.Title
		}
		t.Columns = append(t.Columns, Column{Title: title, Kind: kind})
	}
	if b.Form == "stack" {
		t.Columns = append(t.Columns, Column{Title: lang.T("Tổng"), Kind: kindOfUnit(b.Unit)})
	}
	for i, l := range b.Labels {
		row, sum := []any{l}, 0.0
		for _, s := range b.Series {
			if s.Values[i].OK {
				sum += s.Values[i].V
				row = append(row, s.Values[i].V)
			} else {
				row = append(row, nil)
			}
		}
		if b.Form == "stack" {
			row = append(row, sum)
		}
		t.Rows = append(t.Rows, row)
	}
	out := table(t, len(t.Rows))
	t.Title = b.Title
	out.fit(t)
	return out
}

func kindOfUnit(unit string) string {
	switch {
	case IsMoney(unit):
		return ColMoney
	case unit == "%":
		return ColPercent
	}
	return ColNumber
}

// bars draws one series as rows: a name, a bar and the value, which is the form that has room for long names.
func (v *blockView) bars(b Block) {
	s := b.Series[0]
	if n := len(b.Labels) - 1; n > 1 && isRest(b.Labels[n]) && s.Values[n].OK { // many small ones together would make every single bar short
		largest := 0.0
		for _, x := range s.Values[:n] {
			largest = max(largest, x.V)
		}
		if s.Values[n].V > largest {
			v.Note = add(restNote(b.Labels[n], s.Values[n].V, b.Unit), v.Note)
			s.Values = s.Values[:n]
		}
	}
	lo, hi := 0.0, 0.0
	for _, x := range s.Values {
		if x.OK {
			lo, hi = min(lo, x.V), max(hi, x.V)
		}
	}
	if hi == lo {
		hi = lo + 1
	}
	zero := -lo / (hi - lo) * 100
	for i, x := range s.Values {
		if !x.OK {
			continue
		}
		bar := barView{Rest: isRest(b.Labels[i]), Label: b.Labels[i], Only: onlyOf(b.Role, b.Labels[i]), Value: Short(x.V, b.Unit), Full: Full(x.V, b.Unit), X: pct(zero + min(x.V, 0)/(hi-lo)*100), W: pct(math.Abs(x.V) / (hi - lo) * 100)}
		if lo < 0 {
			bar.Zero = pct(zero)
		}
		v.Bars = append(v.Bars, bar)
	}
}
