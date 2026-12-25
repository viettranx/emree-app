package report

import (
	"cmp"
	"math"
	"slices"
	"strconv"
	"strings"

	"localai/internal/lang"
)

// Two forms made of boxes: parts of a whole as tiles, and the days of a month as a calendar.

const (
	treeWide = 1000.0 // the width tiles are laid out for; on the page it is all there is
	treeHigh = 290.0
	mostHues = 5

	mostNameLines = 4
)

type tileLine struct {
	Text string
	Y    int
}

type tileView struct {
	Class, X, W, Value, Full string
	Name                     []tileLine // a long name takes several lines
	NameAt, ValueAt          string     // the classes that show the texts from the width on where they fit
	Y, H                     float64
	ValueY                   int
}

// tree draws each part as a tile whose area is its amount. Names that have no room stand in the table under it.
func (v *blockView) tree(b Block) {
	parts := slices.Clone(b.Parts)
	slices.SortStableFunc(parts, func(x, y Part) int { return cmp.Compare(y.Value.V, x.Value.V) })
	whole, rest := 0.0, 0.0
	var groups []string
	sums := map[string]float64{}
	for _, p := range parts {
		if whole += p.Value.V; isRest(p.Label) {
			rest = p.Value.V
			continue
		}
		if sums[p.Group] += p.Value.V; !slices.Contains(groups, p.Group) {
			groups = append(groups, p.Group)
		}
	}
	if whole <= 0 {
		return
	}
	hue := func(p Part) string {
		if len(groups) < 2 {
			return "s0"
		}
		if i := slices.Index(groups, p.Group); i < mostHues && p.Group != "" {
			return "c" + strconv.Itoa(i+1)
		}
		return "c7"
	}
	slices.SortStableFunc(groups, func(x, y string) int { return cmp.Compare(sums[y], sums[x]) }) // as in a ring of the same groups, so that the colours agree
	if len(groups) > 1 {
		for i, g := range groups {
			if i >= mostHues || g == "" {
				continue
			}
			l := legendView{Class: "c" + strconv.Itoa(i+1), Label: g}
			if rest == 0 { // otherwise the tiles are not all of the group
				l.Value = Plain(sums[g]/whole*100, 1) + "%"
			}
			v.Legend = append(v.Legend, l)
		}
		if len(groups) > mostHues {
			v.Legend = append(v.Legend, legendView{Class: "c7", Label: lang.T("Nhóm khác")})
		}
	}
	twinned := parts
	if rest > whole/4 { // many small ones together would leave no room for the names of the others
		i := slices.IndexFunc(parts, func(p Part) bool { return isRest(p.Label) })
		v.Note = add(restNote(parts[i].Label, rest, b.Unit), v.Note)
		parts = slices.Delete(slices.Clone(parts), i, i+1)
	} else {
		rest = 0
	}
	areas := make([]float64, len(parts))
	for i, p := range parts {
		areas[i] = p.Value.V / (whole - rest) * treeWide * treeHigh
	}
	twin := Block{Title: b.Title, Columns: []Column{{}, {Title: lang.T("Giá trị"), Kind: kindOfUnit(b.Unit)}, {Title: lang.T("Tỷ trọng"), Kind: ColPercent}}}
	for i, r := range squares(areas, treeWide, treeHigh) {
		p := parts[i]
		t := tileView{Class: hue(p), X: pct(r.x / treeWide * 100), W: pct(r.w / treeWide * 100), Y: math.Round(r.y*10) / 10, H: math.Round(r.h*10) / 10,
			Value: Short(p.Value.V, b.Unit), Full: p.Label + ": " + Full(p.Value.V, b.Unit)}
		fits := func(text string, high float64) string {
			for _, w := range plotWidths {
				if r.h >= high && r.w/treeWide*w.px >= float64(len([]rune(text)))*7.1+22 {
					return w.class
				}
			}
			return "-"
		}
		t.NameAt = "-"
		for n := 1; n <= mostNameLines && t.NameAt != ""; n++ { // two lines where that helps a narrow page, more only where the name has no room otherwise
			lines := wrapped(p.Label, n)
			at := fits(longest(lines), float64(12+16*len(lines)))
			if len(lines) < n || at == "-" || t.NameAt != "-" && (n > 2 || at >= t.NameAt) {
				continue
			}
			t.NameAt, t.Name = at, nil
			for i, l := range lines {
				t.Name = append(t.Name, tileLine{l, 21 + 16*i})
			}
		}
		if t.NameAt == "-" { // the start of a very long name is better than none; pointing at the tile and the table give all of it
			words := strings.Fields(p.Label)
			for n := len(words) - 1; n >= 2 && t.NameAt == "-"; n-- {
				lines := wrapped(strings.TrimRight(strings.Join(words[:n], " "), ",.-–")+"…", 3)
				if t.NameAt = fits(longest(lines), float64(12+16*len(lines))); t.NameAt != "-" {
					for i, l := range lines {
						t.Name = append(t.Name, tileLine{l, 21 + 16*i})
					}
				}
			}
		}
		t.ValueY = 23 + 16*len(t.Name)
		if t.ValueAt = fits(t.Value, float64(t.ValueY)+9); t.NameAt == "-" {
			t.ValueAt = "-"
		} else if t.ValueAt != "-" {
			t.ValueAt = max(t.ValueAt, t.NameAt)
		}
		v.Tree = append(v.Tree, t)
	}
	for _, p := range twinned {
		twin.Rows = append(twin.Rows, []any{p.Label, p.Value.V, p.Value.V / whole * 100})
	}
	v.TreeHeight, v.Parts, v.Lines, v.Long = int(treeHigh), nil, 12, false
	v.Twin = table(twin, len(twin.Rows))
	v.Twin.fit(twin)
}

