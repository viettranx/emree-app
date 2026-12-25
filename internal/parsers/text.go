package parsers

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// textDoc is a TXT or Markdown file. Everything outside the blocks is written back untouched.
type textDoc struct {
	md    bool
	text  string
	nl    string
	paras []textPara
	notes []Note
}

type textPara struct {
	*para
	start, end int    // in the text of the file
	next       string // what a further line of the same block starts with
	under      string // written between the original and the text under it
}

func (d *textDoc) blocks() []Block {
	out := make([]Block, len(d.paras))
	for i, p := range d.paras {
		out[i] = Block{Kind: p.kind, Pieces: p.block}
	}
	return out
}

func newTextDoc(text string) *textDoc {
	d := &textDoc{text: text, nl: "\n"}
	if strings.Contains(text, "\r\n") {
		d.nl = "\r\n"
	}
	return d
}

type line struct{ start, end int } // without the line ending

func lines(s string) []line {
	var out []line
	for start := 0; start < len(s); {
		n := strings.IndexByte(s[start:], '\n')
		next := start + n + 1
		if n < 0 {
			next, n = len(s), len(s)-start
		}
		end := start + n
		if end > start && s[end-1] == '\r' {
			end--
		}
		out = append(out, line{start, end})
		start = next
	}
	return out
}

// Text reads plain text that was typed or pasted. It needs no worker, since nothing is unpacked.
func Text(text string) Document {
	d := readTXT(text)
	return Document{Format: TXT, Encoding: "utf-8", Blocks: d.blocks()}
}

// WriteText puts changes into plain text that was typed or pasted.
func WriteText(text string, mode Mode, changes []Change, mark string) (string, error) {
	return readTXT(text).write(mode, changes, mark)
}

// readTXT makes one block of each line, or of each group of lines when the file was wrapped by hand at a fixed width.
func readTXT(text string) *textDoc {
	d := newTextDoc(text)
	var groups [][]line
	open := false
	for _, l := range lines(text) {
		if strings.TrimSpace(text[l.start:l.end]) == "" {
			open = false
			continue
		}
		if !open {
			groups = append(groups, nil)
		}
		open = true
		groups[len(groups)-1] = append(groups[len(groups)-1], l)
	}
	inner, wrapped := 0, 0
	for _, g := range groups {
		for _, l := range g[:len(g)-1] {
			inner++
			if n := utf8.RuneCountInString(strings.TrimSpace(text[l.start:l.end])); n >= 50 && n <= 100 {
				wrapped++
			}
		}
	}
	if inner < 3 || wrapped*10 < inner*8 {
		var single [][]line
		for _, g := range groups {
			for _, l := range g {
				single = append(single, []line{l})
			}
		}
		groups = single
	}
	for _, g := range groups {
		var parts []string
		for _, l := range g {
			parts = append(parts, strings.TrimSpace(text[l.start:l.end]))
		}
		first := text[g[0].start:g[0].end]
		indent := first[:len(first)-len(strings.TrimLeftFunc(first, unicode.IsSpace))]
		last := g[len(g)-1]
		d.add(Paragraph, g[0].start+len(indent), last.start+len(strings.TrimRightFunc(text[last.start:last.end], unicode.IsSpace)), indent, d.nl+indent, []item{{text: joinLines(parts)}}, nil)
	}
	return d
}

func (d *textDoc) add(kind Kind, start, end int, next, under string, items []item, wraps []wrap) {
	if p := newPara(kind, items, wraps); p != nil {
		d.paras = append(d.paras, textPara{p, start, end, next, under})
	}
}

// joinLines removes line breaks inside a paragraph. Chinese and Japanese are written without a space there.
func joinLines(parts []string) string {
	var b strings.Builder
	for _, p := range parts {
		if p == "" {
			continue
		}
		if b.Len() > 0 {
			before, _ := utf8.DecodeLastRuneInString(b.String())
			after, _ := utf8.DecodeRuneInString(p)
			if !(wide(before) && wide(after)) && before != '\n' {
				b.WriteByte(' ')
			}
		}
		b.WriteString(p)
	}
	return b.String()
}

func wide(r rune) bool {
	return unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana) || (r >= 0x3000 && r <= 0x303F) || (r >= 0xFF00 && r <= 0xFFEF)
}

// write returns the text with the changes. mark goes in front of what has no new text.
func (d *textDoc) write(mode Mode, changes []Change, mark string) (string, error) {
	var b strings.Builder
	at := 0
	for _, c := range sorted(changes) {
		if c.Block < 0 || c.Block >= len(d.paras) {
			return "", &Error{Code: CodeWriteBack}
		}
		p := d.paras[c.Block]
		fresh := mark
		if !c.Failed {
			items, err := p.items(c.Pieces)
			if err != nil {
				return "", err
			}
			for i := range items { // a line break from the model would start a new block
				items[i].text = strings.Join(strings.Split(strings.ReplaceAll(items[i].text, "\r", ""), "\n"), " ")
				if p.kind == Cell && items[i].atom == "" {
					items[i].text = escapePipes(items[i].text)
				}
			}
			fresh = render(slices.Concat(p.lead, items, p.tail), p.wraps, func(it item) string { return it.text })
			if d.md {
				fresh = p.guard(d.text[p.start:p.end], fresh)
			}
		}
		switch {
		case mode == Bilingual:
			b.WriteString(d.text[at:p.end] + p.under + fresh)
		case c.Failed:
			b.WriteString(d.text[at:p.start] + mark + " " + d.text[p.start:p.end])
		default:
			b.WriteString(d.text[at:p.start] + fresh)
		}
		at = p.end
	}
	b.WriteString(d.text[at:])
	return b.String(), nil
}

func escapePipes(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(s, `\|`, `|`), `|`, `\|`)
}

func sorted(changes []Change) []Change {
	out := slices.Clone(changes)
	slices.SortStableFunc(out, func(a, b Change) int { return a.Block - b.Block })
	return out
}
