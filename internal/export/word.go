package export

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"

	"golang.org/x/net/html"
)

const (
	xmlHead   = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` + "\n"
	wordSpace = ` xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"`
	textWidth = 9638 // of an A4 page with margins of 2 cm, in twentieths of a point
	levels    = 9    // of a list in Word
)

const contentTypes = xmlHead + `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/>` +
	`<Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/>` +
	`<Override PartName="/word/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.styles+xml"/>` +
	`<Override PartName="/word/numbering.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.numbering+xml"/></Types>`

const packageRels = xmlHead + `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="word/document.xml"/></Relationships>`

const documentRels = xmlHead + `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles" Target="styles.xml"/><Relationship Id="rId2" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/numbering" Target="numbering.xml"/></Relationships>`

// styles are real ones, so that the person can change the look of all headings at once and gets a table of contents.
func styles() string {
	var b strings.Builder
	b.WriteString(xmlHead + `<w:styles` + wordSpace + `><w:docDefaults><w:rPrDefault><w:rPr><w:rFonts w:ascii="Arial" w:hAnsi="Arial" w:eastAsia="Arial" w:cs="Arial"/><w:sz w:val="22"/><w:szCs w:val="22"/></w:rPr></w:rPrDefault>` +
		`<w:pPrDefault><w:pPr><w:spacing w:after="120" w:line="276" w:lineRule="auto"/></w:pPr></w:pPrDefault></w:docDefaults>` +
		`<w:style w:type="paragraph" w:default="1" w:styleId="Normal"><w:name w:val="Normal"/><w:qFormat/></w:style>`)
	for i, size := range []int{36, 30, 26, 24, 22, 22} {
		fmt.Fprintf(&b, `<w:style w:type="paragraph" w:styleId="Heading%d"><w:name w:val="heading %d"/><w:basedOn w:val="Normal"/><w:next w:val="Normal"/><w:qFormat/><w:pPr><w:keepNext/><w:spacing w:before="240" w:after="100"/><w:outlineLvl w:val="%d"/></w:pPr><w:rPr><w:b/><w:sz w:val="%d"/><w:szCs w:val="%d"/></w:rPr></w:style>`, i+1, i+1, i, size, size)
	}
	b.WriteString(`</w:styles>`)
	return b.String()
}

// numbering has one list with dots and one with numbers. Each numbered list of the answer is an own one, so that it starts where it should.
func numbering(starts []int) string {
	var b strings.Builder
	b.WriteString(xmlHead + `<w:numbering` + wordSpace + `>`)
	for kind, format := range []string{"bullet", "decimal"} {
		fmt.Fprintf(&b, `<w:abstractNum w:abstractNumId="%d"><w:multiLevelType w:val="hybridMultilevel"/>`, kind)
		for l := range levels {
			sign := "•"
			if kind == 1 {
				sign = "%" + strconv.Itoa(l+1) + "."
			}
			fmt.Fprintf(&b, `<w:lvl w:ilvl="%d"><w:start w:val="1"/><w:numFmt w:val="%s"/><w:lvlText w:val="%s"/><w:lvlJc w:val="left"/><w:pPr><w:ind w:left="%d" w:hanging="360"/></w:pPr></w:lvl>`, l, format, sign, listIndent(l))
		}
		b.WriteString(`</w:abstractNum>`)
	}
	b.WriteString(`<w:num w:numId="1"><w:abstractNumId w:val="0"/></w:num>`)
	for i, start := range starts {
		fmt.Fprintf(&b, `<w:num w:numId="%d"><w:abstractNumId w:val="1"/>`, i+2)
		for l := range levels {
			fmt.Fprintf(&b, `<w:lvlOverride w:ilvl="%d"><w:startOverride w:val="%d"/></w:lvlOverride>`, l, start)
		}
		b.WriteString(`</w:num>`)
	}
	b.WriteString(`</w:numbering>`)
	return b.String()
}

func listIndent(level int) int { return 500 + 400*level }

