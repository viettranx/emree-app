package netgate

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"testing"
	"time"

	"golang.org/x/net/dns/dnsmessage"

	"localai/internal/storage"
)

func gate(t *testing.T, next http.RoundTripper) *Gate {
	t.Helper()
	st, err := storage.Open(t.Context(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	g := New(st.DB, func() bool { return false }, Known)
	g.open, g.connected = next, func() bool { return true }
	return g
}

func address(t *testing.T, text string) Address {
	t.Helper()
	a, err := ParseAddress(text)
	if err != nil {
		t.Fatal(text, err)
	}
	return a
}

func TestAddressesThatNeverOpen(t *testing.T) {
	for text, want := range map[string]error{
		"http://192.168.1.1": ErrLocal, "https://127.0.0.1/": ErrLocal, "https://[::1]/": ErrLocal, "https://[fd00::1]/": ErrLocal, "https://[fe80::1%25en0]/": ErrLocal,
		"https://[::ffff:10.0.0.1]/": ErrLocal, "https://100.64.0.1/": ErrLocal, "https://localhost/": ErrLocal, "https://localhost./": ErrLocal, "router": ErrLocal,
		"https://2130706433/": ErrLocal, "https://0x7f.1/": ErrLocal, "https://127.1/": ErrLocal, "https://nas.local/": ErrLocal, "https://a.internal/": ErrLocal,
		"https://8.8.8.8/": ErrRefused, "https://[2606:4700::1111]/": ErrRefused, "https://example.com:8443/": ErrRefused, "http://example.com:80/": ErrRefused,
		"https://an:bi@example.com/": ErrRefused, "https://an@example.com/": ErrRefused, "ftp://example.com/": ErrRefused, "file:///etc/passwd": ErrRefused, "javascript://example.com/": ErrRefused,
		"": ErrRefused, "https://": ErrRefused, "https://example.com/" + strings.Repeat("a", 2000): ErrRefused,
	} {
		if a, err := ParseAddress(text); !errors.Is(err, want) {
			t.Errorf("%s gave %+v, %v", text, a, err)
		}
	}
}

func TestOneFormOfAnAddress(t *testing.T) {
	for text, want := range map[string]string{
		"http://Example.COM": "https://example.com/", "example.com:443/a#b": "https://example.com/a", "https://example.com./": "https://example.com/",
		"https://bücher.example/": "https://xn--bcher-kva.example/", "https://vi.wikipedia.org/wiki/Hà_Nội": "https://vi.wikipedia.org/wiki/H%C3%A0_N%E1%BB%99i",
	} {
		if a := address(t, text); a.URL != want {
			t.Errorf("%s became %s", text, a.URL)
		}
	}
	if address(t, "https://a.vn/Hà/?x=1").Key != address(t, "http://A.vn/H%C3%A0?x=1").Key || address(t, "https://a.vn/b").Key == address(t, "https://a.vn/b?x=1").Key {
		t.Error("the keys do not compare addresses")
	}
}

func TestPublicAddresses(t *testing.T) {
	for text, want := range map[string]bool{
		"8.8.8.8": true, "2606:4700::1111": true, "64:ff9b::808:808": true, "::ffff:8.8.8.8": true,
		"64:ff9b::7f00:1": false, "10.1.2.3": false, "172.16.0.1": false, "192.168.0.1": false, "169.254.169.254": false, "100.100.1.1": false, "0.0.0.0": false, "224.0.0.1": false,
		"255.255.255.255": false, "198.18.0.1": false, "::": false, "::1": false, "fc00::1": false, "fe80::1": false, "ff02::1": false, "2002:7f00:1::": false, "2001:db8::1": false, "::7f00:1": false,
	} {
		if public(netip.MustParseAddr(text)) != want {
			t.Errorf("%s should be %v", text, want)
		}
	}
}

// names answers every question for a name with 127.0.0.1.
func names(t *testing.T) *net.Resolver {
	t.Helper()
	server, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { server.Close() })
	go func() {
		b := make([]byte, 1500)
		for {
			n, from, err := server.ReadFrom(b)
			if err != nil {
				return
			}
			var m dnsmessage.Message
			if m.Unpack(b[:n]) != nil {
				continue
			}
			m.Response, m.Additionals = true, nil
			if q := m.Questions[0]; q.Type == dnsmessage.TypeA {
				m.Answers = []dnsmessage.Resource{{Header: dnsmessage.ResourceHeader{Name: q.Name, Class: q.Class, TTL: 1}, Body: &dnsmessage.AResource{A: [4]byte{127, 0, 0, 1}}}}
			}
			if out, err := m.Pack(); err == nil {
				_, _ = server.WriteTo(out, from)
			}
		}
	}()
	return &net.Resolver{PreferGo: true, Dial: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "udp", server.LocalAddr().String())
	}}
}

