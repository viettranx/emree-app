package web

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/zalando/go-keyring"

	"localai/internal/netgate"
	"localai/internal/parsers"
	"localai/internal/storage"
)

func TestMain(m *testing.M) {
	if len(os.Args) > 1 && os.Args[1] == "worker" { // the test program plays the app that reads pages
		if parsers.RunWorker(os.Stdin, os.Stdout) != nil {
			os.Exit(1)
		}
		return
	}
	keyring.MockInit() // never the real keychain
	os.Exit(m.Run())
}

type call struct {
	host, body string
	headers    map[string]string
}

type internet struct {
	calls   []call
	answers map[string]func() (int, string, error) // of the services, by host
	wait    time.Duration
	pages   map[string]netgate.Page
	opened  []string
}

func (n *internet) Offline() bool { return false }
func (n *internet) Search(_ context.Context, _, address string, headers map[string]string, body []byte) (netgate.Reply, error) {
	u, _ := url.Parse(address)
	n.calls = append(n.calls, call{u.Host, string(body) + u.Query().Get("q"), headers})
	if a := n.answers[u.Host]; a != nil {
		code, out, err := a()
		return netgate.Reply{Status: code, Body: []byte(out), Wait: n.wait}, err
	}
	return netgate.Reply{Status: 429, Wait: n.wait}, nil
}
func (n *internet) ReadPage(_ context.Context, a netgate.Address) (netgate.Page, error) {
	n.opened = append(n.opened, a.URL)
	if p, ok := n.pages[a.URL]; ok {
		return p, nil
	}
	return netgate.Page{Status: 404}, nil
}

