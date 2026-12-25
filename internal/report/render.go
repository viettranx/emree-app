package report

import (
	"cmp"
	"crypto/sha256"
	_ "embed"
	"encoding/base64"
	"html/template"
	"io"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"localai/internal/lang"
)

// Options are the settings of the page.
type Options struct {
	Accent string // the one colour of the brand, usualAccent when empty or not a colour
	Footer string // a line at the foot, such as the name of the company; nothing when empty
	Rows   int    // the most rows a table shows; 200 when zero

	More     string // a line about what was left out
	Contents string // a second line at the foot: what the file holds
	Theme    string // light or dark; when empty the page follows the device of the reader
	App      bool   // the page stands in a frame of the app: values that can be filtered by are marked, blocks carry their ids
	Edit     bool   // and its blocks can be chosen
}

const (
	usualAccent = "#d95f1e"
	shownRows   = 200
	darkCard    = "#1b1a18"
)

//go:embed page.css
var css string

//go:embed page-dark.css
var darkCSS string

//go:embed page.gohtml
var source string

var pageTemplate = template.Must(template.New("page").Funcs(template.FuncMap{"whole": whole, "unbroken": unbroken, "against": against, "t": own, "language": lang.Code}).Parse(source))

var withUnit = regexp.MustCompile(`(\d) (mg|kg|g|ml|l|mm|cm|m|W|V)\b`)

// against keeps the amount on one line. Only the page has these spaces: what the model reads has plain ones.
func against(s string) string {
	i := strings.IndexFunc(s, func(r rune) bool { return r >= '0' && r <= '9' || r == '-' || r == '−' })
	if i < 0 {
		return s
	}
	return s[:i] + strings.ReplaceAll(s[i:], " ", "\u00a0")
}

// whole keeps a number and its short unit on one line.
var spanInText = regexp.MustCompile(`(\d)–(\d)`)

// unbroken keeps the days of "1–24 Nov" on one line. The Vietnamese way of writing them does so by itself.
func unbroken(s string) string {
	if !lang.IsEnglish() {
		return s
	}
	return spanInText.ReplaceAllString(s, "$1\u2060–\u2060$2")
}

func whole(s string) string { return withUnit.ReplaceAllString(s, "$1\u00a0$2") }

var hexColour = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

type page struct {
	Title, CSP, Scheme, Class string
	CSS                       template.CSS
	Head                      Head
	Facts                     []Fact
	Body                      viewPart
	Views                     []viewPart
	Footer                    []string
}

// viewPart is everything under the head of the page, once or for each choice of its switch.
type viewPart struct {
	N      int
	Label  string
	Facts  []Fact
	Blocks []blockView
	How    *howView
}

// howView is the folded part at the foot: what the checks found, and how the numbers are computed.
type howView struct {
	Notices []string
	Methods []Explained
}

