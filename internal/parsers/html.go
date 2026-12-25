package parsers

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
	"golang.org/x/net/html/charset"

	"localai/internal/lang"
)

const (
	mostLink = 300 // letters of an address
	mostCell = 500
	mostWide = 50 // columns
)

// readHTML writes what a person sees on a web page as Markdown. Programs, styles, menus and hidden parts are left out: nobody sees them, so they may hold words that are only meant for a model.
// A long page is cut at l.HTML, and says so.
func readHTML(file []byte, l Limits) (string, error) {
	text, err := pageText(file)
	if err != nil {
		return "", err
	}
	doc, err := html.Parse(strings.NewReader(text)) // it refuses more than 512 elements inside each other
	if err != nil {
		return "", &Error{Code: CodeDepth, Value: 512}
	}
	p := &page{most: int(min(l.HTML, l.Text))}
	if t := first(doc, atom.Title); t != nil {
		title := oneLine(words(t))
		if h := first(doc, atom.H1); title != "" && (h == nil || oneLine(words(h)) != title) {
			p.line("# "+title, "")
			p.gap = true
		}
	}
	p.inside(doc, "")
	if p.full {
		p.b.WriteString("\n\n" + lang.T("[Đã cắt bớt: trang này dài, app chỉ lấy khoảng %d KB đầu. Phần sau chưa được đọc.]", p.most>>10))
	}
	return strings.TrimSpace(p.b.String()), nil
}

// pageText follows the encoding that the page names, else it is found out as for a plain text.
func pageText(file []byte) (string, error) {
	if e, name, sure := charset.DetermineEncoding(file[:min(len(file), 1024)], "text/html"); sure && name != "utf-8" && !strings.HasPrefix(name, "utf-16") {
		if out, err := e.NewDecoder().Bytes(file); err == nil {
			return string(out), nil
		}
	}
	text, _, err := decode(file)
	return text, err
}

type page struct {
	b    strings.Builder
	most int
	full bool
	gap  bool   // an empty line is due
	last string // the indent of the line before
	mark string // the sign of a list, for the next line
	list int    // lists around this place; their items stand close together
}

func (p *page) line(s, indent string) {
	if p.mark != "" {
		s, p.mark = p.mark+s, ""
	} else {
		s = indent + s
	}
	if left := p.most - p.b.Len() - 2; p.full || len(s) > left {
		if s = strings.ToValidUTF8(s[:max(0, min(left, len(s)))], ""); p.full || left < 200 {
			p.full = true
			return
		}
		p.full = true
	}
	if p.b.Len() > 0 {
		p.b.WriteString("\n")
		if p.gap {
			if strings.Contains(indent, ">") && strings.HasPrefix(p.last, indent) { // inside a quote
				p.b.WriteString(strings.TrimRight(indent, " "))
			}
			p.b.WriteString("\n")
		}
	}
	p.gap, p.last = false, indent
	p.b.WriteString(s)
}

func (p *page) end() { p.gap = p.gap || p.list == 0 }

func (p *page) inside(n *html.Node, indent string) {
	var run strings.Builder
	flush := func() {
		if s := oneLine(run.String()); s != "" {
			p.line(s, indent)
		}
		run.Reset()
	}
	for c := n.FirstChild; c != nil && !p.full; c = c.NextSibling {
		switch {
		case c.Type == html.TextNode:
			run.WriteString(c.Data)
			continue
		case c.Type != html.ElementNode || unseen(c):
			continue
		}
		switch c.DataAtom {
		case atom.Br:
			flush()
		case atom.H1, atom.H2, atom.H3, atom.H4, atom.H5, atom.H6:
			flush()
			if s := oneLine(words(c)); s != "" {
				p.end()
				p.line(strings.Repeat("#", int(c.Data[1]-'0'))+" "+s, indent)
				p.end()
			}
		case atom.Ul, atom.Ol, atom.Menu:
			flush()
			p.items(c, indent)
		case atom.Table:
			flush()
			p.end()
			p.table(c, indent)
			p.end()
		case atom.Pre:
			flush()
			p.end()
			p.line("```", indent)
			for _, l := range strings.Split(strings.Trim(raw(c), "\n"), "\n") {
				p.line(strings.ReplaceAll(strings.TrimRight(l, " \r\t"), "```", "'''"), indent)
			}
			p.line("```", indent)
			p.end()
		case atom.Blockquote:
			flush()
			p.end()
			p.inside(c, indent+"> ")
			p.end()
		default:
			if !blocky[c.DataAtom] && !holdsBlock(c) {
				run.WriteString(inline(c))
				continue
			}
			flush()
			if blocky[c.DataAtom] {
				p.end()
			}
			p.inside(c, indent)
			if blocky[c.DataAtom] {
				p.end()
			}
		}
	}
	flush()
}

func (p *page) items(n *html.Node, indent string) {
	p.end()
	p.list++
	i := 0
	for c := n.FirstChild; c != nil && !p.full; c = c.NextSibling {
		if c.Type != html.ElementNode || unseen(c) {
			continue
		}
		i++
		sign := "- "
		if n.DataAtom == atom.Ol {
			sign = fmt.Sprintf("%d. ", i)
		}
		p.mark = indent + sign
		p.inside(c, indent+"  ")
		p.mark = ""
	}
	p.list--
	p.end()
}

