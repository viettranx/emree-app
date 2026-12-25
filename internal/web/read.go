package web

import (
	"context"
	"errors"
	"strings"
	"time"

	"localai/internal/netgate"
	"localai/internal/parsers"
)

const (
	pageTime  = 20 * time.Second
	parseTime = 20 * time.Second
	maxHops   = 5
	pageText  = 256 << 10 // bytes of text; who reads it for a model cuts further
)

// Page is what can be read of a web page.
type Page struct {
	netgate.Address
	Title, Text string
	Links       []Link
	Cut         bool
}

// Link leads from a page to another one.
type Link struct {
	Text string
	netgate.Address
}

// Redirect is the error for a page that leads to a website which may not be opened without asking.
type Redirect struct{ To netgate.Address }

func (r *Redirect) Error() string { return "the page leads to another website" }

// Read opens an address. may is asked about the website behind every redirect. Reading takes place in the worker, apart from the app.
func (w *Web) Read(ctx context.Context, worker *parsers.Worker, a netgate.Address, may func(host string) bool) (Page, error) {
	got, a, err := w.fetch(ctx, a, may)
	if err != nil {
		return Page{}, err
	}
	p := Page{Address: a}
	reader := *worker
	reader.NoScan = true // reading pictures takes minutes
	reader.Limits.HTML, reader.Limits.Text, reader.Limits.Time = pageText, 5<<20, parseTime
	switch got.Type {
	case "text/html":
		var page parsers.WebPage
		if page, err = reader.WebPage(ctx, got.Body, a.URL); err == nil {
			p.Title, p.Text, p.Cut = page.Title, page.Text, page.Cut
			for _, l := range page.Links {
				if to, err := netgate.ParseAddress(l.URL); err == nil {
					p.Links = append(p.Links, Link{l.Text, to})
				}
			}
		}
	case "application/pdf":
		p.Text, err = reader.Plain(ctx, parsers.PDF, got.Body)
	default:
		p.Text, err = reader.Plain(ctx, parsers.TXT, got.Body)
	}
	switch {
	case ctx.Err() != nil:
		return Page{}, ctx.Err()
	case errors.Is(err, &parsers.Error{Code: parsers.CodeTime}):
		return Page{}, netgate.ErrTimeout
	case errors.Is(err, &parsers.Error{Code: parsers.CodeBlocks}), errors.Is(err, &parsers.Error{Code: parsers.CodeMemory}):
		return Page{}, netgate.ErrTooLarge
	case err != nil || strings.TrimSpace(p.Text) == "":
		return Page{}, ErrNothing
	}
	return p, nil
}

func (w *Web) fetch(ctx context.Context, a netgate.Address, may func(string) bool) (netgate.Page, netgate.Address, error) {
	ctx, cancel := context.WithTimeout(ctx, pageTime)
	defer cancel()
	first := a.Host // each hop is compared with the website that was allowed, so that names cannot grow hop by hop
	for range maxHops {
		got, err := w.gate.ReadPage(ctx, a)
		if err != nil {
			return got, a, err
		}
		if got.To != "" {
			to, err := netgate.ParseAddress(got.To)
			if err != nil {
				return got, a, err
			}
			if !SameSite(to.Host, first) && !may(to.Host) {
				return got, a, &Redirect{to}
			}
			a = to
			continue
		}
		switch {
		case got.Status == 404 || got.Status == 410:
			return got, a, netgate.ErrNoSite
		case got.Status < 200 || got.Status > 299:
			return got, a, ErrRefused
		}
		return got, a, nil
	}
	return netgate.Page{}, a, ErrRefused
}
