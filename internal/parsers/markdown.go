package parsers

import (
	"regexp"
	"strconv"
	"strings"
)

var (
	mdQuote   = regexp.MustCompile(`^(?: {0,3}> ?)+`)
	mdFence   = regexp.MustCompile("^ *(`{3,}|~{3,})")
	mdHeading = regexp.MustCompile(`^ {0,3}#{1,6}[ \t]+`)
	mdHashes  = regexp.MustCompile(`[ \t]+#+[ \t]*$`)
	mdList    = regexp.MustCompile(`^[ \t]*(?:[-*+]|\d{1,9}[.)])[ \t]+(?:\[[ xX]\][ \t]+)?`)
	mdNoteDef = regexp.MustCompile(`^ {0,3}\[\^[^\]]+\]:[ \t]*`)
	mdRefDef  = regexp.MustCompile(`^ {0,3}\[[^\]]+\]:`)
	mdUnder   = regexp.MustCompile(`^ {0,3}(?:=+|-+)[ \t]*$`)
	mdTable   = regexp.MustCompile(`^ {0,3}\|?[ \t]*:?-+:?[ \t]*(?:\|[ \t]*:?-+:?[ \t]*)*\|?[ \t]*$`)
	mdHTML    = regexp.MustCompile(`(?i)^ {0,3}<(?:!--|\?|![a-z]|/?(?:address|article|aside|blockquote|body|center|dd|details|dialog|dir|div|dl|dt|figure|footer|form|h[1-6]|head|header|hr|html|iframe|li|link|main|menu|meta|nav|ol|p|pre|script|section|style|summary|table|tbody|td|textarea|tfoot|th|thead|title|tr|ul|video)(?:[\s/>]|$))`)
	mdTag     = regexp.MustCompile(`^(?:<(?:https?://|mailto:)[^>\s]*>|</?[a-zA-Z][^<>]*>|<!--.*?-->)`)
	// A line of translated text that starts like this would turn into a heading, a list or a quote.
	mdStart = regexp.MustCompile(`^(?:#{1,6}[ \t]|[-+*][ \t]|>|\d{1,9}[.)][ \t]|(?:-+|=+)[ \t]*$)`)
)

// mdReader collects the lines of the block that is being read.
type mdReader struct {
	*textDoc
	parts      []string
	kind       Kind
	start, end int
	next       string // start of a further line in the same list item or quote
	quote      string
}

func readMD(text string) *textDoc {
	d := &mdReader{textDoc: newTextDoc(text)}
	d.md = true
	all := lines(text)
	str := func(i int) string { return text[all[i].start:all[i].end] }
	i := 0
	if len(all) > 0 && str(0) == "---" { // settings of a site generator, not text
		for j := 1; j < len(all); j++ {
			if s := str(j); s == "---" || s == "..." {
				i = j + 1
				break
			}
		}
	}
	fence, inList, html := "", false, false
	for ; i < len(all); i++ {
		quote := mdQuote.FindString(str(i))
		rest := str(i)[len(quote):]
		at := all[i].start + len(quote)
		blank := strings.TrimSpace(rest) == ""
		if fence != "" {
			if f := mdFence.FindStringSubmatch(rest); f != nil && strings.HasPrefix(f[1], fence) && strings.TrimSpace(rest) == f[1] {
				fence = ""
			}
			continue
		}
		if html {
			html = !blank
			continue
		}
		if f := mdFence.FindStringSubmatch(rest); f != nil {
			d.flush()
			fence = f[1]
			continue
		}
		open := len(d.parts) > 0
		switch {
		case blank:
			d.flush()
		case open && mdUnder.MatchString(rest):
			d.kind = Heading
			d.flush()
		case rule(rest):
			d.flush()
		case mdHTML.MatchString(rest):
			d.flush()
			html = true
			d.note(NoteHTMLSkipped)
		case !open && !inList && (strings.HasPrefix(rest, "    ") || strings.HasPrefix(rest, "\t")): // code
		case mdNoteDef.MatchString(rest):
			d.flush()
			d.begin(Paragraph, at, mdNoteDef.FindString(rest), rest, quote, "    ")
		case mdRefDef.MatchString(rest):
			d.flush()
		case mdHeading.MatchString(rest):
			d.flush()
			inList = false
			head := mdHeading.FindString(rest)
			body := mdHashes.ReplaceAllString(rest, "")
			if len(body) > len(head) {
				d.inline(Heading, at+len(head), at+len(strings.TrimRight(body, " \t")), quote+head, d.nl+quote+head, strings.TrimSpace(body[len(head):]))
			}
		case strings.Contains(rest, "|") && i+1 < len(all) && strings.Contains(str(i+1), "|") && mdTable.MatchString(str(i + 1)[len(mdQuote.FindString(str(i+1))):]):
			d.flush()
			for first := i; i < len(all) && strings.Contains(str(i), "|"); i++ {
				if i != first+1 {
					d.cells(all[i].start+len(mdQuote.FindString(str(i))), all[i].end)
				}
			}
			i--
		case mdList.MatchString(rest):
			d.flush()
			inList = true
			head := mdList.FindString(rest)
			d.begin(ListItem, at, head, rest, quote, strings.Repeat(" ", len(head)))
		case open:
			d.parts = append(d.parts, rest)
			d.end = all[i].end
		default:
			inList = inList && (strings.HasPrefix(rest, " ") || strings.HasPrefix(rest, "\t"))
			indent := rest[:len(rest)-len(strings.TrimLeft(rest, " \t"))]
			d.begin(Paragraph, at, indent, rest, quote, indent)
		}
	}
	d.flush()
	return d.textDoc
}

