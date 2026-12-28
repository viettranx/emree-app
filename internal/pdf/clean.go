package pdf

import (
	"bytes"
	"html"
	"slices"
	"strings"

	parse "golang.org/x/net/html"
)

// rules keep a page from fetching anything, whatever it says.
const rules = `<meta http-equiv="Content-Security-Policy" content="default-src 'none'; img-src data:; font-src data:; style-src 'unsafe-inline'">`

const (
	// paper is for every page.
	paper = `<style>@page{size:A4;margin:14mm}*{print-color-adjust:exact;-webkit-print-color-adjust:exact}thead{display:table-header-group}tr,img{break-inside:avoid}</style>`
	// look is for pages without a style of their own.
	look = `<style>body{font-family:system-ui,"Segoe UI",Roboto,"Noto Sans",sans-serif;font-size:11pt;line-height:1.5;color:#1c1e21;margin:0}h1{font-size:18pt}h2{font-size:14pt}h3{font-size:12pt}h1,h2,h3{line-height:1.3;break-after:avoid}table{border-collapse:collapse;width:calc(100% - 2pt);margin:8pt 1pt}td,th{border:.5pt solid #999;padding:4pt 6pt;text-align:left;vertical-align:top}th{background:#f0f0ee}img{max-width:100%}</style>`
)

var dropped = []string{"script", "iframe", "frame", "frameset", "object", "embed", "applet", "base", "link", "meta", "noscript", "template", "form", "audio", "video", "source"}

// clean takes programs and everything that comes from elsewhere out of a page. dress gives it the usual look also when it has a style of its own.
func clean(page []byte, dress bool) ([]byte, error) {
	if len(page) > most {
		return nil, ErrFailed
	}
	root, err := parse.Parse(bytes.NewReader(page))
	if err != nil {
		return nil, err
	}
	styled := false
	var walk func(*parse.Node)
	walk = func(n *parse.Node) {
		for k := n.FirstChild; k != nil; {
			next := k.NextSibling
			if k.Type == parse.DoctypeNode || k.Type == parse.CommentNode || k.Type == parse.ElementNode && slices.Contains(dropped, strings.ToLower(k.Data)) {
				n.RemoveChild(k)
			} else {
				styled = styled || k.Type == parse.ElementNode && k.Data == "style"
				walk(k)
			}
			k = next
		}
		n.Attr = slices.DeleteFunc(n.Attr, func(a parse.Attribute) bool {
			name, value := strings.ToLower(a.Key), strings.ToLower(strings.TrimSpace(a.Val))
			switch name {
			case "src", "srcset", "poster", "background", "data", "action", "formaction", "ping":
				return !strings.HasPrefix(value, "data:image/")
			case "href":
				return !strings.HasPrefix(value, "#") && !strings.HasPrefix(value, "https://") && !strings.HasPrefix(value, "http://") && !strings.HasPrefix(value, "mailto:")
			}
			return strings.HasPrefix(name, "on")
		})
	}
	walk(root)
	var out bytes.Buffer
	out.WriteString(`<!DOCTYPE html><meta charset="utf-8">` + rules + paper)
	if dress || !styled {
		out.WriteString(look)
	}
	if err := parse.Render(&out, root); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// pageOf makes a page of text as this app writes and reads it: "# " begins a heading, "- " a list item, lines with "|" are a table and "**" makes words bold.
func pageOf(text string, plain bool) []byte {
	var b strings.Builder
	open := ""
	within := func(tag string) {
		if tag == open {
			return
		}
		if open != "" {
			b.WriteString("</" + open + ">")
		}
		if open = tag; tag != "" {
			b.WriteString("<" + tag + ">")
		}
	}
	for line := range strings.Lines(text) {
		s := strings.TrimSpace(line)
		level := len(s) - len(strings.TrimLeft(s, "#"))
		item, isItem := strings.CutPrefix(strings.Replace(s, "* ", "- ", 1), "- ")
		switch {
		case s == "":
			within("")
		case plain:
			b.WriteString("<p>" + html.EscapeString(s) + "</p>")
		case len(s) > 2 && s[0] == '|' && strings.HasSuffix(s, "|"):
			if strings.Trim(s, "|-: ") == "" {
				continue
			}
			cell := "td"
			if open != "table" {
				cell = "th"
			}
			within("table")
			b.WriteString("<tr>")
			for _, c := range strings.Split(s[1:len(s)-1], "|") {
				b.WriteString("<" + cell + ">" + inline(c) + "</" + cell + ">")
			}
			b.WriteString("</tr>")
		case level > 0 && level <= 6 && strings.HasPrefix(s[level:], " "):
			within("")
			h := string(rune('0' + level))
			b.WriteString("<h" + h + ">" + inline(s[level:]) + "</h" + h + ">")
		case isItem:
			within("ul")
			b.WriteString("<li>" + inline(item) + "</li>")
		default:
			within("")
			b.WriteString("<p>" + inline(s) + "</p>")
		}
	}
	within("")
	return []byte(b.String())
}

func inline(s string) string {
	var b strings.Builder
	parts := strings.Split(strings.TrimSpace(s), "**")
	for i, x := range parts {
		if x = html.EscapeString(x); i%2 == 1 && i < len(parts)-1 {
			x = "<b>" + x + "</b>"
		}
		b.WriteString(x)
	}
	return b.String()
}
