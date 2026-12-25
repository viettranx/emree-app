package parsers

import (
	"archive/zip"
	"bytes"
	"strings"
)

const (
	simpleTypes = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/><Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/></Types>`
	simpleRels = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="word/document.xml"/></Relationships>`
	simpleHead = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body>`
)

// SimpleDOCX makes a plain new file with each paragraph and its new text under it, for when the original cannot be changed.
func SimpleDOCX(d Document, changes []Change, mark string) ([]byte, error) {
	var b strings.Builder
	b.WriteString(simpleHead)
	byBlock := make(map[int]Change, len(changes))
	for _, c := range changes {
		byBlock[c.Block] = c
	}
	line := func(text, look string) {
		b.WriteString(`<w:p><w:r><w:rPr>` + look + `</w:rPr><w:t xml:space="preserve">` + escapeXML(text) + `</w:t></w:r></w:p>`)
	}
	for i, x := range d.Blocks {
		look := ""
		if x.Kind == Heading {
			look = "<w:b/>"
		}
		line(x.Text(), look)
		c, ok := byBlock[i]
		switch {
		case !ok:
		case c.Failed:
			line(mark, `<w:highlight w:val="yellow"/>`)
		default:
			line(Plain(c.Pieces), look+`<w:color w:val="1F4E79"/>`)
		}
	}
	b.WriteString(`</w:body></w:document>`)
	return simplePackage(b.String())
}

func simplePackage(document string) ([]byte, error) {
	var out bytes.Buffer
	w := zip.NewWriter(&out)
	for _, f := range [][2]string{{"[Content_Types].xml", simpleTypes}, {"_rels/.rels", simpleRels}, {"word/document.xml", document}} {
		if err := addFile(w, &zip.FileHeader{Name: f[0], Method: zip.Deflate}, []byte(f[1])); err != nil {
			return nil, err
		}
	}
	if err := w.Close(); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}
