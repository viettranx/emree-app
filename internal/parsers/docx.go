package parsers

import (
	"archive/zip"
	"bytes"
	"errors"
	"io"
	"slices"
	"strconv"
	"strings"
)

// The parts of a DOCX that hold text, in the order they are translated.
var docxTypes = []string{".document.main+xml", ".template.main+xml", ".footnotes+xml", ".endnotes+xml", ".header+xml", ".footer+xml"}

const mainPart = 2 // the first docxTypes are the document itself

type docxFile struct {
	zip   *zip.Reader
	parts []*docxPart
	notes []Note
}

// openDOCX unpacks only the parts with text. Pictures and everything else are never unpacked, also not for writing.
func openDOCX(b []byte, l Limits) (*docxFile, error) {
	if bytes.HasPrefix(b, []byte{0xD0, 0xCF, 0x11, 0xE0}) {
		return nil, &Error{Code: CodeLocked}
	}
	z, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		return nil, &Error{Code: CodeDamaged}
	}
	if len(z.File) > l.Entries {
		return nil, &Error{Code: CodeEntries, Value: int64(l.Entries)}
	}
	byName := map[string]*zip.File{}
	total := uint64(0)
	for _, f := range z.File {
		if f.UncompressedSize64 > uint64(l.Expanded) || total+f.UncompressedSize64 > uint64(l.Expanded) {
			return nil, &Error{Code: CodeExpanded, Value: l.Expanded}
		}
		total += f.UncompressedSize64
		if byName[f.Name] != nil { // two files with one name: programs do not agree which one counts
			return nil, &Error{Code: CodeDamaged}
		}
		byName[f.Name] = f
	}
	left := l.Expanded
	unpack := func(name string) ([]byte, error) {
		f := byName[name]
		if f == nil {
			return nil, &Error{Code: CodeDamaged}
		}
		r, err := f.Open()
		if err != nil {
			return nil, &Error{Code: CodeDamaged}
		}
		defer r.Close()
		most := min(l.Part, left)
		out, err := io.ReadAll(io.LimitReader(r, most+1)) // the size in the header may be a lie
		if int64(len(out)) > most {
			return nil, &Error{Code: CodeExpanded, Value: most}
		}
		if err != nil {
			return nil, &Error{Code: CodeDamaged}
		}
		left -= int64(len(out))
		return out, nil
	}
	raw, err := unpack("[Content_Types].xml")
	if err != nil {
		return nil, err
	}
	types, err := readXML(raw, l.Depth)
	if err != nil {
		return nil, err
	}
	d := &docxFile{zip: z}
	for _, x := range [][2]string{{".comments+xml", "comments"}, {".diagramData+xml", "diagrams"}, {".chart+xml", "charts"}, {".chartex+xml", "charts"}} {
		if slices.ContainsFunc(types.kids, func(t *node) bool { return strings.HasSuffix(t.attr["ContentType"], x[0]) }) && !slices.Contains(d.notes, Note{NoteNotRead, x[1]}) {
			d.notes = append(d.notes, Note{NoteNotRead, x[1]})
		}
	}
	for i, want := range docxTypes {
		for _, t := range types.kids {
			if !strings.HasSuffix(t.attr["ContentType"], want) || t.attr["PartName"] == "" {
				continue
			}
			if slices.ContainsFunc(d.parts, func(p *docxPart) bool { return "/"+p.name == t.attr["PartName"] }) { // listed twice
				continue
			}
			p := &docxPart{name: strings.TrimPrefix(t.attr["PartName"], "/"), kind: i}
			if p.raw, err = unpack(p.name); err == nil {
				p.root, err = readXML(p.raw, l.Depth)
			}
			var e *Error
			if err != nil && (i < 2 || !errors.As(err, &e) || e.Code != CodeDamaged) {
				return nil, err
			}
			if err != nil { // the main text can still be read
				d.notes = append(d.notes, Note{NotePartUnread, p.name})
				continue
			}
			d.parts = append(d.parts, p)
		}
	}
	if len(d.parts) == 0 {
		return nil, &Error{Code: CodeDamaged}
	}
	return d, nil
}