// Render writes a report as one HTML file that needs nothing else: no script, no request to anywhere, and a policy in the file that forbids both.
// Every text of the report is escaped; the only thing a report decides about the page is what stands on it.
func Render(w io.Writer, r Report, o Options) error {
	r = r.clean()
	if !hexColour.MatchString(o.Accent) {
		o.Accent = usualAccent
	}
	if o.Rows <= 0 {
		o.Rows = shownRows
	}
	// The style is ours alone, so the policy can name it by its hash and refuse every other style, also one in an attribute.
	style := ":root{--accent-light:" + readable(o.Accent, "#ffffff", 4.5) + ";--accent-dark:" + readable(o.Accent, darkCard, 4.5) +
		";--mark-light:" + readable(o.Accent, "#ffffff", 3) + ";--mark-dark:" + readable(o.Accent, darkCard, 3) + "}\n" + css
	p := page{Title: r.Head.Title, Head: r.Head, Scheme: "light dark"}
	switch o.Theme {
	case "light":
		p.Scheme = o.Theme
	case "dark":
		p.Scheme = o.Theme
		style += "@media screen{" + darkCSS + "}"
	default:
		style += "@media screen and (prefers-color-scheme:dark){" + darkCSS + "}"
	}
	for i := range r.Views {
		n := strconv.Itoa(i)
		style += "\n#v" + n + ":checked~.views>.view:nth-child(" + strconv.Itoa(i+1) + "){display:block}" +
			"#v" + n + ":checked~.switch label[for=v" + n + "]{background:var(--accent);border-color:var(--accent);color:var(--card)}" +
			"#v" + n + ":checked~.switch label[for=v" + n + "] svg{display:block}" +
			"#v" + n + ":focus-visible~.switch label[for=v" + n + "]{outline:2px solid var(--accent);outline-offset:3px}"
	}
	style = strings.ReplaceAll(style, "\r\n", "\n") // a browser does this before it takes the hash, and a checkout on Windows may have the other line ends
	sum := sha256.Sum256([]byte(style))
	p.CSS = template.CSS(style)
	p.CSP = "default-src 'none'; style-src 'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "'; base-uri 'none'; form-action 'none'"
	if p.Title == "" {
		p.Title = lang.T("Báo cáo")
	}
	if o.App {
		p.Class = "app"
	}
	if o.Edit {
		p.Class = strings.TrimSpace(p.Class + " edit")
	}
	for _, l := range []string{o.Footer, o.More, o.Contents} {
		if l = line(l, maxTitle); l != "" {
			p.Footer = append(p.Footer, l)
		}
	}
	p.Body = r.part(o)
	p.Facts = p.Body.Facts
	for i, v := range r.Views {
		part := v.Report.part(o)
		part.N, part.Label = i, v.Label
		p.Views = append(p.Views, part)
	}
	return pageTemplate.Execute(w, p)
}

// part draws the blocks of a report.
func (r Report) part(o Options) (p viewPart) {
	for _, f := range append(append([]Fact{{lang.T("Kỳ báo cáo"), r.Head.Period}, {own("So với"), r.Head.Compare}}, r.Head.Facts...), Fact{lang.T("Người lập"), r.Head.PreparedBy}, Fact{lang.T("Ngày lập"), Day(r.Head.Day)}) {
		if f.Value != "" {
			p.Facts = append(p.Facts, f)
		}
	}
	for _, b := range r.Blocks {
		people := slices.Contains(ofPeople, b.Role)
		if !o.App {
			b.Role, b.Split, b.ID = "", "", ""
		}
		v := view(b, r.Head, o)
		if people {
			v.monograms()
		}
		p.Blocks = append(p.Blocks, v)
	}
	if len(r.Notices)+len(r.Methods) > 0 {
		p.How = &howView{Methods: r.Methods}
		for _, n := range r.Notices {
			p.How.Notices = append(p.How.Notices, n.Text)
		}
	}
	// Two half blocks in a row share a line when they are about as tall: a long list beside a short one leaves half a card empty.
	// One alone takes the whole line, so that no hole is left beside it.
	half := func(i int) bool {
		return i < len(r.Blocks) && r.Blocks[i].Half && r.Blocks[i].Kind != KindFigures && r.Blocks[i].Kind != KindSignatures
	}
	for i := range p.Blocks {
		switch a, b := p.Blocks[i].Lines, 0; {
		case half(i) && i > 0 && p.Blocks[i-1].Span == "first":
			p.Blocks[i].Span = "second"
			if a, b := p.Blocks[i-1].Ring != nil, p.Blocks[i].Ring != nil; a != b { // a ring needs less room than what stands beside it
				p.Blocks[i-1].Span, p.Blocks[i].Span = "first wide", "second narrow"
				if a {
					p.Blocks[i-1].Span, p.Blocks[i].Span = "first narrow", "second wide"
				}
			}
		case half(i) && half(i+1):
			if b = p.Blocks[i+1].Lines; 5*max(a, b) <= 8*min(a, b) {
				p.Blocks[i].Span = "first"
				break
			}
			fallthrough
		default:
			p.Blocks[i].Span = "full"
			if v := &p.Blocks[i]; v.Ring != nil { // a ring on a whole line has its names far from their shares
				v.Ring = nil
			}
		}
	}
	return p
}

// The roles whose values are names of people or firms: a list of them carries their initials.
var ofPeople = []string{"staff", "customer", "partner"}

// firms are words that names of companies begin with. Their last letters say nothing.
var firms = []string{"công ty", "cty", "doanh nghiệp", "tập đoàn", "cửa hàng", "ngân hàng", "hộ kinh doanh"}