// wrapped breaks a name into at most n lines, each as short as it can be.
func wrapped(name string, n int) []string {
	words := strings.Fields(name)
	for width := len([]rune(longest(words))); ; width++ {
		var lines []string
		for _, w := range words {
			if k := len(lines) - 1; k >= 0 && len([]rune(lines[k]))+1+len([]rune(w)) <= width {
				lines[k] += " " + w
			} else {
				lines = append(lines, w)
			}
		}
		if len(lines) <= n {
			return lines
		}
	}
}

type box struct{ x, y, w, h float64 }

// squares fills a box with areas, the largest first, so that every one is as close to a square as it can be.
func squares(areas []float64, w, h float64) []box {
	out := make([]box, 0, len(areas))
	free := box{0, 0, w, h}
	for at := 0; at < len(areas); {
		side := min(free.w, free.h)
		sum, n, worst := 0.0, 0, math.Inf(1)
		for k := at; k < len(areas); k++ {
			s := sum + areas[k]
			thick := s / side
			ratio := 0.0
			for _, a := range areas[at : k+1] {
				long := a / thick
				ratio = max(ratio, long/thick, thick/long)
			}
			if ratio > worst {
				break
			}
			sum, n, worst = s, n+1, ratio
		}
		thick, along := sum/side, 0.0
		for _, a := range areas[at : at+n] {
			long := a / thick
			if free.w >= free.h {
				out = append(out, box{free.x, free.y + along, thick, long})
			} else {
				out = append(out, box{free.x + along, free.y, long, thick})
			}
			along += long
		}
		if free.w >= free.h {
			free.x, free.w = free.x+thick, free.w-thick
		} else {
			free.y, free.h = free.y+thick, free.h-thick
		}
		at += n
	}
	return out
}

const dayHigh = 42

type calendarView struct {
	Height int
	Heads  []slotView
	Days   []dayView
}

type dayView struct {
	X, Mid, Class, Day, Value, Full string
	Y                               int
}

// calendar draws each day as a box that is the darker the more there is.
func (v *blockView) calendar(b Block) {
	first, _ := dayOf(b.First)
	c := &calendarView{}
	for i, d := range weekdays {
		c.Heads = append(c.Heads, slotView{X: pct((float64(i) + 0.5) / 7 * 100), Label: lang.T(d)})
	}
	most := 0.0
	for _, x := range b.Series[0].Values {
		most = max(most, x.V)
	}
	offset := (int(first.Weekday()) + 6) % 7
	for i, x := range b.Series[0].Values {
		day, at := first.AddDate(0, 0, i), offset+i
		d := dayView{X: pct(float64(at%7) / 7 * 100), Mid: pct((float64(at%7) + 0.5) / 7 * 100), Y: 24 + at/7*dayHigh, Day: strconv.Itoa(day.Day()), Class: "h0"}
		if d.Full = lang.ShortDay(day) + ": "; x.OK {
			d.Full += Full(x.V, b.Unit)
		} else {
			d.Full += lang.T("không có dữ liệu")
			d.Class = "none"
		}
		if x.OK && x.V > 0 {
			d.Class, d.Value = "h"+strconv.Itoa(max(1, int(math.Ceil(x.V/most*4)))), brief(x.V, b.Unit)
		}
		if day.Day() == 1 && i > 0 {
			if d.Day = day.Format("2/1"); lang.IsEnglish() {
				d.Day = lang.ShortDay(day)
			}
		}
		c.Height = d.Y + dayHigh
		c.Days = append(c.Days, d)
	}
	v.Calendar, v.Twin, v.Lines = c, v.twin(b), 11
}