// read returns the blocks, and notes about things that will not stay in their place.
func (d *docxFile) read() ([]Block, []Note) {
	var out []Block
	bookmarks, deletions := 0, 0
	for _, p := range d.parts {
		_ = p.each(p.root, false, func(n *node, cell bool) error {
			if x := p.paragraph(n, cell); x != nil {
				out = append(out, Block{Kind: x.kind, Part: p.name, Pieces: x.block})
				if x.bookmarks {
					bookmarks++
				}
				if x.deletions {
					deletions++
				}
			}
			return nil
		})
	}
	notes := slices.Clone(d.notes)
	if bookmarks > 0 {
		notes = append(notes, Note{NoteBookmarks, strconv.Itoa(bookmarks)})
	}
	if deletions > 0 {
		notes = append(notes, Note{NoteDeletions, strconv.Itoa(deletions)})
	}
	return out, notes
}

// write returns a new file in which only the changed paragraphs differ.
func (d *docxFile) write(mode Mode, changes []Change, mark string, l Limits) ([]byte, error) {
	byBlock := make(map[int]Change, len(changes))
	for _, c := range changes {
		byBlock[c.Block] = c
	}
	fresh := map[string][]byte{}
	block := 0
	for _, p := range d.parts {
		before, added := 0, 0
		err := p.each(p.root, false, func(n *node, cell bool) error {
			before++
			x := p.paragraph(n, cell)
			if x == nil {
				return nil
			}
			c, ok := byBlock[block]
			block++
			if !ok {
				return nil
			}
			if mode == Edited {
				n, err := p.editLine(n, x, c)
				before += n
				return err
			}
			added++
			return p.put(n, x, mode, c, mark)
		})
		if err != nil {
			return nil, err
		}
		if len(p.edits) == 0 {
			continue
		}
		out := []byte(p.src(0, len(p.raw)))
		// Read the result again: a file that Word cannot open is worse than a simple one.
		root, err := readXML(out, l.Depth)
		if err != nil {
			return nil, &Error{Code: CodeWriteBack}
		}
		after := 0
		_ = p.each(root, false, func(*node, bool) error { after++; return nil })
		if mode == Bilingual {
			before += added
		}
		ids := map[string]int{}
		countIDs(p.root, ids, 1)
		countIDs(root, ids, -1)
		for _, n := range ids {
			if n < 0 { // an id is there more often than in the original, which Word may call a damaged file
				after = -1
			}
		}
		if after != before {
			return nil, &Error{Code: CodeWriteBack}
		}
		fresh[p.name] = out
	}
	var b bytes.Buffer
	w := zip.NewWriter(&b)
	for _, f := range d.zip.File {
		data, ok := fresh[f.Name]
		if !ok {
			if err := w.Copy(f); err != nil {
				return nil, &Error{Code: CodeWriteBack}
			}
			continue
		}
		if err := addFile(w, &zip.FileHeader{Name: f.Name, Method: zip.Deflate, Modified: f.Modified}, data); err != nil {
			return nil, &Error{Code: CodeWriteBack}
		}
	}
	if err := w.Close(); err != nil {
		return nil, &Error{Code: CodeWriteBack}
	}
	return b.Bytes(), nil
}

// editLine changes one paragraph and says how many there are more than before.
func (p *docxPart) editLine(n *node, x *docxPara, c Change) (int, error) {
	prefix := strings.TrimSuffix(tagName(p.raw[n.start:n.open]), "p")
	props, layout := "", false
	if x.props != nil {
		props = "<" + prefix + "pPr>"
		for _, k := range x.props.kids {
			switch k.name {
			case "w:sectPr":
				layout = true
			case "w:pageBreakBefore", "w:pPrChange":
			default:
				props += p.all(k)
			}
		}
		props += "</" + prefix + "pPr>"
	}
	add := func(at int, list []string) {
		text := ""
		for _, s := range list {
			it := x.base
			if x.kind == Heading { // what comes beside a heading is text, not another heading
				props, it = "", item{run: "<" + prefix + "r>", end: "</" + prefix + "r>"}
			}
			it.text, it.wraps = s, nil // not a part of a link or of tracked changes
			text += "<" + prefix + "p>" + props + runText(it) + "</" + prefix + "p>"
		}
		if text != "" {
			p.change(edit{at, at, text})
		}
	}
	add(n.start, c.Before)
	switch {
	case c.Drop && !layout && x.first+x.last == "" && !slices.ContainsFunc(x.marks, func(it item) bool { return it.atom != "" && it.look == "" }):
		p.change(edit{n.start, n.end, ""})
		add(n.end, c.After)
		return len(c.Before) + len(c.After) - 1, nil
	case c.Drop: // something hangs on this paragraph, so it only becomes empty
		c.Pieces = []Piece{{}}
	}
	if len(c.Pieces) > 0 {
		if err := p.put(n, x, Translated, c, ""); err != nil {
			return 0, err
		}
	}
	add(n.end, c.After)
	return len(c.Before) + len(c.After), nil
}