// firmWords stand anywhere in an English name of one, in the form of plainName.
var firmWords = []string{"ltd", "limited", "inc", "llc", "corp", "corporation", "co", "company", "group", "bank", "shop", "store"}

// monograms puts initials before the names of a list, when all of them are names of people or short ones.
func (v *blockView) monograms() {
	var names []string
	for _, x := range v.Bars {
		names = append(names, x.Label)
	}
	for _, x := range v.Meters {
		names = append(names, x.Label)
	}
	for _, n := range names {
		small := strings.ToLower(n)
		if !isRest(n) && (strings.ContainsAny(n, "0123456789") || slices.ContainsFunc(firms, func(f string) bool { return strings.HasPrefix(small, f) }) || lang.IsEnglish() && hasAny(plainName(n), firmWords)) {
			return
		}
	}
	for i, x := range v.Bars {
		if !isRest(x.Label) {
			v.Bars[i].Mono = initials(x.Label)
		}
	}
	for i, x := range v.Meters {
		v.Meters[i].Mono = initials(x.Label)
	}
}

func initials(name string) string {
	words := strings.Fields(name)
	out := ""
	for _, w := range words[max(0, len(words)-2):] {
		out += strings.ToUpper(string([]rune(w)[0]))
	}
	return out
}

// onlyOf is what a click on a label filters by. Several values under one label, or no value, cannot be chosen.
func onlyOf(role, label string) string {
	if role == "" || label == "" || isRest(label) {
		return ""
	}
	return role + ":" + label
}

type blockView struct {
	Kind, ID, Title, Note, Text, Span string
	Long                              bool // may run over several pages of paper
	Lines                             int  // roughly how tall the block is
	Across                            int
	Figures                           []figureView
	Legend                            []legendView
	Plot                              *plotView
	Twin                              *tableView
	Panels                            []blockView
	Steps                             []stepView
	FallHeight, FallZero              float64
	Narrow                            string // the class of the width from which the steps stand side by side
	Ring                              []arcView
	Tree                              []tileView
	TreeHeight                        int
	Calendar                          *calendarView
	Tint                              string // the tone of the whole card
	Bars                              []barView
	Meters                            []meterView
	Parts                             []partView
	Counted                           bool
	Whole                             *partView
	Table                             *tableView
	Items, Key                        []itemView
	Signers                           []Signer
	Marked                            []mdBlock
}

type figureView struct {
	Label, Value, Unit, Full, Hint string
	Delta                          *deltaView
	Spark, SparkOf                 string // the line, and what it shows
}

type deltaView struct{ Text, Dir, Tone, Against, Before, Full string } // Before is Against in short, for the page: its head says once which days the earlier ones are

type legendView struct{ Class, Label, Only, Value string }

type barView struct {
	Mono, Label, Only, Value, Full, X, W, Zero string
	Rest                                       bool // many small ones together, which have no place in the ranking
}

type meterView struct {
	Mono, Label, Only, Value, Full, Detail, W, Goal, Tone string    // Goal is where the plan stands when more than it was reached
	Cells                                                 []cellBar // one for each thing, while they are few
}

type cellBar struct {
	X, W string
	On   bool
}

type partView struct{ Class, Label, Only, Count, Value, Full, Share, X, W string }

type itemView struct {
	Text, Detail, Tone, Who, Due, When string
	Done, Late                         bool
}

// across says how many figures stand in a line, so that every line is full or nearly so.
var across = [maxFigures + 1]int{0, 1, 2, 3, 4, 5, 3, 4, 4, 3, 5, 4, 4}

func pct(v float64) string { return strconv.FormatFloat(v, 'f', 3, 64) + "%" }

