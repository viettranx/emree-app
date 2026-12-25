package web

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"
	"unicode"

	"localai/internal/netgate"
)

// The sources of search results.
const (
	Tavily     = "tavily"
	Exa        = "exa"
	Brave      = "brave"
	DuckDuckGo = "duckduckgo"
	auto       = "auto"
)

const (
	// MaxQuery is the longest search, in letters.
	MaxQuery   = 400
	maxResults = 5
	maxTitle   = 100
	maxSnippet = 240
	sourceTime = 10 * time.Second
)

// Result is one page that a search found.
type Result struct {
	netgate.Address
	Title, Text string
}

// found is a result as a service gives it.
type found struct{ title, url, text string }

// usual is the order in which the services are asked. DuckDuckGo needs no key and answers best without one; the others stand behind it, because it
// has no official interface and may turn us away. Brave is asked only with a key.
var usual = []string{DuckDuckGo, Exa, Tavily, Brave}

// errStep means that a service answered in a way that lets the next one try: over its limit, blocked, broken or too slow.
var errStep = errors.New("this search service does not answer now")

var ask = map[string]func(ctx context.Context, g Gate, query, key string) ([]found, error){Tavily: tavily, Exa: exa, Brave: brave, DuckDuckGo: duckDuckGo}

// Source is a search service as the settings show it.
type Source struct {
	ID       string `json:"id"`
	HasKey   bool   `json:"has_key"`
	TakesKey bool   `json:"takes_key"`
	NeedsKey bool   `json:"needs_key"`
}

// Sources lists the services in the order in which they are asked.
func (w *Web) Sources() []Source {
	var out []Source
	for _, id := range usual {
		out = append(out, Source{ID: id, HasKey: w.keys.Has(id), TakesKey: slices.Contains(withKey, id), NeedsKey: id == Brave})
	}
	return out
}

// Query brings the words of a search into the form that is shown to the person and sent, letter by letter.
func Query(text string) string {
	text = strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return ' '
		}
		if !unicode.IsPrint(r) { // what cannot be seen must not be sent
			return -1
		}
		return r
	}, strings.ToValidUTF8(text, ""))
	r := []rune(strings.Join(strings.Fields(text), " "))
	return strings.TrimSpace(string(r[:min(len(r), MaxQuery)]))
}

// turns lists the services that can be asked now, in their order. It gives ErrBusy when all of them are resting.
func (w *Web) turns() ([]turn, error) {
	order := []string{w.source()}
	if order[0] == auto {
		order = usual
	}
	var out []turn
	for _, id := range order {
		t := turn{id, w.keys.get(id)}
		if id == Brave && t.key == "" {
			if len(order) == 1 {
				return nil, ErrNoKey
			}
			continue
		}
		if !w.rest.has(t) {
			out = append(out, t)
		}
	}
	if len(out) == 0 {
		return nil, ErrBusy
	}
	return out, nil
}

// Ready says why a search could not work now, so that nobody is asked for nothing.
func (w *Web) Ready() error {
	_, err := w.turns()
	return err
}

// Search asks the services one after the other until one answers. Only the words are sent. Results of blocked websites are left out.
func (w *Web) Search(ctx context.Context, query string) ([]Result, error) {
	turns, err := w.turns()
	if err != nil {
		return nil, err
	}
	slow := 0
	for _, t := range turns {
		one, cancel := context.WithTimeout(ctx, sourceTime)
		list, err := ask[t.id](one, w.gate, Query(query), t.key)
		cancel()
		if h := (*held)(nil); errors.As(err, &h) {
			w.rest.begin(t, h.wait)
		}
		switch {
		case err == nil:
			return w.clean(ctx, list)
		case ctx.Err() != nil:
			return nil, ctx.Err()
		case errors.Is(err, netgate.ErrTimeout):
			slow++
		case !errors.Is(err, errStep) && !errors.Is(err, netgate.ErrNoAnswer):
			return nil, err
		}
	}
	if slow == len(turns) {
		return nil, netgate.ErrTimeout
	}
	return nil, ErrBusy
}

func (w *Web) clean(ctx context.Context, list []found) ([]Result, error) {
	allowed, blocked, err := w.Sites(ctx)
	if err != nil {
		return nil, err
	}
	out := []Result{}
	for _, f := range list {
		a, err := netgate.ParseAddress(f.url)
		if err != nil || judge(allowed, blocked, a.Host) == Blocked || slices.ContainsFunc(out, func(r Result) bool { return r.Key == a.Key }) {
			continue
		}
		title := Short(f.title, maxTitle)
		if title == "" {
			title = a.Host
		}
		if out = append(out, Result{a, title, Short(f.text, maxSnippet)}); len(out) == maxResults {
			break
		}
	}
	return out, nil
}

// Short brings a text on one line of at most n letters.
func Short(text string, n int) string {
	text = strings.Join(strings.Fields(strings.ToValidUTF8(text, "")), " ")
	if r := []rune(text); len(r) > n {
		return strings.TrimSpace(string(r[:n-1])) + "…"
	}
	return text
}