func (d *mdReader) note(code string) {
	for i := range d.notes {
		if d.notes[i].Code == code {
			n, _ := strconv.Atoi(d.notes[i].Value)
			d.notes[i].Value = strconv.Itoa(n + 1)
			return
		}
	}
	d.notes = append(d.notes, Note{code, "1"})
}

func (d *mdReader) begin(kind Kind, at int, head, rest, quote, next string) {
	if len(head) >= len(rest) {
		return
	}
	d.kind, d.quote, d.next = kind, quote, quote+next
	d.parts = []string{rest[len(head):]}
	d.start, d.end = at+len(head), at+len(rest)
}

func (d *mdReader) flush() {
	if len(d.parts) == 0 {
		return
	}
	for i, p := range d.parts {
		t := strings.TrimSpace(p)
		if i < len(d.parts)-1 && (strings.HasSuffix(p, "  ") || strings.HasSuffix(p, `\`)) {
			t = strings.TrimSpace(strings.TrimSuffix(t, `\`)) + "\n" // a line break the writer asked for
		}
		d.parts[i] = t
	}
	end := d.start + len(strings.TrimRight(d.text[d.start:d.end], " \t"))
	under := d.nl + strings.TrimRight(d.next, " ") + d.nl + d.next
	switch d.kind {
	case ListItem: // a blank line would turn the whole list into a loose one
		under = "  " + d.nl + d.next
	case Heading: // the line of dashes under it belongs to both
		under = "<br>"
	}
	d.inline(d.kind, d.start, end, d.next, under, joinLines(d.parts))
	d.parts = nil
}

func (d *mdReader) inline(kind Kind, start, end int, next, under, text string) {
	p := inlineReader{hard: "  " + d.nl + next}
	p.read(text, nil)
	d.add(kind, start, end, next, under, p.items, p.wraps)
}

func (d *mdReader) cells(start, end int) {
	from, code := start, false
	cell := func(to int) {
		s := d.text[from:to]
		t := strings.TrimSpace(s)
		if t != "" {
			a := from + strings.Index(s, t)
			d.inline(Cell, a, a+len(t), "", "<br>", t)
		}
	}
	for i := start; i < end; i++ {
		switch d.text[i] {
		case '\\':
			i++
		case '`':
			code = !code
		case '|':
			if !code {
				cell(i)
				from = i + 1
			}
		}
	}
	if from < end {
		cell(end)
	}
}

func rule(s string) bool {
	t := strings.NewReplacer(" ", "", "\t", "").Replace(s)
	return len(t) >= 3 && strings.Contains("-*_", t[:1]) && strings.Trim(t, t[:1]) == ""
}

// guard keeps new text from becoming another kind of block by accident.
func (p textPara) guard(old, fresh string) string {
	if p.kind == Cell || p.kind == Heading || mdStart.MatchString(old) || !mdStart.MatchString(fresh) {
		return fresh
	}
	i := strings.IndexFunc(fresh, func(r rune) bool { return r < '0' || r > '9' })
	if i < 0 {
		return fresh
	}
	return fresh[:i] + `\` + fresh[i:]
}

// inlineReader finds formatting inside a block. What it does not understand stays in the text as it is.
type inlineReader struct {
	items []item
	wraps []wrap
	hard  string // a line break inside the block, as written in the file
}

const maxInline = 16 // formats inside each other

func (p *inlineReader) text(s string, stack []int) {
	if s != "" {
		p.items = append(p.items, item{text: s, wraps: stack})
	}
}

func (p *inlineReader) wrap(open, close string, stack []int) []int {
	p.wraps = append(p.wraps, wrap{open: open, close: close, link: open == "["})
	return append(stack[:len(stack):len(stack)], len(p.wraps)-1)
}

func (p *inlineReader) read(s string, stack []int) {
	from := 0
	atom := func(at, end int, raw, look string) {
		p.text(s[from:at], stack)
		p.items = append(p.items, item{atom: raw, look: look, wraps: stack})
		from = end
	}
	for i := 0; i < len(s); {
		c := s[i]
		switch {
		case c == '\\' && i+1 < len(s):
			i += 2
			continue
		case c == '\n':
			atom(i, i+1, p.hard, "\n")
		case c == '`':
			n := count(s, i)
			if end := closing(s, i+n, n); end > 0 {
				atom(i, end, s[i:end], s[i:end])
			} else {
				i += n
				continue
			}
		case c == '<':
			if t := mdTag.FindString(s[i:]); t != "" {
				atom(i, i+len(t), t, t)
			}
		case c == '!' && strings.HasPrefix(s[i:], "!["):
			if _, end := link(s, i+1); end > 0 {
				atom(i, end, s[i:end], s[i:end])
			}
		case c == '[':
			if mid, end := link(s, i); end > 0 && len(stack) < maxInline {
				p.text(s[from:i], stack)
				p.read(s[i+1:mid], p.wrap("[", s[mid:end], stack))
				from = end
			} else if t := footnote(s[i:]); t != "" {
				atom(i, i+len(t), t, t)
			}
		case c == '*' || c == '_' || c == '~':
			n := count(s, i)
			if end := emphasis(s, i, n); end > 0 && len(stack) < maxInline {
				p.text(s[from:i], stack)
				p.read(s[i+n:end], p.wrap(s[i:i+n], s[i:i+n], stack))
				from = end + n
			} else {
				i += n
				continue
			}
		}
		i = max(i+1, from)
	}
	p.text(s[from:], stack)
}