func view(b Block, head Head, o Options) blockView {
	v := blockView{Kind: b.Kind, ID: b.ID, Title: b.Title, Note: b.Note, Text: b.Text, Signers: b.Signers,
		Lines: max(len(b.Items)*3/2, len(b.Parts)+2, len(b.Rows)*3/2, len(b.Labels)) + len(b.Text)/90}
	if b.Half && (b.Form == "bar" || b.Kind == KindProgress) { // the name stands over its bar
		v.Lines = max(len(b.Labels), len(b.Parts)) * 2
	} else if b.Kind == KindTasks || b.Kind == KindTimeline {
		v.Lines = len(b.Items) * 3
	}
	for _, i := range b.Key {
		v.Key = append(v.Key, itemView{Text: i.Text, Tone: cmp.Or(i.Tone, Neutral)})
	}
	v.Lines += len(b.Key) * 2
	switch b.Kind {
	case KindFigures:
		v.Across = across[len(b.Figures)]
		for _, f := range b.Figures {
			v.Figures = append(v.Figures, figure(f, b.Compare))
		}
	case KindChart:
		v.chart(b)
	case KindPanels:
		v.panels(b)
	case KindWaterfall:
		v.fall(b)
	case KindShare, KindAgeing:
		if v.parts(b); b.Form == "donut" {
			v.ring(b)
		} else if b.Form == "tree" {
			v.tree(b)
		}
	case KindProgress:
		reach := 100.0 // percent of the plan at the end of a bar
		for _, p := range b.Parts {
			if p.Target.OK && p.Target.V > 0 {
				reach = min(200, max(reach, p.Value.V/p.Target.V*100))
			}
		}
		for _, p := range b.Parts {
			m := meterView{Label: p.Label, Only: onlyOf(b.Role, p.Label), Value: Short(p.Value.V, b.Unit), Full: Full(p.Value.V, b.Unit)}
			if p.Target.OK && p.Target.V > 0 {
				share := p.Value.V / p.Target.V * 100
				m.Value, m.Detail = Plain(share, 0)+"%", brief(p.Value.V, b.Unit)+" / "+brief(p.Target.V, b.Unit)
				if !IsMoney(b.Unit) {
					m.Detail = strings.Replace(m.Detail, " / ", "/", 1)
				}
				m.Full = Full(p.Value.V, b.Unit) + " / " + Full(p.Target.V, b.Unit)
				m.W = pct(min(max(share, 0), reach) / reach * 100)
				if reach >= 105 {
					m.Goal = pct(100 / reach * 100)
				}
				if m.Tone = p.Tone; m.Tone == "" && share >= 100 {
					m.Tone = Good
				}
				if n := p.Target.V; !IsMoney(b.Unit) && b.Unit != "%" && n <= 12 && n == math.Trunc(n) && p.Value.V == math.Trunc(p.Value.V) {
					for k := range int(n) {
						m.Cells = append(m.Cells, cellBar{pct(float64(k) / n * 100), pct(100 / n), float64(k) < p.Value.V})
					}
				}
			}
			v.Meters = append(v.Meters, m)
		}
	case KindTable:
		v.Table, v.Long = table(b, o.Rows), len(b.Rows) > 12
		v.Table.fit(b)
		v.Note = add(v.Table.More, v.Note)
	case KindPoints, KindTasks, KindTimeline:
		today, dated := dayOf(head.Day)
		v.Long = len(b.Items) > 8
		if b.Kind == KindPoints {
			v.Tint = b.Tone
		}
		for _, i := range b.Items {
			item := itemView{Text: i.Text, Detail: i.Detail, Tone: i.Tone, Who: i.Who, Due: Day(i.Due), When: Day(i.When), Done: i.Done}
			if item.Tone == "" {
				item.Tone = b.Tone
			}
			if item.Tone == "" {
				item.Tone = Neutral
			}
			if due, ok := dayOf(i.Due); ok && dated && !i.Done {
				item.Late = due.Before(today)
			}
			v.Items = append(v.Items, item)
		}
	case KindText:
		v.Marked = marked(b.Text)
		v.Long = len(b.Text) > 1500
	}
	return v
}

// value splits a figure into the number and the small unit behind it. Money from a million on is said in words and needs no unit, except in English.
func value(v float64, unit string) (number, small string) {
	switch {
	case unit == "%":
		return Plain(v, 1) + "%", ""
	case IsMoney(unit) && math.Abs(v) < 1e6:
		return Plain(v, 0), "đ"
	case IsMoney(unit):
		if number, money := strings.CutSuffix(Short(v, unit), " đ"); money {
			return number, "đ"
		}
		return Short(v, unit), ""
	}
	return Short(v, ""), unitWord(v, unit)
}

