package web

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"golang.org/x/net/html"
)

// send asks a service and reads its JSON. A limit, a block, a missing right and a broken service all mean that the next one may try.
func send(ctx context.Context, g Gate, method, address string, h headers, question any) ([]byte, error) {
	var body []byte
	if question != nil {
		var err error
		if body, err = json.Marshal(question); err != nil {
			return nil, err
		}
		h["Content-Type"] = "application/json"
	}
	r, err := g.Search(ctx, method, address, h, body)
	switch {
	case err != nil:
		return nil, err
	case r.Status == 200:
		return r.Body, nil
	case slices.Contains([]int{401, 402, 403, 429, 432, 433}, r.Status): // 432 and 433 are limits of Tavily
		return nil, &held{r.Wait}
	case r.Status >= 500, r.Status == 408:
		return nil, errStep
	}
	return nil, ErrRefused
}

type m = map[string]any

// https://docs.tavily.com/documentation/keyless.md
func tavily(ctx context.Context, g Gate, query, key string) ([]found, error) {
	h := headers{"X-Tavily-Access-Mode": "keyless"}
	if key != "" {
		h = headers{"Authorization": "Bearer " + key}
	}
	b, err := send(ctx, g, "POST", "https://api.tavily.com/search", h, m{"query": query, "max_results": maxResults, "search_depth": "basic", "chunks_per_source": 1})
	if err != nil {
		return nil, err
	}
	var a struct {
		Results []struct{ Title, URL, Content string }
	}
	if json.Unmarshal(b, &a) != nil {
		return nil, errStep
	}
	out := []found{}
	for _, r := range a.Results {
		out = append(out, found{r.Title, r.URL, r.Content})
	}
	return out, nil
}

type headers = map[string]string

// exa uses the interface of the service with a key, and its open MCP server without one: https://docs.exa.ai/reference/exa-mcp
func exa(ctx context.Context, g Gate, query, key string) ([]found, error) {
	if key == "" {
		return exaOpen(ctx, g, query)
	}
	b, err := send(ctx, g, "POST", "https://api.exa.ai/search", headers{"x-api-key": key}, m{"query": query, "type": "auto", "numResults": maxResults, "contents": m{"highlights": true}})
	if err != nil {
		return nil, err
	}
	var a struct {
		Results []struct {
			Title, URL string
			Highlights []string
		}
	}
	if json.Unmarshal(b, &a) != nil {
		return nil, errStep
	}
	out := []found{}
	for _, r := range a.Results {
		out = append(out, found{r.Title, r.URL, strings.Join(r.Highlights, " ")})
	}
	return out, nil
}

func exaOpen(ctx context.Context, g Gate, query string) ([]found, error) {
	b, err := send(ctx, g, "POST", "https://mcp.exa.ai/mcp", headers{"Accept": "application/json, text/event-stream"}, m{"jsonrpc": "2.0", "id": 1, "method": "tools/call",
		"params": m{"name": "web_search_exa", "arguments": m{"query": query, "numResults": maxResults, "objective": "Pages that answer the query"}}})
	if err != nil {
		return nil, err
	}
	var a struct {
		Result *struct {
			IsError bool
			Content []struct{ Text string }
		}
	}
	if json.Unmarshal(lastEvent(b), &a) != nil {
		return nil, errStep
	}
	if a.Result == nil || a.Result.IsError { // its limit comes as an answer too
		return nil, &held{}
	}
	out := []found{}
	for _, c := range a.Result.Content {
		out = append(out, exaText(c.Text)...)
	}
	return out, nil
}

// marks are signs of Markdown and HTML, which only fill a short snippet.
var marks = regexp.MustCompile(`[|#*]+|-{3,}|\.{3}|</?[a-zA-Z][^<>]*>`)

// lastEvent takes the answer out of a stream of events. An answer that is no stream stays as it is.
func lastEvent(b []byte) []byte {
	out := b
	s := bufio.NewScanner(bytes.NewReader(b))
	s.Buffer(nil, len(b)+1)
	for s.Scan() {
		if data, ok := bytes.CutPrefix(s.Bytes(), []byte("data:")); ok {
			out = bytes.Clone(data)
		}
	}
	return out
}

