package parsers

import (
	"context"
	"net/url"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// WebPage is a page of the internet as a model reads it. The addresses of its links stand apart: inside the text they would only fill the window.
type WebPage struct {
	Title string `json:"title"`
	Text  string `json:"text"`
	Links []Link `json:"links,omitempty"`
	Cut   bool   `json:"cut,omitempty"` // Limits.HTML was reached
}

// Link is a visible link with its whole address.
type Link struct {
	Text string `json:"text"`
	URL  string `json:"url"`
}

const (
	mostLinks = 300
	longLink  = 1000 // letters
	fewWords  = 400  // bytes; a main part with less is not the whole story
)

// WebPage reads a page that came from address. Menus, headers, footers and side columns are left out.
func (w *Worker) WebPage(ctx context.Context, file []byte, address string) (WebPage, error) {
	a, _, err := w.ask(ctx, request{Format: HTML, Limits: w.Limits, Page: address}, file)
	if err != nil {
		return WebPage{}, err
	}
	if a.Page == nil {
		return WebPage{}, &Error{Code: CodeCrashed}
	}
	return *a.Page, nil
}

func readWebPage(file []byte, address string, l Limits) (*WebPage, error) {
	text, err := pageText(file)
	if err != nil {
		return nil, err
	}
	doc, err := html.Parse(strings.NewReader(text))
	if err != nil {
		return nil, &Error{Code: CodeDepth, Value: 512}
	}
	out := &WebPage{}
	if t := first(doc, atom.Title); t != nil {
		out.Title = shorten(oneLine(words(t)), mostLink)
	}
	base, err := url.Parse(address)
	if err != nil {
		return nil, &Error{Code: CodeDamaged}
	}
	if b := first(doc, atom.Base); b != nil {
		if u, err := base.Parse(attr(b, "href")); err == nil {
			base = u
		}
	}
	out.takeLinks(doc, base)
	part := doc
	if m := contentOf(doc); m != nil && len(oneLine(words(m))) >= fewWords {
		part = m
		hideLists(m)
	} else {
		hideAround(doc, false)
	}
	p := &page{most: int(min(l.HTML, l.Text))}
	p.inside(part, "")
	out.Text, out.Cut = strings.TrimSpace(p.b.String()), p.full
	return out, nil
}

// takeLinks moves the addresses of the links out of the document.
func (w *WebPage) takeLinks(n *html.Node, base *url.URL) {
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if c.Type != html.ElementNode || c.DataAtom != atom.Nav && c.DataAtom != atom.Html && unseen(c) {
			continue
		}
		if c.DataAtom == atom.A {
			to, err := base.Parse(strings.TrimSpace(attr(c, "href")))
			said := shorten(oneLine(words(c)), mostLink)
			if err == nil && (to.Scheme == "https" || to.Scheme == "http") && said != "" && len(to.String()) <= longLink && len(w.Links) < mostLinks {
				to.Fragment = ""
				w.Links = append(w.Links, Link{said, to.String()})
			}
			for i := range c.Attr {
				if c.Attr[i].Key == "href" {
					c.Attr[i].Val = ""
				}
			}
		}
		w.takeLinks(c, base)
	}
}

// contentOf finds what the page itself calls its content.
func contentOf(doc *html.Node) *html.Node {
	var articles []*html.Node
	for n := range doc.Descendants() {
		if n.Type != html.ElementNode {
			continue
		}
		if n.DataAtom == atom.Main || attr(n, "role") == "main" {
			return n
		}
		if n.DataAtom == atom.Article {
			articles = append(articles, n)
		}
	}
	if len(articles) == 1 {
		return articles[0]
	}
	return nil
}

// hideLists marks the lists in the header of the content: other languages, chapters, buttons for sharing.
func hideLists(n *html.Node) {
	for h := range n.Descendants() {
		if h.DataAtom != atom.Header {
			continue
		}
		for l := range h.Descendants() {
			if l.DataAtom == atom.Ul || l.DataAtom == atom.Ol {
				l.Attr = append(l.Attr, html.Attribute{Key: "hidden"})
			}
		}
	}
}

// hideAround marks what stands around the content. The header of an article belongs to it.
func hideAround(n *html.Node, article bool) {
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if c.Type != html.ElementNode {
			continue
		}
		role := attr(c, "role")
		if !article && (c.DataAtom == atom.Header || c.DataAtom == atom.Footer) || c.DataAtom == atom.Aside || role == "navigation" || role == "banner" || role == "contentinfo" || role == "complementary" {
			c.Attr = append(c.Attr, html.Attribute{Key: "hidden"})
			continue
		}
		hideAround(c, article || c.DataAtom == atom.Article)
	}
}
