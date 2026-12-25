package parsers

import (
	"strings"
)

// NewDOCX makes a Word file from text as models write it: "# " begins a heading, "- " a list item, and lines with "|" are a table.
func NewDOCX(text string) ([]byte, error) {
	var b strings.Builder
	b.WriteString(simpleHead)
	para := func(s, props, look string) string {
		// Every second stretch between two "**" is bold.
		out := "<w:p>" + props
		for i, x := range strings.Split(s, "**") {
			if x == "" {
				continue
			}
			style := look
			if i%2 == 1 && !strings.Contains(look, "<w:b/>") {
				style = "<w:b/>" + look
			}
			out += `<w:r><w:rPr>` + style + `</w:rPr><w:t xml:space="preserve">` + escapeXML(x) + `</w:t></w:r>`
		}
		return out + "</w:p>"
	}
	table := false
	closeTable := func() {
		if table {
			b.WriteString("</w:tbl><w:p/>")
		}
		table = false
	}
	for _, l := range strings.Split(strings.ReplaceAll(strings.TrimSpace(text), "\r\n", "\n"), "\n") {
		s := strings.TrimSpace(l)
		if len(s) > 2 && strings.HasPrefix(s, "|") && strings.HasSuffix(s, "|") {
			if strings.Trim(s, "|-: ") == "" { // the line under the head of a Markdown table
				continue
			}
			if !table {
				b.WriteString(`<w:tbl><w:tblPr><w:tblW w:w="5000" w:type="pct"/><w:tblBorders>`)
				for _, side := range []string{"top", "left", "bottom", "right", "insideH", "insideV"} {
					b.WriteString(`<w:` + side + ` w:val="single" w:sz="4" w:space="0" w:color="999999"/>`)
				}
				b.WriteString(`</w:tblBorders></w:tblPr>`)
			}
			table = true
			b.WriteString("<w:tr>")
			for _, c := range strings.Split(s[1:len(s)-1], "|") {
				b.WriteString("<w:tc><w:tcPr/>" + para(strings.TrimSpace(c), "", "") + "</w:tc>")
			}
			b.WriteString("</w:tr>")
			continue
		}
		closeTable()
		level := len(s) - len(strings.TrimLeft(s, "#"))
		switch rest, item := strings.CutPrefix(s, "- "); {
		case level > 0 && level <= 6 && strings.HasPrefix(s[level:], " "):
			size := map[int]string{1: "36", 2: "30"}[level]
			if size == "" {
				size = "26"
			}
			b.WriteString(para(strings.TrimSpace(s[level:]), `<w:pPr><w:keepNext/><w:outlineLvl w:val="`+string(rune('0'+level-1))+`"/></w:pPr>`, `<w:b/><w:sz w:val="`+size+`"/>`))
		case item:
			b.WriteString(para("• "+rest, `<w:pPr><w:ind w:left="360" w:hanging="200"/></w:pPr>`, ""))
		default:
			b.WriteString(para(s, "", ""))
		}
	}
	closeTable()
	b.WriteString(`</w:body></w:document>`)
	return simplePackage(b.String())
}