// exaText reads the results out of a text for models: lines with Title, URL and more, then the words of the page.
func exaText(text string) []found {
	var out []found
	for _, l := range strings.Split(text, "\n") {
		l = strings.TrimSpace(l)
		if title, ok := strings.CutPrefix(l, "Title: "); ok {
			out = append(out, found{title: title})
			continue
		}
		if len(out) == 0 {
			continue
		}
		at := &out[len(out)-1]
		if u, ok := strings.CutPrefix(l, "URL: "); ok && at.url == "" {
			at.url = u
			continue
		}
		name, _, _ := strings.Cut(l, ":")
		if l == "---" || name == "Published" || name == "Published Date" || name == "Author" || l == "Highlights:" || l == "Text:" {
			continue
		}
		at.text += " " + marks.ReplaceAllString(strings.TrimPrefix(l, "Text: "), " ")
	}
	return out
}

// https://api-dashboard.search.brave.com/app/documentation/web-search/get-started
func brave(ctx context.Context, g Gate, query, key string) ([]found, error) {
	b, err := send(ctx, g, "GET", "https://api.search.brave.com/res/v1/web/search?"+url.Values{"q": {query}, "count": {"5"}}.Encode(), headers{"Accept": "application/json", "X-Subscription-Token": key}, nil)
	if err != nil {
		return nil, err
	}
	var a struct {
		Web struct {
			Results []struct{ Title, URL, Description string }
		}
	}
	if json.Unmarshal(b, &a) != nil {
		return nil, errStep
	}
	out := []found{}
	for _, r := range a.Web.Results {
		out = append(out, found{bareText(r.Title), r.URL, bareText(r.Description)})
	}
	return out, nil
}

// bareText takes the marks out of a snippet.
func bareText(s string) string {
	var b strings.Builder
	z := html.NewTokenizer(strings.NewReader(s))
	for z.Next() != html.ErrorToken {
		if t := z.Token(); t.Type == html.TextToken {
			b.WriteString(t.Data)
		}
	}
	return b.String()
}

// duckDuckGo reads the page for browsers without scripts. There is no official interface, so anything but a normal page of results means that
// it does not want us now. We do not try to get round that.
func duckDuckGo(ctx context.Context, g Gate, query, _ string) ([]found, error) {
	r, err := g.Search(ctx, "GET", "https://html.duckduckgo.com/html/?"+url.Values{"q": {query}}.Encode(), headers{"Accept": "text/html"}, nil)
	if err != nil {
		return nil, err
	}
	if r.Status >= 500 {
		return nil, errStep
	}
	if r.Status != 200 {
		return nil, &held{r.Wait}
	}
	return duckPage(r.Body)
}

// duckPage reads tags one by one. A tree of the page is not needed, and an odd page cannot make one that is costly.
func duckPage(b []byte) ([]found, error) {
	out, none := []found{}, false
	z := html.NewTokenizer(bytes.NewReader(b))
	into, end := (*string)(nil), "" // where the text goes, until this tag closes
	for z.Next() != html.ErrorToken {
		t := z.Token()
		switch t.Type {
		case html.TextToken:
			if into != nil {
				*into += t.Data
			}
		case html.EndTagToken:
			if t.Data == end {
				into, end = nil, ""
			}
		case html.StartTagToken:
			class, href := "", ""
			for _, a := range t.Attr {
				switch a.Key {
				case "class":
					class = " " + a.Val + " "
				case "href":
					href = a.Val
				}
			}
			switch {
			case strings.Contains(class, " result__a "):
				out = append(out, found{url: behind(href)})
				into, end = &out[len(out)-1].title, t.Data
			case strings.Contains(class, " result__snippet ") && len(out) > 0:
				into, end = &out[len(out)-1].text, t.Data
			case strings.Contains(class, "no-results"):
				none = true
			}
		}
	}
	if len(out) == 0 && !none {
		return nil, &held{}
	}
	return out, nil
}

// behind takes the address out of a link that counts clicks. Advertisements have none, so they are dropped later.
func behind(href string) string {
	u, err := url.Parse(href)
	if err != nil {
		return ""
	}
	if to := u.Query().Get("uddg"); to != "" {
		if strings.Contains(to, "duckduckgo.com/y.js") {
			return ""
		}
		return to
	}
	if u.Host == "" || strings.HasSuffix(u.Host, "duckduckgo.com") {
		return ""
	}
	return u.String()
}