func figure(f Figure, compare string) figureView {
	out := figureView{Label: f.Label, Value: f.Text, Hint: f.Hint}
	if !f.Value.OK {
		return out
	}
	out.Value, out.Unit = value(f.Value.V, f.Unit)
	out.Full = Full(f.Value.V, f.Unit)
	if p := f.Previous; p.OK {
		diff, shown := f.Value.V-p.V, 0.0 // shown is what is left of it after rounding
		d := deltaView{Dir: "flat", Tone: Neutral, Full: Full(p.V, f.Unit)}
		switch {
		case f.Unit == "%":
			shown = math.Round(math.Abs(diff)*10) / 10
			d.Text = Plain(shown, 1) + " " + unitWord(shown, "điểm")
		case p.V != 0:
			shown = math.Round(math.Abs(diff/p.V)*1000) / 10
			d.Text = Plain(shown, 1) + "%"
		default: // nothing to take a percentage of
			shown = math.Abs(diff)
			d.Text = Short(shown, f.Unit)
		}
		if shown == 0 {
			d.Text = lang.T("Không đổi")
		}
		if good := (diff > 0) != f.UpIsBad; shown != 0 {
			d.Dir, d.Tone = "down", Bad
			if diff > 0 {
				d.Dir = "up"
			}
			switch {
			case f.Neutral:
				d.Tone = Neutral
			case good:
				d.Tone = Good
			}
		}
		if compare == "" {
			compare = lang.T("kỳ trước")
		}
		before := Short(p.V, f.Unit)
		switch {
		case strings.Contains(f.Hint, lang.T("so với")):
			d.Against, d.Before = "("+before+")", before
		case compare == planWord():
			d.Against, d.Before = lang.T("so với %s (%s)", compare, before), lang.T("kế hoạch %s", before)
		default:
			d.Against, d.Before = lang.T("so với %s (%s)", compare, before), lang.T("trước đó %s", before)
		}
		out.Delta = &d
	}
	if pts := sparkline(f.Trend); pts != "" {
		out.Spark, out.SparkOf, out.Hint = pts, f.Hint, ""
	}
	return out
}

func sparkline(trend []Num) string {
	var vals []float64
	for _, n := range trend {
		if n.OK {
			vals = append(vals, n.V)
		}
	}
	if len(vals) < 3 {
		return ""
	}
	lo, hi := vals[0], vals[0]
	for _, v := range vals {
		lo, hi = min(lo, v), max(hi, v)
	}
	if hi == lo {
		hi = lo + 1
	}
	var b strings.Builder
	for i, v := range vals {
		b.WriteString(strconv.FormatFloat(float64(i)/float64(len(vals)-1)*100, 'f', 2, 64) + "," + strconv.FormatFloat(27-(v-lo)/(hi-lo)*24, 'f', 2, 64) + " ")
	}
	return strings.TrimSpace(b.String())
}

const mostSlices = 6

// parts draws one whole as a thin bar over the list of its parts. The list carries every figure, so nothing has to fit on the bar.
func (v *blockView) parts(b Block) {
	parts := b.Parts
	if b.Kind == KindShare && b.Form != "tree" && len(parts) > mostSlices {
		rest := Part{Label: restLabel(len(parts) - mostSlices + 1), Value: N(0)}
		for _, p := range parts[mostSlices-1:] {
			rest.Value.V, rest.Count = rest.Value.V+p.Value.V, rest.Count+p.Count
		}
		parts = append(parts[:mostSlices-1:mostSlices-1], rest)
	}
	whole, count, steps := 0.0, 0, 0
	for _, p := range parts {
		whole, count = whole+p.Value.V, count+p.Count
		if p.Tone == "" {
			steps++
		}
	}
	x, step := 0.0, 0
	for i, p := range parts {
		share := p.Value.V / whole * 100
		pv := partView{Label: p.Label, Only: onlyOf(b.Role, p.Label), Value: Short(p.Value.V, b.Unit), Full: Full(p.Value.V, b.Unit), Share: Plain(share, 1) + "%", X: pct(x), W: pct(share)}
		x += share
		switch {
		case b.Kind == KindShare:
			pv.Class = "c" + strconv.Itoa(i+1)
			if isRest(p.Label) {
				pv.Class = "c7"
			}
		case p.Tone == Neutral:
			pv.Class = "a0"
		case p.Tone != "":
			pv.Class = "au"
		default: // the later the bucket, the darker; with more buckets than shades the last ones share the darkest
			pv.Class = "a" + strconv.Itoa(min(step+1+max(0, 4-steps), 4))
			step++
		}
		if p.Count > 0 {
			pv.Count = countOf(p.Count, "khoản")
			if b.Kind == KindShare {
				pv.Count = countOf(p.Count, "dòng")
			}
		}
		v.Parts = append(v.Parts, pv)
	}
	v.Counted = count > 0 && !(b.Kind == KindShare && !IsMoney(b.Unit))
	if len(parts) > 1 {
		v.Whole = &partView{Value: Short(whole, b.Unit), Full: Full(whole, b.Unit)}
		if count > 0 {
			v.Whole.Count = Plain(float64(count), 0)
		}
	}
}