func (p *page) table(n *html.Node, indent string) {
	var rows [][]*html.Node
	nested := false
	var find func(*html.Node)
	find = func(n *html.Node) {
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			switch {
			case c.Type != html.ElementNode || unseen(c):
			case c.DataAtom == atom.Tr:
				rows = append(rows, nil)
				find(c)
			case (c.DataAtom == atom.Td || c.DataAtom == atom.Th) && len(rows) > 0:
				rows[len(rows)-1] = append(rows[len(rows)-1], c)
				nested = nested || first(c, atom.Table) != nil
			default:
				find(c)
			}
		}
	}
	find(n)
	wide := 0
	for _, r := range rows {
		wide = max(wide, len(r))
	}
	wide = min(wide, mostWide)
	if nested || wide < 2 { // it only puts things in their places
		for _, r := range rows {
			for _, c := range r {
				p.inside(c, indent)
				p.end()
			}
		}
		return
	}
	head := true
	for _, r := range rows {
		cells, some := make([]string, wide), false
		for i := range min(wide, len(r)) {
			cells[i] = strings.ReplaceAll(shorten(oneLine(words(r[i])), mostCell), "|", `\|`)
			some = some || cells[i] != ""
		}
		if !some {
			continue
		}
		p.line("| "+strings.Join(cells, " | ")+" |", indent)
		if head {
			p.line("|"+strings.Repeat(" --- |", wide), indent)
			head = false
		}
	}
}

var blocky = map[atom.Atom]bool{}

func init() {
	for _, a := range []atom.Atom{atom.Html, atom.Body, atom.P, atom.Div, atom.Section, atom.Article, atom.Main, atom.Header, atom.Footer, atom.Aside, atom.Figure, atom.Figcaption,
		atom.Form, atom.Fieldset, atom.Dl, atom.Dt, atom.Dd, atom.Address, atom.Details, atom.Summary, atom.Center, atom.Hr, atom.Li} {
		blocky[a] = true
	}
}

func holdsBlock(n *html.Node) bool {
	for c := range n.Descendants() {
		switch c.DataAtom {
		case atom.H1, atom.H2, atom.H3, atom.H4, atom.H5, atom.H6, atom.Ul, atom.Ol, atom.Menu, atom.Table, atom.Pre, atom.Blockquote, atom.Br:
			return true
		}
		if blocky[c.DataAtom] {
			return true
		}
	}
	return false
}

var notShown = regexp.MustCompile(`(?i)(display\s*:\s*none|visibility\s*:\s*hidden|opacity\s*:\s*0(\.0+)?\s*(;|$|!)|font-size\s*:\s*0[a-z%]*\s*(;|$|!))`)

func unseen(n *html.Node) bool {
	switch n.DataAtom {
	case atom.Head, atom.Script, atom.Style, atom.Noscript, atom.Template, atom.Svg, atom.Math, atom.Iframe, atom.Object, atom.Embed, atom.Canvas, atom.Audio, atom.Video, atom.Nav, atom.Select, atom.Textarea, atom.Button, atom.Input, atom.Dialog:
		return true
	}
	for _, a := range n.Attr {
		if a.Key == "hidden" || a.Key == "aria-hidden" && a.Val == "true" || a.Key == "style" && notShown.MatchString(a.Val) {
			return true
		}
	}
	return false
}

// words is the text below a node on one line, with the marks of Markdown.
func words(n *html.Node) string {
	var b strings.Builder
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if c.Type == html.TextNode {
			b.WriteString(c.Data)
		} else if c.Type == html.ElementNode && !unseen(c) {
			b.WriteString(inline(c))
		}
	}
	return b.String()
}

func inline(n *html.Node) string {
	if n.DataAtom == atom.Br {
		return " "
	}
	if n.DataAtom == atom.Img {
		if s := shorten(oneLine(attr(n, "alt")), mostLink); s != "" {
			return lang.T(" (ảnh: %s) ", s)
		}
		return ""
	}
	s := words(n)
	inner := oneLine(s)
	if inner == "" {
		return s
	}
	switch n.DataAtom {
	case atom.B, atom.Strong:
		return around(s, "**"+inner+"**")
	case atom.Code:
		return around(s, "`"+inner+"`")
	case atom.A:
		if u, err := url.Parse(strings.TrimSpace(attr(n, "href"))); err == nil && (u.Scheme == "http" || u.Scheme == "https" || u.Scheme == "mailto") && len(u.String()) <= mostLink {
			return around(s, "["+inner+"]("+u.String()+")")
		}
	}
	if blocky[n.DataAtom] || n.DataAtom == atom.Td || n.DataAtom == atom.Th {
		return " " + s + " "
	}
	return s
}

// around keeps the spaces at both ends of the text outside the marks.
func around(s, marked string) string {
	if strings.TrimLeft(s, " \n\t") != s {
		marked = " " + marked
	}
	if strings.TrimRight(s, " \n\t") != s {
		marked += " "
	}
	return marked
}

func raw(n *html.Node) string {
	var b strings.Builder
	for c := range n.Descendants() {
		if c.Type == html.TextNode {
			b.WriteString(c.Data)
		}
	}
	return b.String()
}

func attr(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}

func first(n *html.Node, a atom.Atom) *html.Node {
	for c := range n.Descendants() {
		if c.DataAtom == a {
			return c
		}
	}
	return nil
}
