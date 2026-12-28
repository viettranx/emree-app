// Package export makes files of an answer. It reads the simple page that the chat draws an answer as: headings, paragraphs, lists, tables and code.
package export

import (
	"strings"

	"golang.org/x/net/html"
)

const deepest = 64 // elements inside each other; whatever is deeper is left out

// body returns where the content of a page is.
func body(page string) (*html.Node, error) {
	root, err := html.Parse(strings.NewReader(page))
	if err != nil {
		return nil, err
	}
	if b := first(root, "body"); b != nil {
		return b, nil
	}
	return root, nil
}

func first(n *html.Node, tag string) *html.Node {
	for d := range n.Descendants() {
		if is(d, tag) {
			return d
		}
	}
	return nil
}

func is(n *html.Node, tags ...string) bool {
	if n.Type != html.ElementNode {
		return false
	}
	for _, t := range tags {
		if n.Data == t {
			return true
		}
	}
	return false
}

func attribute(n *html.Node, name string) string {
	for _, a := range n.Attr {
		if a.Key == name {
			return a.Val
		}
	}
	return ""
}

// rows returns the cells of a table line by line. The page only has tables without others inside.
func rows(table *html.Node) [][]*html.Node {
	var out [][]*html.Node
	for tr := range table.Descendants() {
		if !is(tr, "tr") {
			continue
		}
		var line []*html.Node
		for c := range tr.ChildNodes() {
			if is(c, "td", "th") {
				line = append(line, c)
			}
		}
		if len(line) > 0 {
			out = append(out, line)
		}
	}
	return out
}

// words is the text of an element. A line break in it stays one.
func words(n *html.Node) string {
	var b strings.Builder
	for d := range n.Descendants() {
		if d.Type == html.TextNode {
			b.WriteString(d.Data)
		} else if is(d, "br") {
			b.WriteByte('\n')
		}
	}
	return strings.TrimSpace(b.String())
}