type tableView struct {
	Label  string // what a reader of the screen is told about the part that scrolls
	Wide   bool   // may be wider than a phone
	Less   int    // columns that a narrow page leaves out
	Heads  []cellView
	Rows   [][]cellView
	Totals []cellView
	Empty  bool
	More   string
}

type cellView struct {
	Text, Tone string
	Only       string
	Class      string // A, B or C
	Show       string // the class that hides it while the page is too narrow
	Spark      string
	Right      bool
	Short      bool // a day or a state, which is never broken over two lines
}

func cell(c any, col Column) cellView {
	right := col.Kind == ColNumber || col.Kind == ColMoney || col.Kind == ColPercent
	out := cellView{Right: right, Short: col.Kind == ColDay || col.Kind == ColStatus}
	switch x := c.(type) {
	case float64:
		switch col.Kind {
		case ColMoney:
			out.Text = Plain(x, 0)
		case ColPercent:
			out.Text = Plain(x, 1) + "%"
		default:
			out.Text = Plain(x, 2)
		}
	case bool:
		out.Text = textOf(x)
	case string:
		out.Text = x
		switch {
		case col.Kind == ColClass && (x == "A" || x == "B" || x == "C"):
			out.Class = x
		case col.Kind == ColDay:
			out.Text = Day(x)
		case col.Kind == ColStatus && x != "":
			out.Tone = toneOf(x, col.Tones)
		}
	}
	return out
}

func table(b Block, most int) *tableView {
	t := &tableView{Empty: len(b.Rows) == 0}
	for _, c := range b.Columns {
		h := cell(c.Title, Column{})
		if h.Right = c.Kind == ColNumber || c.Kind == ColMoney || c.Kind == ColPercent; c.Kind == ColMoney && c.Title != "" {
			h.Text += "\u00a0(đ)"
		}
		t.Heads = append(t.Heads, h)
	}
	line := func(r []any) []cellView {
		cells := make([]cellView, len(b.Columns))
		for i, c := range b.Columns {
			cells[i] = cell(r[i], c)
		}
		return cells
	}
	rows, _ := cut(b.Rows, most)
	for i, r := range rows {
		cells := line(r)
		if len(cells) > 0 {
			cells[0].Only = onlyOf(b.Role, cells[0].Text)
		}
		if b.Trends != nil {
			cells = append(cells, cellView{Spark: sparkline(b.Trends[i])})
		}
		t.Rows = append(t.Rows, cells)
	}
	if b.Trends != nil {
		t.Heads = append(t.Heads, cellView{Text: b.TrendOf})
	}
	if b.Totals != nil {
		if t.Totals = line(b.Totals); b.Trends != nil {
			t.Totals = append(t.Totals, cellView{})
		}
		if t.Totals[0].Text == "" {
			t.Totals[0] = cellView{Text: own("Tổng cộng")}
		}
	}
	if b.Count > len(rows) {
		t.More = lang.T("Đang hiện %s/%s dòng.", count(len(rows)), count(b.Count))
		if t.Totals != nil {
			t.More = add(t.More, lang.T("Dòng tổng cộng tính cho tất cả các dòng."))
		}
	}
	return t
}