func open(t *testing.T, n *internet, source string) *Web {
	t.Helper()
	s, err := storage.Open(t.Context(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return New(s.DB, n, func() string { return source }, "test")
}

func hosts(n *internet) string {
	var out []string
	for _, c := range n.calls {
		out = append(out, c.host)
	}
	return strings.Join(out, " ")
}

const duck = `<div class="result results_links web-result"><h2><a rel="nofollow" class="result__a" href="//duckduckgo.com/l/?uddg=https%3A%2F%2Fwww.nvidia.com%2Frtx%3Fa%3D1&amp;rut=x">RTX <b>5070</b></a></h2><a class="result__snippet" href="x">12 GB <b>GDDR7</b> &amp; hơn</a></div>
<div class="result result--ad"><a class="result__a" href="//duckduckgo.com/l/?uddg=https%3A%2F%2Fduckduckgo.com%2Fy.js%3Fad">Mua ngay</a></div>
<div class="result"><a class="result__a" href="http://192.168.1.1/">trong nhà</a></div>`

func say(code int, body string) func() (int, string, error) {
	return func() (int, string, error) { return code, body, nil }
}

func TestSearchGoesToTheNextSourceOnlyWhenOneIsBusy(t *testing.T) {
	good := say(200, `{"results":[{"title":"A","url":"https://a.vn/x","content":"chữ"}]}`)
	mcp := "event: message\ndata: " + `{"result":{"content":[{"type":"text","text":"Title: B\nURL: https://b.vn/\nPublished: 2026\nHighlights:\nmột\nhai\n---\nTitle: C\nURL: https://c.vn/\nText: ba"}]}}` + "\n\n"
	for name, c := range map[string]struct {
		answers map[string]func() (int, string, error)
		asked   string
		first   string
		err     error
	}{
		"first":       {map[string]func() (int, string, error){"html.duckduckgo.com": say(200, duck)}, "html.duckduckgo.com", "https://www.nvidia.com/rtx?a=1", nil},
		"blocked":     {map[string]func() (int, string, error){"html.duckduckgo.com": say(202, duck), "mcp.exa.ai": say(200, mcp)}, "html.duckduckgo.com mcp.exa.ai", "https://b.vn/", nil},
		"odd page":    {map[string]func() (int, string, error){"html.duckduckgo.com": say(200, "<p>Are you a robot?"), "mcp.exa.ai": say(200, mcp)}, "html.duckduckgo.com mcp.exa.ai", "https://b.vn/", nil},
		"limit twice": {map[string]func() (int, string, error){"mcp.exa.ai": say(200, `{"result":{"isError":true}}`), "api.tavily.com": good}, "html.duckduckgo.com mcp.exa.ai api.tavily.com", "https://a.vn/x", nil},
		"all":         {map[string]func() (int, string, error){}, "html.duckduckgo.com mcp.exa.ai api.tavily.com", "", ErrBusy},
		"our mistake": {map[string]func() (int, string, error){"api.tavily.com": say(400, "")}, "html.duckduckgo.com mcp.exa.ai api.tavily.com", "", ErrRefused},
		"no network": {map[string]func() (int, string, error){"html.duckduckgo.com": func() (int, string, error) { return 0, "", netgate.ErrNoNetwork }},
			"html.duckduckgo.com", "", netgate.ErrNoNetwork},
	} {
		n := &internet{answers: c.answers}
		got, err := open(t, n, "auto").Search(t.Context(), "RTX 5070")
		if !errors.Is(err, c.err) || hosts(n) != c.asked || c.first != "" && (len(got) == 0 || got[0].URL != c.first) {
			t.Errorf("%s: %+v %v, asked %s", name, got, err, hosts(n))
		}
	}
}

func TestResultsAreClean(t *testing.T) {
	if got := exaText("Title: A\nURL: https://a.vn/\n## Bộ nhớ\n| --- |\n| 12 GB<sup>x</sup> | a < b"); len(got) != 1 || Short(got[0].text, 100) != "Bộ nhớ 12 GB x a < b" {
		t.Errorf("%+v", got)
	}
	list, err := duckPage([]byte(duck))
	if err != nil || len(list) != 3 || list[0].title != "RTX 5070" || list[0].text != "12 GB GDDR7 & hơn" {
		t.Fatalf("%+v %v", list, err)
	}
	if list, err := duckPage([]byte(`<div class="no-results">`)); err != nil || len(list) != 0 {
		t.Error(list, err)
	}
	n := &internet{answers: map[string]func() (int, string, error){"html.duckduckgo.com": say(200, duck)}}
	w := open(t, n, DuckDuckGo)
	if got, err := w.Search(t.Context(), "a"); err != nil || len(got) != 1 || hosts(n) != "html.duckduckgo.com" {
		t.Errorf("%+v %v", got, err)
	}
	if err := w.Block(t.Context(), "nvidia.com", true); err != nil {
		t.Fatal(err)
	}
	if got, err := w.Search(t.Context(), "a"); err != nil || len(got) != 0 {
		t.Errorf("a blocked website was found: %+v %v", got, err)
	}
}

func TestOnlyTheWordsAreSent(t *testing.T) {
	n := &internet{}
	_, _ = open(t, n, "auto").Search(t.Context(), " một\n\u200bhai "+strings.Repeat("ă ", 400))
	for _, c := range n.calls {
		sent := c.body
		if strings.HasPrefix(sent, "{") {
			var q struct {
				Query  string
				Params struct{ Arguments struct{ Query string } }
			}
			if err := json.Unmarshal([]byte(c.body), &q); err != nil {
				t.Fatal(err)
			}
			sent = q.Query + q.Params.Arguments.Query
		}
		if !strings.HasPrefix(sent, "một hai ă") || utf8.RuneCountInString(sent) > MaxQuery {
			t.Errorf("%s got %q", c.host, sent)
		}
	}
}

func TestKeys(t *testing.T) {
	n := &internet{answers: map[string]func() (int, string, error){"api.search.brave.com": say(200, `{"web":{"results":[{"title":"<b>A</b> &amp; B","url":"https://a.vn","description":"x"}]}}`)}}
	w := open(t, n, Brave)
	if _, err := w.Search(t.Context(), "a"); !errors.Is(err, ErrNoKey) || len(n.calls) != 0 {
		t.Error(err)
	}
	for _, bad := range []string{"", "a b", "a\r\nHost: x", strings.Repeat("a", 501)} {
		if err := w.Keys().Set(Brave, bad); !errors.Is(err, ErrBadKey) {
			t.Errorf("%q: %v", bad, err)
		}
	}
	if err := errors.Join(w.Keys().Set(Brave, " secret "), w.Keys().Set(Tavily, "secret2")); err != nil || w.Keys().Set(DuckDuckGo, "x") == nil {
		t.Fatal(err)
	}
	if got, err := w.Search(t.Context(), "a"); err != nil || len(got) != 1 || got[0].Title != "A & B" || n.calls[0].headers["X-Subscription-Token"] != "secret" {
		t.Errorf("%+v %v", got, err)
	}
	// The page learns that there is a key, and the database holds nothing of it.
	shown, _ := json.Marshal(w.Sources())
	if strings.Contains(string(shown), "secret") || !strings.Contains(string(shown), `{"id":"tavily","has_key":true`) {
		t.Error(string(shown))
	}
	if err := w.Keys().RemoveAll(); err != nil || w.Keys().Has(Brave) || w.Keys().Has(Tavily) {
		t.Error("a key is left", err)
	}
}

func TestABusySourceIsLeftAlone(t *testing.T) {
	for name, c := range map[string]struct{ said, rests time.Duration }{"silent": {0, time.Minute}, "said": {3 * time.Minute, 3 * time.Minute}, "too long": {time.Hour, 10 * time.Minute}} {
		n := &internet{wait: c.said, answers: map[string]func() (int, string, error){"html.duckduckgo.com": say(503, "")}}
		w := open(t, n, "auto")
		now := time.Now()
		w.rest.now = func() time.Time { return now }
		search := func(want string) {
			t.Helper()
			n.calls = nil
			if _, err := w.Search(t.Context(), "a"); !errors.Is(err, ErrBusy) || hosts(n) != want {
				t.Errorf("%s: %v, asked %q", name, err, hosts(n))
			}
		}
		search("html.duckduckgo.com mcp.exa.ai api.tavily.com")
		now = now.Add(c.rests - time.Second)
		search("html.duckduckgo.com") // broken is not blocked
		n.answers["html.duckduckgo.com"] = say(202, "")
		search("html.duckduckgo.com")
		if n.calls = nil; !errors.Is(w.Ready(), ErrBusy) {
			t.Error("all are resting")
		}
		search("")
		now = now.Add(2 * time.Second)
		search("mcp.exa.ai api.tavily.com")
		if err := w.Keys().Set(Tavily, "fresh"); err != nil {
			t.Fatal(err)
		}
		search("api.tavily.com") // a key has a limit of its own
		if err := w.Keys().RemoveAll(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestWWWIsTheSameWebsite(t *testing.T) {
	for _, names := range [][2]string{{"example.com", "www.example.com"}, {"www.example.com", "example.com"}} {
		w := open(t, &internet{}, "auto")
		for _, c := range []struct {
			do   func(context.Context, string, bool) error
			want Verdict
		}{{w.Allow, Allowed}, {w.Block, Blocked}, {w.Allow, Allowed}} {
			if err := c.do(t.Context(), names[0], false); err != nil {
				t.Fatal(err)
			}
			for host, want := range map[string]Verdict{"example.com": c.want, "www.example.com": c.want, "news.example.com": Unknown, "www.news.example.com": Unknown,
				"www.example.com.evil.net": Unknown, "example.com.evil.net": Unknown, "wwwexample.com": Unknown, "www2.example.com": Unknown} {
				if got, err := w.Judge(t.Context(), host); err != nil || got != want {
					t.Errorf("%s in the list, %s is %v, %v", names[0], host, got, err)
				}
			}
			names[0], names[1] = names[1], names[0] // the next entry replaces this one under its other name
		}
		if err := errors.Join(w.Remove(t.Context(), names[0]), w.Remove(t.Context(), "www.nvidia.com")); err != nil {
			t.Fatal(err)
		}
		for _, host := range []string{"example.com", "www.example.com", "nvidia.com", "www.nvidia.com"} {
			if got, _ := w.Judge(t.Context(), host); got != Unknown {
				t.Errorf("%s is still %v", host, got)
			}
		}
	}
}

func TestLists(t *testing.T) {
	w := open(t, &internet{}, "auto")
	is := func(host string, want Verdict) {
		t.Helper()
		if got, err := w.Judge(t.Context(), host); err != nil || got != want {
			t.Errorf("%s is %v, %v", host, got, err)
		}
	}
	is("vi.wikipedia.org", Allowed)
	is("notwikipedia.org", Unknown)
	is("wikipedia.org.example.com", Unknown)
	is("chinhphu.gov.vn", Allowed)
	if err := errors.Join(w.Allow(t.Context(), "https://Bücher.example/a", false), w.Block(t.Context(), "en.wikipedia.org", false), w.Remove(t.Context(), "nvidia.com"), w.Allow(t.Context(), "news.example.com", true)); err != nil {
		t.Fatal(err)
	}
	is("xn--bcher-kva.example", Allowed)
	is("news.xn--bcher-kva.example", Unknown)
	is("en.wikipedia.org", Blocked)
	is("vi.wikipedia.org", Allowed)
	is("nvidia.com", Unknown)
	if err := w.Block(t.Context(), "example.com", true); err != nil {
		t.Fatal(err)
	}
	is("news.example.com", Blocked) // a block wins over the narrower entry
	for text, want := range map[string]error{"192.168.1.1": netgate.ErrLocal, "com.vn": ErrTooWide, "không phải": netgate.ErrRefused, "vn": netgate.ErrLocal} {
		if err := w.Allow(t.Context(), text, true); !errors.Is(err, want) {
			t.Errorf("%s: %v", text, err)
		}
	}
	if err := w.Reset(t.Context()); err != nil {
		t.Fatal(err)
	}
	groups, blocked, err := w.Sites(t.Context())
	if err != nil || len(groups) != 4 || len(groups[1].Sites) != 3 || len(groups[3].Sites) != 0 || !slices.Contains(blocked, Site{"example.com", true}) {
		t.Errorf("%+v %+v %v", groups, blocked, err)
	}
}

func TestReadingFollowsOnlyAllowedRedirects(t *testing.T) {
	html := func(s string) netgate.Page { return netgate.Page{Status: 200, Type: "text/html", Body: []byte(s)} }
	to := func(s string) netgate.Page { return netgate.Page{Status: 302, To: s} }
	n := &internet{pages: map[string]netgate.Page{
		"https://a.vn/":      to("http://a.vn/moi"),
		"https://a.vn/moi":   html(`<title>Trang A</title><p>chào <a href="/b">b</a>`),
		"https://a.vn/ra":    to("https://b.vn/x"),
		"https://b.vn/x":     html("b"),
		"https://a.vn/nha":   to("https://127.0.0.1/"),
		"https://a.vn/loop":  to("https://a.vn/loop"),
		"https://a.vn/www":   to("https://www.a.vn/x"),
		"https://www.a.vn/x": html("www"),
		"https://a.vn/www2":  to("https://www.a.vn/y"),
		"https://www.a.vn/y": to("https://www.www.a.vn/"),
		"https://a.vn/evil":  to("https://www.a.vn.evil.net/"),
		"https://a.vn/403":   {Status: 403},
		"https://a.vn/js":    html("<script>x</script>"),
		"https://a.vn/txt":   {Status: 200, Type: "text/plain", Body: []byte("chữ")},
	}}
	w := open(t, n, "auto")
	worker := &parsers.Worker{Program: os.Args[0], Args: []string{"worker"}, Limits: parsers.DefaultLimits}
	read := func(address string, others bool) (Page, error) {
		a, err := netgate.ParseAddress(address)
		if err != nil {
			t.Fatal(err)
		}
		return w.Read(t.Context(), worker, a, func(string) bool { return others })
	}
	if p, err := read("a.vn", false); err != nil || p.Title != "Trang A" || p.Text != "chào b" || p.URL != "https://a.vn/moi" || len(p.Links) != 1 || p.Links[0].URL != "https://a.vn/b" {
		t.Errorf("%+v %v", p, err)
	}
	var away *Redirect
	if _, err := read("a.vn/ra", false); !errors.As(err, &away) || away.To.URL != "https://b.vn/x" || slices.Contains(n.opened, "https://b.vn/x") {
		t.Error(err, n.opened)
	}
	if p, err := read("a.vn/www", false); err != nil || p.Host != "www.a.vn" {
		t.Error(p, err)
	}
	for _, path := range []string{"evil", "www2"} {
		if _, err := read("a.vn/"+path, false); !errors.As(err, &away) {
			t.Error(path, err)
		}
	}
	if p, err := read("a.vn/ra", true); err != nil || p.Host != "b.vn" {
		t.Error(p, err)
	}
	if p, err := read("a.vn/txt", false); err != nil || p.Text != "chữ" {
		t.Error(p, err)
	}
	for path, want := range map[string]error{"nha": netgate.ErrLocal, "loop": ErrRefused, "403": ErrRefused, "js": ErrNothing, "mat": netgate.ErrNoSite} {
		if _, err := read("a.vn/"+path, true); !errors.Is(err, want) {
			t.Errorf("%s: %v", path, err)
		}
	}
}