func TestANameThatLeadsHomeIsNotDialled(t *testing.T) {
	proxy, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer proxy.Close()
	go func() {
		if c, err := proxy.Accept(); err == nil {
			c.Close()
			t.Error("the proxy of the environment was used")
		}
	}()
	t.Setenv("HTTPS_PROXY", "http://"+proxy.Addr().String())
	open := webTransport(names(t))
	if open.(*http.Transport).Proxy != nil {
		t.Error("a proxy hides the address that is dialled")
	}
	g := gate(t, open)
	if _, err := g.ReadPage(t.Context(), address(t, "https://rebind.example.com/")); !errors.Is(err, ErrLocal) {
		t.Errorf("gave %v", err)
	}
	if list, err := g.Ledger(t.Context(), 5); err != nil || len(list) != 1 || list[0].Status != "refused" || list[0].Purpose != WebRead {
		t.Errorf("%+v %v", list, err)
	}
}

func TestReadingAPage(t *testing.T) {
	var sent []*http.Request
	g := gate(t, fake(func(r *http.Request) *http.Response {
		sent = append(sent, r)
		res := &http.Response{StatusCode: 200, ContentLength: -1, Header: http.Header{"Content-Type": {"text/html; charset=utf-8"}, "Set-Cookie": {"id=1"}}, Body: io.NopCloser(strings.NewReader("<p>chào"))}
		switch r.URL.Path {
		case "/to":
			res.StatusCode, res.Header = 302, http.Header{"Location": {"http://192.168.1.1/admin"}}
		case "/zip":
			res.Header.Set("Content-Type", "application/zip")
		case "/large":
			res.Body = io.NopCloser(io.LimitReader(endless{}, pageBytes+10))
		case "/bare":
			res.Header.Del("Content-Type")
		}
		return res
	}))
	read := func(path string) (Page, error) {
		return g.ReadPage(t.Context(), address(t, "https://example.com"+path))
	}
	for range 2 {
		if p, err := read("/a"); err != nil || string(p.Body) != "<p>chào" || p.Type != "text/html" {
			t.Fatal(p, err)
		}
	}
	for _, r := range sent {
		if r.Header.Get("Cookie")+r.Header.Get("Referer")+r.Header.Get("Authorization") != "" || r.UserAgent() != userAgent || strings.Contains(strings.ToLower(userAgent), "emree") {
			t.Error("says too much:", r.Header)
		}
	}
	if p, err := read("/to"); err != nil || p.To != "http://192.168.1.1/admin" || len(sent) != 3 {
		t.Error("a redirect was followed or lost", p, err)
	}
	if p, err := read("/bare"); err != nil || p.Type != "text/html" {
		t.Error(p.Type, err)
	}
	if _, err := read("/zip"); !errors.Is(err, ErrNotText) {
		t.Error(err)
	}
	if _, err := read("/large"); !errors.Is(err, ErrTooLarge) {
		t.Error(err)
	}
	list, err := g.Ledger(t.Context(), 20)
	if err != nil || len(list) != len(sent) || list[len(list)-1].BytesOut != 2 {
		t.Errorf("%+v %v", list, err)
	}
	sent = nil
	g.offline = func() bool { return true }
	if _, err := read("/a"); !errors.Is(err, ErrOffline) {
		t.Error(err)
	}
	if _, err := g.Search(t.Context(), "GET", "https://html.duckduckgo.com/html/?q=a", nil, nil); !errors.Is(err, ErrOffline) || sent != nil {
		t.Error(err, sent)
	}
}

func TestSearchOnlyReachesTheServices(t *testing.T) {
	sent := 0
	g := gate(t, fake(func(*http.Request) *http.Response { sent++; return answer(302, "", "https://example.com/") }))
	if _, err := g.Search(t.Context(), "GET", "https://example.com/?q=a", nil, nil); !errors.Is(err, ErrRefused) || sent != 0 {
		t.Error(err)
	}
	if r, err := g.Search(t.Context(), "GET", "https://html.duckduckgo.com/html/?q=a", nil, nil); err != nil || r.Status != 302 || sent != 1 {
		t.Error("a redirect was followed", r.Status, err, sent)
	}
	for _, p := range []Purpose{WebSearch, WebRead} {
		if _, _, _, err := g.Get(t.Context(), p, "https://html.duckduckgo.com/", nil); !errors.Is(err, ErrRefused) || sent != 1 {
			t.Error("the call that follows redirects took", p)
		}
	}
}

func TestWait(t *testing.T) {
	if waitOf("90") != 90*time.Second || waitOf("") != 0 || waitOf("soon") != 0 || waitOf("-5") != 0 || waitOf("99999999999") > 24*time.Hour {
		t.Error("seconds are not read")
	}
	if w := waitOf(time.Now().Add(2 * time.Minute).UTC().Format(http.TimeFormat)); w < 110*time.Second || w > 2*time.Minute {
		t.Error("a moment is not read", w)
	}
}

type endless struct{}

func (endless) Read(b []byte) (int, error) { return len(b), nil }
