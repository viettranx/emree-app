// Package netgate is the only door to the internet. Every request names its purpose, goes to a known host and is written down.
package netgate

import (
	"context"
	"database/sql"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Purpose says why the app goes online. The person sees it on the network screen.
type Purpose string

const (
	Update      Purpose = "app_update"
	Catalogue   Purpose = "catalogue"
	Model       Purpose = "model_download"
	ModelSearch Purpose = "model_search"
	Tool        Purpose = "tool_download"
	WebSearch   Purpose = "web_search"
	WebRead     Purpose = "web_read" // any public website: who asks has to know that the person allowed it
)

var (
	ErrOffline = errors.New("offline mode is on")
	ErrRefused = errors.New("this address is not allowed")
)

// Hosts lists the hosts each purpose may reach. A name that starts with a dot stands for all names below it.
type Hosts map[Purpose][]string

// Known holds the hosts of the model store and of the programs the app can fetch, including the ones the downloads are redirected to.
// Some models bring an engine of their own, whose parts come from GitHub, the Python package index and PyTorch.
var Known = Hosts{
	Update:      {"github.com", "release-assets.githubusercontent.com", "objects.githubusercontent.com"},
	Model:       {"huggingface.co", ".huggingface.co", ".hf.co", "github.com", "release-assets.githubusercontent.com", "objects.githubusercontent.com", "files.pythonhosted.org", "codeload.github.com", "download.pytorch.org"},
	ModelSearch: {"huggingface.co"},
	Tool:        {"github.com", "release-assets.githubusercontent.com", "objects.githubusercontent.com", "download.visualstudio.microsoft.com"},
	WebSearch:   {"api.tavily.com", "mcp.exa.ai", "api.exa.ai", "api.search.brave.com", "html.duckduckgo.com"},
}

// Gate makes outbound requests.
type Gate struct {
	db      *sql.DB
	offline func() bool
	hosts   Hosts
	next    http.RoundTripper
	// For searching and reading the web.
	open      http.RoundTripper
	connected func() bool
}

// New returns a gate. offline is asked before every request.
func New(db *sql.DB, offline func() bool, hosts Hosts) *Gate {
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.ResponseHeaderTimeout = 30 * time.Second
	return &Gate{db: db, offline: offline, hosts: hosts, next: t, open: webTransport(nil), connected: connected}
}

// Do sends a request. Each redirect passes the same checks as the first address. The caller closes the body.
// Searching and reading the web have their own calls, because there a redirect needs the permission of the person.
func (g *Gate) Do(purpose Purpose, req *http.Request) (*http.Response, error) {
	if purpose == WebSearch || purpose == WebRead {
		return nil, ErrRefused
	}
	c := http.Client{Transport: trip{g, purpose}, CheckRedirect: func(_ *http.Request, via []*http.Request) error {
		if len(via) >= 5 {
			return ErrRefused
		}
		return nil
	}}
	return c.Do(req)
}

// Get fetches an address. The caller closes the body.
func (g *Gate) Get(ctx context.Context, purpose Purpose, url string, headers map[string]string) (int, map[string][]string, io.ReadCloser, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return 0, nil, nil, err
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	res, err := g.Do(purpose, req)
	if err != nil {
		return 0, nil, nil, err
	}
	return res.StatusCode, res.Header, res.Body, nil
}

type trip struct {
	g       *Gate
	purpose Purpose
}

func (t trip) RoundTrip(req *http.Request) (*http.Response, error) {
	host := strings.ToLower(req.URL.Hostname())
	refuse := func(status string, err error) (*http.Response, error) {
		if req.Body != nil {
			_ = req.Body.Close()
		}
		_, dbErr := t.g.record(req.Context(), t.purpose, ledgerHost(host), 0, status)
		return nil, errors.Join(err, dbErr)
	}
	if t.g.offline() {
		return refuse("offline", ErrOffline)
	}
	next := t.g.next
	if t.purpose == WebSearch || t.purpose == WebRead {
		next = t.g.open
		if err := check(req.URL); err != nil {
			return refuse("refused", err)
		}
	}
	if req.URL.Scheme != "https" || (req.URL.Port() != "" && req.URL.Port() != "443") || t.purpose != WebRead && !t.g.hosts.allow(t.purpose, host) {
		return refuse("refused", ErrRefused)
	}
	// Written before sending: a request that cannot be shown to the person is not made.
	id, err := t.g.record(req.Context(), t.purpose, host, sentBytes(t.purpose, req), "sent")
	if err != nil {
		if req.Body != nil {
			_ = req.Body.Close()
		}
		return nil, err
	}
	res, err := next.RoundTrip(req)
	if err != nil {
		status := "failed"
		if errors.Is(err, ErrLocal) {
			status = "refused"
		}
		t.g.finish(id, 0, status)
		return nil, err
	}
	res.Body = &counted{ReadCloser: res.Body, done: func(n int64) { t.g.finish(id, n, strconv.Itoa(res.StatusCode)) }}
	return res, nil
}

func (h Hosts) allow(p Purpose, host string) bool {
	for _, a := range h[p] {
		if host == a || (a[0] == '.' && strings.HasSuffix(host, a)) {
			return true
		}
	}
	return false
}

func (g *Gate) record(ctx context.Context, p Purpose, host string, out int64, status string) (int64, error) {
	res, err := g.db.ExecContext(context.WithoutCancel(ctx), `INSERT INTO net_ledger (at, purpose, host, bytes_out, status) VALUES (?, ?, ?, ?, ?)`, time.Now().Unix(), p, host, out, status)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// finish adds the result. The request itself is already in the ledger, so a failure here hides nothing.
func (g *Gate) finish(id, in int64, status string) {
	_, _ = g.db.Exec(`UPDATE net_ledger SET bytes_in = ?, status = ? WHERE id = ?`, in, status, id)
}

type counted struct {
	io.ReadCloser
	n    int64
	once sync.Once
	done func(int64)
}

func (c *counted) Read(p []byte) (int, error) {
	n, err := c.ReadCloser.Read(p)
	c.n += int64(n)
	return n, err
}

func (c *counted) Close() error {
	err := c.ReadCloser.Close()
	c.once.Do(func() { c.done(c.n) })
	return err
}

// Entry is one line of the network screen.
type Entry struct {
	At       time.Time `json:"at"`
	Purpose  Purpose   `json:"purpose"`
	Host     string    `json:"host"`
	BytesOut int64     `json:"bytes_out"`
	BytesIn  int64     `json:"bytes_in"`
	Status   string    `json:"status"`
}

// Ledger returns the newest requests first.
func (g *Gate) Ledger(ctx context.Context, limit int) ([]Entry, error) {
	rows, err := g.db.QueryContext(ctx, `SELECT at, purpose, host, bytes_out, bytes_in, status FROM net_ledger ORDER BY id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Entry{}
	for rows.Next() {
		var e Entry
		var at int64
		if err := rows.Scan(&at, &e.Purpose, &e.Host, &e.BytesOut, &e.BytesIn, &e.Status); err != nil {
			return nil, err
		}
		e.At = time.Unix(at, 0)
		out = append(out, e)
	}
	return out, rows.Err()
}
