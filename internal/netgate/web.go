package netgate

import (
	"bytes"
	"context"
	"errors"
	"io"
	"mime"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const (
	pageBytes   = 5 << 20
	searchBytes = 2 << 20
	// The same words for everybody, without the name of the app or of the person.
	userAgent = "Mozilla/5.0 (compatible)"
)

var (
	ErrLocal     = errors.New("this address is not on the public internet")
	ErrNoNetwork = errors.New("the computer has no network")
	ErrNoSite    = errors.New("there is no such website")
	ErrNoAnswer  = errors.New("the website did not answer")
	ErrTimeout   = errors.New("the website took too long")
	ErrTooLarge  = errors.New("the page is too large")
	ErrNotText   = errors.New("this is not a page to read")
)

// Page is one answer of a website. A redirect is only reported in To: whether to follow it is decided by who knows the permissions.
type Page struct {
	Status int
	Type   string // text/html, text/plain or application/pdf
	Body   []byte
	To     string
}

// webTransport makes the connections for searching and reading. It never uses a proxy, which would hide what is really dialled.
func webTransport(resolver *net.Resolver) http.RoundTripper {
	d := &net.Dialer{Timeout: 10 * time.Second, Resolver: resolver, Control: func(_, address string, _ syscall.RawConn) error {
		// This is the address the connection goes to, after all names were looked up.
		at, err := netip.ParseAddrPort(address)
		if err != nil || at.Port() != 443 || !public(at.Addr()) {
			return ErrLocal
		}
		return nil
	}}
	return &http.Transport{DialContext: d.DialContext, ForceAttemptHTTP2: true, DisableKeepAlives: true,
		TLSHandshakeTimeout: 10 * time.Second, MaxResponseHeaderBytes: 256 << 10}
}

// Offline says whether the person switched all connections off.
func (g *Gate) Offline() bool { return g.offline() }

// ReadPage gets one page, without following redirects. Nothing but the address is sent.
func (g *Gate) ReadPage(ctx context.Context, a Address) (Page, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, a.URL, nil)
	if err != nil {
		return Page{}, ErrRefused
	}
	req.Header.Set("Accept", "text/html,application/xhtml+xml,text/plain,application/pdf;q=0.8")
	res, err := g.web(WebRead, req)
	if err != nil {
		return Page{}, err
	}
	defer res.Body.Close()
	p := Page{Status: res.StatusCode}
	if to := res.Header.Get("Location"); to != "" && p.Status >= 300 && p.Status < 400 {
		u, err := req.URL.Parse(to)
		if err != nil {
			return p, ErrRefused
		}
		p.To = u.String()
		return p, nil
	}
	if p.Status < 200 || p.Status > 299 {
		return p, nil
	}
	if res.ContentLength > pageBytes {
		return p, ErrTooLarge
	}
	named := res.Header.Get("Content-Type")
	if p.Type = pageType(named); named != "" && p.Type == "" {
		return p, ErrNotText
	}
	if p.Body, err = upTo(res.Body, pageBytes); err != nil {
		return p, g.why(ctx, err)
	}
	if p.Type == "" {
		if p.Type = pageType(http.DetectContentType(p.Body)); p.Type == "" {
			return p, ErrNotText
		}
	}
	return p, nil
}

func pageType(header string) string {
	switch t, _, _ := mime.ParseMediaType(header); t {
	case "text/html", "application/xhtml+xml":
		return "text/html"
	case "text/plain", "text/markdown":
		return "text/plain"
	case "application/pdf":
		return t
	}
	return ""
}

// Reply is what a search service said. Wait is how long it wants to be left alone; 0 when it did not say.
type Reply struct {
	Status int
	Body   []byte
	Wait   time.Duration
}

// Search asks one of the known search services. A redirect is an answer like any other: it is not followed.
func (g *Gate) Search(ctx context.Context, method, address string, headers map[string]string, body []byte) (Reply, error) {
	req, err := http.NewRequestWithContext(ctx, method, address, bytes.NewReader(body))
	if err != nil {
		return Reply{}, ErrRefused
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	res, err := g.web(WebSearch, req)
	if err != nil {
		return Reply{}, err
	}
	defer res.Body.Close()
	out, err := upTo(res.Body, searchBytes)
	if err != nil {
		return Reply{}, g.why(ctx, err)
	}
	return Reply{res.StatusCode, out, waitOf(res.Header.Get("Retry-After"))}, nil
}

// waitOf reads seconds or a moment.
func waitOf(header string) time.Duration {
	if n, err := strconv.Atoi(header); err == nil {
		return time.Duration(min(max(n, 0), 86400)) * time.Second
	}
	if at, err := http.ParseTime(header); err == nil {
		return max(time.Until(at), 0)
	}
	return 0
}

// web sends one request past http.Client, which would follow redirects, tell where it came from and keep cookies.
func (g *Gate) web(p Purpose, req *http.Request) (*http.Response, error) {
	req.Header.Set("User-Agent", userAgent)
	res, err := trip{g, p}.RoundTrip(req)
	if err != nil {
		return nil, g.why(req.Context(), err)
	}
	return res, nil
}

func upTo(r io.Reader, most int64) ([]byte, error) {
	b, err := io.ReadAll(io.LimitReader(r, most+1)) // counts what comes out of a compressed answer
	if err == nil && int64(len(b)) > most {
		err = ErrTooLarge
	}
	return b, err
}

// why turns the errors of the network into the few that the person can do something about.
func (g *Gate) why(ctx context.Context, err error) error {
	for _, known := range []error{ErrOffline, ErrRefused, ErrLocal, ErrTooLarge} {
		if errors.Is(err, known) {
			return known
		}
	}
	if errors.Is(ctx.Err(), context.Canceled) {
		return ctx.Err()
	}
	if !g.connected() {
		return ErrNoNetwork
	}
	var slow net.Error
	if errors.Is(err, context.DeadlineExceeded) || errors.As(err, &slow) && slow.Timeout() {
		return ErrTimeout
	}
	var name *net.DNSError
	if errors.As(err, &name) && name.IsNotFound {
		return ErrNoSite
	}
	return ErrNoAnswer
}

// connected asks the system for a way to the internet. Opening such a connection sends nothing.
func connected() bool {
	for network, to := range map[string]string{"udp4": "192.0.2.1:9", "udp6": "[2001:db8::1]:9"} {
		if c, err := net.Dial(network, to); err == nil {
			_ = c.Close()
			return true
		}
	}
	return false
}

// sentBytes counts the address too: in a search by address, the words are in it.
func sentBytes(p Purpose, req *http.Request) int64 {
	n := max(req.ContentLength, 0)
	if p == WebSearch || p == WebRead {
		n += int64(len(req.URL.RequestURI()))
	}
	return n
}

func ledgerHost(host string) string {
	return strings.ToValidUTF8(host[:min(len(host), 253)], "")
}