// countIDs adds up how often each id is used by the things that need one of their own.
func countIDs(n *node, ids map[string]int, by int) {
	switch n.name {
	case "w:ins", "w:del", "w:moveTo", "w:moveFrom", "w:bookmarkStart", "w:commentRangeStart", "w:permStart", "w:footnoteReference", "w:endnoteReference":
		ids[n.name+n.attr["id"]] += by
	case "w:sdtPr":
		if k := n.kid("w:id"); k != nil {
			ids[n.name+k.attr["val"]] += by
		}
	}
	for _, k := range n.kids {
		countIDs(k, ids, by)
	}
}

func addFile(w *zip.Writer, h *zip.FileHeader, data []byte) error {
	f, err := w.CreateHeader(h)
	if err == nil {
		_, err = f.Write(data)
	}
	return err
}

// put changes one paragraph, or adds one under it.
func (p *docxPart) put(n *node, x *docxPara, mode Mode, c Change, mark string) error {
	prefix := strings.TrimSuffix(tagName(p.raw[n.start:n.open]), "p")
	tag := func(s string) string { return strings.ReplaceAll(s, "w:", prefix) }
	if mode == Translated {
		mark += " " // the original text follows
	}
	content := tag(`<w:r><w:rPr><w:highlight w:val="yellow"/></w:rPr><w:t xml:space="preserve">`) + escapeXML(mark) + tag(`</w:t></w:r>`)
	if prefix != "w:" { // attributes need a prefix, and this file has another one or none
		content = tag(`<w:r><w:t xml:space="preserve">`) + escapeXML(mark) + tag(`</w:t></w:r>`)
	}
	body := n.open
	if x.props != nil {
		body = x.props.end
	}
	if c.Failed && mode == Translated {
		p.change(edit{body, body, content})
		return nil
	}
	if !c.Failed {
		items, err := x.items(c.Pieces)
		if err != nil {
			return err
		}
		if mode == Bilingual {
			items = x.withoutOnce(items)
		} else {
			items = slices.Concat(x.lead, items, x.tail)
		}
		content = render(items, x.wraps, runText)
	}
	if mode == Translated {
		p.change(edit{body, n.close, x.first + content + x.last})
		return nil
	}
	props := ""
	if x.props != nil {
		props = p.copyProps(x.props, prefix)
		if s := x.props.kid("w:sectPr"); s != nil { // the page layout ends with the last paragraph, which is now the new one
			p.change(edit{s.start, s.end, ""})
		}
	}
	p.change(edit{n.end, n.end, tag("<w:p>") + props + content + tag("</w:p>")})
	return nil
}

func tagName(tag []byte) string {
	s := strings.TrimPrefix(string(tag), "<")
	if i := strings.IndexAny(s, " \t\r\n/>"); i >= 0 {
		s = s[:i]
	}
	return s
}

// copyProps gives the added paragraph the look of the original without counting twice in a numbered list or starting a page twice.
func (p *docxPart) copyProps(n *node, prefix string) string {
	var head, rest string
	for _, k := range n.kids {
		switch k.name {
		case "w:pStyle", "w:keepNext", "w:keepLines", "w:framePr", "w:widowControl":
			head += p.all(k)
		case "w:numPr", "w:pageBreakBefore", "w:rPr", "w:pPrChange":
		default:
			rest += p.all(k)
		}
	}
	number := "" // "no list", needed when the list comes from the style
	if prefix == "w:" && n.kid("w:pStyle") != nil {
		number = `<w:numPr><w:ilvl w:val="0"/><w:numId w:val="0"/></w:numPr>`
	}
	return "<" + prefix + "pPr>" + head + number + rest + "</" + prefix + "pPr>"
}