func count(s string, i int) int {
	n := i
	for n < len(s) && s[n] == s[i] {
		n++
	}
	return n - i
}

// closing finds the end of code that was opened with n backticks.
func closing(s string, i, n int) int {
	for i < len(s) {
		if s[i] != '`' {
			i++
			continue
		}
		m := count(s, i)
		i += m
		if m == n {
			return i
		}
	}
	return 0
}

// link returns where the words of a link end and where the whole link ends.
func link(s string, i int) (mid, end int) {
	depth := 0
	for j := i; j < len(s); j++ {
		switch s[j] {
		case '\\':
			j++
		case '[':
			depth++
		case ']':
			if depth--; depth > 0 {
				continue
			}
			if j+1 >= len(s) || (s[j+1] != '(' && s[j+1] != '[') {
				return 0, 0
			}
			stop := map[byte]byte{'(': ')', '[': ']'}[s[j+1]]
			inner := 0
			for k := j + 2; k < len(s); k++ {
				switch {
				case s[k] == '\\':
					k++
				case s[k] == '(' && stop == ')':
					inner++
				case s[k] == stop && inner == 0:
					return j, k + 1
				case s[k] == stop:
					inner--
				}
			}
			return 0, 0
		}
	}
	return 0, 0
}

func footnote(s string) string {
	if strings.HasPrefix(s, "[^") {
		if n := strings.IndexByte(s, ']'); n > 2 && !strings.Contains(s[:n], " ") {
			return s[:n+1]
		}
	}
	return ""
}

// emphasis returns where the text ends that is opened at i by n equal signs.
func emphasis(s string, i, n int) int {
	c := s[i]
	word := func(j int) bool {
		return j >= 0 && j < len(s) && (s[j] >= 0x80 || s[j] >= '0' && s[j] <= '9' || s[j]|32 >= 'a' && s[j]|32 <= 'z')
	}
	space := func(j int) bool { return j < 0 || j >= len(s) || s[j] == ' ' || s[j] == '\n' }
	if n > 3 || c == '~' && n != 2 || space(i+n) || c == '_' && word(i-1) {
		return 0
	}
	for j := i + n; j < len(s); {
		switch s[j] {
		case '\\':
			j += 2
		case '`':
			m := count(s, j)
			if end := closing(s, j+m, m); end > 0 {
				j = end
			} else {
				j += m
			}
		case c:
			m := count(s, j)
			if (m == n || m == 3) && !space(j-1) && !(c == '_' && word(j+m)) {
				return j + m - n
			}
			j += m
		default:
			j++
		}
	}
	return 0
}