// Word returns a page as a Word file.
func Word(page string) ([]byte, error) {
	root, err := body(page)
	if err != nil {
		return nil, err
	}
	w := &writer{}
	w.blocks(root, place{level: -1}, 0)
	document := xmlHead + `<w:document` + wordSpace + `><w:body>` + w.b.String() +
		`<w:sectPr><w:pgSz w:w="11906" w:h="16838"/><w:pgMar w:top="1134" w:right="1134" w:bottom="1134" w:left="1134" w:header="567" w:footer="567" w:gutter="0"/></w:sectPr></w:body></w:document>`
	var out bytes.Buffer
	z := zip.NewWriter(&out)
	for _, f := range [][2]string{
		{"[Content_Types].xml", contentTypes}, {"_rels/.rels", packageRels}, {"word/document.xml", document},
		{"word/_rels/document.xml.rels", documentRels}, {"word/styles.xml", styles()}, {"word/numbering.xml", numbering(w.starts)},
	} {
		part, err := z.Create(f[0])
		if err != nil {
			return nil, err
		}
		if _, err := part.Write([]byte(f[1])); err != nil {
			return nil, err
		}
	}
	if err := z.Close(); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// place is where a paragraph stands.
type place struct {
	level  int // of the list; -1 outside of one
	list   int // number of the list
	marked *bool
	quote  bool
}

func (p place) props() string {
	left := 0
	if p.level >= 0 {
		if !*p.marked {
			*p.marked = true
			return fmt.Sprintf(`<w:numPr><w:ilvl w:val="%d"/><w:numId w:val="%d"/></w:numPr><w:spacing w:after="60"/>`, p.level, p.list)
		}
		left = listIndent(p.level)
	}
	if p.quote {
		return fmt.Sprintf(`<w:pBdr><w:left w:val="single" w:sz="12" w:space="8" w:color="BBBBBB"/></w:pBdr><w:ind w:left="%d"/>`, left+300)
	}
	if left > 0 {
		return fmt.Sprintf(`<w:spacing w:after="60"/><w:ind w:left="%d"/>`, left)
	}
	return ""
}

type writer struct {
	b      strings.Builder
	starts []int // of the numbered lists
}

func (w *writer) paragraph(props, runs string) {
	w.b.WriteString(`<w:p>`)
	if props != "" {
		w.b.WriteString(`<w:pPr>` + props + `</w:pPr>`)
	}
	w.b.WriteString(runs + `</w:p>`)
}

// blocks writes what is in n. Words that stand beside blocks, as in the item of a list, become a paragraph.
func (w *writer) blocks(n *html.Node, at place, depth int) {
	if depth > deepest {
		return
	}
	loose := ""
	flush := func() {
		if strings.TrimSpace(loose) != "" {
			w.paragraph(at.props(), loose)
		}
		loose = ""
	}
	for c := range n.ChildNodes() {
		switch {
		case is(c, "h1", "h2", "h3", "h4", "h5", "h6"):
			flush()
			w.paragraph(`<w:pStyle w:val="Heading`+c.Data[1:]+`"/>`, runs(c, look{}, depth))
		case is(c, "p"):
			flush()
			w.paragraph(at.props(), runs(c, look{}, depth))
		case is(c, "blockquote"):
			flush()
			inside := at
			inside.quote = true
			w.blocks(c, inside, depth+1)
		case is(c, "pre"):
			flush()
			w.paragraph(at.props()+codeShade(at), runs(c, look{code: true}, depth))
		case is(c, "hr"):
			flush()
			w.paragraph(`<w:pBdr><w:bottom w:val="single" w:sz="6" w:space="1" w:color="BBBBBB"/></w:pBdr>`, "")
		case is(c, "ul", "ol"):
			flush()
			w.list(c, at, depth)
		case is(c, "table"):
			flush()
			w.table(c, depth)
		case c.Type == html.TextNode && loose == "" && strings.TrimSpace(c.Data) == "":
		default:
			loose += run(c, look{}, depth)
		}
	}
	flush()
}

// codeShade must follow the order that Word wants: a border may come before a shade, but no indent.
func codeShade(at place) string {
	if at.level >= 0 || at.quote {
		return ""
	}
	return `<w:shd w:val="clear" w:color="auto" w:fill="F3F3F1"/>`
}

func (w *writer) list(n *html.Node, at place, depth int) {
	in := place{level: min(at.level+1, levels-1), list: 1, quote: at.quote}
	if n.Data == "ol" {
		start, err := strconv.Atoi(attribute(n, "start"))
		if err != nil || start < 0 {
			start = 1
		}
		w.starts = append(w.starts, start)
		in.list = len(w.starts) + 1
	}
	for c := range n.ChildNodes() {
		if is(c, "li") {
			in.marked = new(bool)
			w.blocks(c, in, depth+1)
		}
	}
}

func (w *writer) table(n *html.Node, depth int) {
	lines := rows(n)
	columns := 0
	for _, l := range lines {
		columns = max(columns, len(l))
	}
	if columns == 0 {
		return
	}
	widths := widthsOf(lines, columns)
	w.b.WriteString(`<w:tbl><w:tblPr><w:tblW w:w="` + strconv.Itoa(textWidth) + `" w:type="dxa"/><w:tblBorders>`)
	for _, side := range []string{"top", "left", "bottom", "right", "insideH", "insideV"} {
		w.b.WriteString(`<w:` + side + ` w:val="single" w:sz="4" w:space="0" w:color="999999"/>`)
	}
	w.b.WriteString(`</w:tblBorders><w:tblLayout w:type="fixed"/><w:tblCellMar><w:top w:w="60" w:type="dxa"/><w:left w:w="100" w:type="dxa"/><w:bottom w:w="60" w:type="dxa"/><w:right w:w="100" w:type="dxa"/></w:tblCellMar></w:tblPr><w:tblGrid>`)
	for _, x := range widths {
		w.b.WriteString(`<w:gridCol w:w="` + strconv.Itoa(x) + `"/>`)
	}
	w.b.WriteString(`</w:tblGrid>`)
	for _, l := range lines {
		head := is(l[0], "th")
		w.b.WriteString(`<w:tr><w:trPr><w:cantSplit/>`)
		if head {
			w.b.WriteString(`<w:tblHeader/>`)
		}
		w.b.WriteString(`</w:trPr>`)
		for i := range columns {
			w.b.WriteString(`<w:tc><w:tcPr><w:tcW w:w="` + strconv.Itoa(widths[i]) + `" w:type="dxa"/>`)
			if head {
				w.b.WriteString(`<w:shd w:val="clear" w:color="auto" w:fill="EFEFEC"/>`)
			}
			w.b.WriteString(`</w:tcPr>`)
			props, inside := `<w:spacing w:after="0"/>`, ""
			if i < len(l) {
				if side := attribute(l[i], "align"); side == "right" || side == "center" {
					props += `<w:jc w:val="` + side + `"/>`
				}
				inside = runs(l[i], look{bold: head}, depth)
			}
			w.paragraph(props, inside)
			w.b.WriteString(`</w:tc>`)
		}
		w.b.WriteString(`</w:tr>`)
	}
	w.b.WriteString(`</w:tbl>`)
	w.paragraph("", "") // Word joins two tables that touch
}

// widthsOf gives columns with more words more room.
func widthsOf(lines [][]*html.Node, columns int) []int {
	need, sum := make([]int, columns), 0
	for i := range need {
		need[i] = 8
		for _, l := range lines {
			if i < len(l) {
				need[i] = max(need[i], min(utf8.RuneCountInString(words(l[i])), 45))
			}
		}
		sum += need[i]
	}
	for i := range need {
		need[i] = need[i] * textWidth / sum
	}
	return need
}

type look struct{ bold, italic, struck, code bool }

// runs writes the words in n.
func runs(n *html.Node, l look, depth int) string {
	if depth > deepest {
		return ""
	}
	var b strings.Builder
	for c := range n.ChildNodes() {
		b.WriteString(run(c, l, depth+1))
	}
	return b.String()
}

func run(n *html.Node, l look, depth int) string {
	switch {
	case n.Type == html.TextNode:
		return l.write(n.Data)
	case is(n, "br"):
		return `<w:r><w:br/></w:r>`
	case is(n, "b"):
		l.bold = true
	case is(n, "i"):
		l.italic = true
	case is(n, "s"):
		l.struck = true
	case is(n, "code"):
		l.code = true
	}
	return runs(n, l, depth)
}

func (l look) write(text string) string {
	props := ""
	if l.code {
		props += `<w:rFonts w:ascii="Consolas" w:hAnsi="Consolas" w:cs="Consolas"/>`
	}
	if l.bold {
		props += `<w:b/>`
	}
	if l.italic {
		props += `<w:i/>`
	}
	if l.struck {
		props += `<w:strike/>`
	}
	if l.code {
		props += `<w:sz w:val="20"/>`
	}
	if props != "" {
		props = `<w:rPr>` + props + `</w:rPr>`
	}
	var b strings.Builder
	for i, line := range strings.Split(strings.Trim(text, "\r"), "\n") {
		if i > 0 {
			b.WriteString(`<w:r><w:br/></w:r>`)
		}
		if line != "" {
			b.WriteString(`<w:r>` + props + `<w:t xml:space="preserve">` + escape(line) + `</w:t></w:r>`)
		}
	}
	return b.String()
}

// escape also drops the characters that may not be in a Word file.
func escape(s string) string {
	s = strings.Map(func(r rune) rune {
		if r < ' ' && r != '\t' || r == 0xFFFE || r == 0xFFFF {
			return -1
		}
		return r
	}, s)
	var b strings.Builder
	_ = xml.EscapeText(&b, []byte(s)) // a strings.Builder cannot fail
	return b.String()
}
