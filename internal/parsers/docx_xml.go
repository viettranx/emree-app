package parsers

import (
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"strings"
)

// node is an element of an XML file with its place in the bytes, so that everything we do not change is copied and never written anew.
type node struct {
	name       string // with a short prefix for the namespaces we know: "w:p"
	start, end int    // the whole element
	open       int    // end of the start tag
	close      int    // start of the end tag; open and close are equal for an empty element
	kids       []*node
	text       string // only of w:t and w:instrText
	attr       map[string]string
}

var namespaces = map[string]string{
	"http://schemas.openxmlformats.org/wordprocessingml/2006/main":      "w:",
	"http://purl.oclc.org/ooxml/wordprocessingml/main":                  "w:",
	"http://schemas.openxmlformats.org/markup-compatibility/2006":       "mc:",
	"http://schemas.openxmlformats.org/officeDocument/2006/math":        "m:",
	"http://purl.oclc.org/ooxml/officeDocument/math":                    "m:",
	"http://schemas.openxmlformats.org/package/2006/content-types":      "ct:",
	"http://schemas.openxmlformats.org/officeDocument/2006/sharedTypes": "s:",
}

// readXML builds the tree. Go's decoder never fetches anything and knows no entities but the five standard ones; a DOCTYPE is refused all the same.
func readXML(b []byte, maxDepth int) (*node, error) {
	d := xml.NewDecoder(bytes.NewReader(b))
	root := &node{}
	stack := []*node{root}
	for {
		from := int(d.InputOffset())
		tok, err := d.Token()
		if errors.Is(err, io.EOF) {
			if len(stack) != 1 || len(root.kids) != 1 {
				return nil, &Error{Code: CodeDamaged}
			}
			return root.kids[0], nil
		}
		if err != nil {
			return nil, &Error{Code: CodeDamaged}
		}
		top := stack[len(stack)-1]
		switch t := tok.(type) {
		case xml.Directive:
			return nil, &Error{Code: CodeDoctype}
		case xml.StartElement:
			if len(stack) > maxDepth {
				return nil, &Error{Code: CodeDepth, Value: int64(maxDepth)}
			}
			n := &node{name: namespaces[t.Name.Space] + t.Name.Local, start: from, open: int(d.InputOffset())}
			for _, a := range t.Attr {
				switch a.Name.Local {
				case "val", "fldCharType", "type", "space", "PartName", "ContentType", "id", "name":
					if n.attr == nil {
						n.attr = map[string]string{}
					}
					n.attr[a.Name.Local] = a.Value
				}
			}
			top.kids = append(top.kids, n)
			stack = append(stack, n)
		case xml.EndElement:
			top.close, top.end = from, int(d.InputOffset())
			stack = stack[:len(stack)-1]
		case xml.CharData:
			if top.name == "w:t" || top.name == "w:instrText" {
				top.text += string(t)
			}
		}
	}
}

func (n *node) kid(name string) *node {
	for _, k := range n.kids {
		if k.name == name {
			return k
		}
	}
	return nil
}

func escapeXML(s string) string {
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