// fit finds out how much room the columns need. Where rows stand as they are and the page is too narrow for all of them, the least important
// columns are left out there; the name and the amounts never are. A table of sums has only numbers, so it scrolls instead.
func (t *tableView) fit(b Block) {
	t.Label = b.Title
	need := make([]float64, len(b.Columns))
	for i, c := range b.Columns {
		most, word := 0, 0
		see := func(s string) {
			most = max(most, len([]rune(s)))
			for _, w := range strings.Fields(s) {
				word = max(word, len([]rune(w)))
			}
		}
		for _, r := range t.Rows {
			see(r[i].Text)
		}
		if t.Totals != nil && i > 0 {
			see(t.Totals[i].Text)
		}
		switch {
		case t.Heads[i].Right || c.Kind == ColDay:
			need[i] = float64(most)*7.8 + 16
		case c.Kind == ColStatus:
			need[i] = float64(most)*7 + 52
		default:
			if need[i] = max(float64(word)*7.6, min(float64(most)*7.4, 96)) + 16; most <= 10 && i > 0 { // short words stay on one line, and need no more room than that
				need[i] = float64(most)*7.6 + 16
				for _, r := range t.Rows {
					r[i].Short = true
				}
			}
		}
		for _, w := range strings.Fields(t.Heads[i].Text) {
			need[i] = max(need[i], float64(len([]rune(w)))*7.2+16)
		}
	}
	whole := 0.0
	for _, n := range need {
		whole += n
	}
	t.Wide = whole+float64(len(t.Heads)-len(b.Columns))*100 > 300
	if !b.Detail || len(b.Columns) < 3 {
		return
	}
	order := make([]int, len(b.Columns))
	rank := func(i int) int {
		switch c := b.Columns[i]; {
		case i == 0, b.Totals != nil && b.Totals[i] != nil:
			return 0
		case c.Kind == ColStatus:
			return 1
		case c.Kind == ColMoney, c.Kind == ColDay:
			return 2
		}
		return 3
	}
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(x, y int) int { return rank(x) - rank(y) })
	used, in := 0.0, make([]bool, len(need))
	for n, i := range order {
		if n < 2 || rank(i) == 0 {
			used, in[i] = used+need[i], true
		}
	}
	for k, w := range append(tableWidths, math.Inf(1)) { // what a narrower page shows stays on a wider one
		for _, i := range order {
			if in[i] || used+need[i] > w {
				continue
			}
			used, in[i] = used+need[i], true
			if k == 0 {
				continue
			}
			t.Less++
			class := "n" + strconv.Itoa(k)
			t.Heads[i].Show = class
			for _, r := range t.Rows {
				r[i].Show = class
			}
			if t.Totals != nil {
				t.Totals[i].Show = class
			}
		}
	}
}

// The widths of a table from a phone to a full line, with the classes n1 to n4 in the style for each step.
var tableWidths = []float64{312, 500, 660, 820}

// readable moves a colour towards black or white until it stands out from the surface it is drawn on: 4.5 times for words, 3 times for bars.
func readable(colour, surface string, times float64) string {
	c, s := rgb(colour), rgb(surface)
	to := [3]float64{}
	if luminance(s) < 0.5 {
		to = [3]float64{255, 255, 255}
	}
	for range 40 {
		if a, b := luminance(c)+0.05, luminance(s)+0.05; max(a, b)/min(a, b) >= times {
			break
		}
		for i := range c {
			c[i] += (to[i] - c[i]) * 0.08
		}
	}
	out := "#"
	for _, x := range c {
		out += strconv.FormatInt(256+int64(math.Round(x)), 16)[1:]
	}
	return out
}

func rgb(hex string) (c [3]float64) {
	for i := range c {
		n, _ := strconv.ParseUint(hex[1+2*i:3+2*i], 16, 8)
		c[i] = float64(n)
	}
	return c
}

func luminance(c [3]float64) float64 {
	lin := func(v float64) float64 {
		if v /= 255; v <= 0.03928 {
			return v / 12.92
		}
		return math.Pow((v+0.055)/1.055, 2.4)
	}
	return 0.2126*lin(c[0]) + 0.7152*lin(c[1]) + 0.0722*lin(c[2])
}
