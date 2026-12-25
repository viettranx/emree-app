package web

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"localai/internal/netgate"
)

// ErrTooWide means that an entry would allow a whole country or a whole kind of websites.
var ErrTooWide = errors.New("this covers too many websites")

// Site is an entry of a list. Subdomains says that it also stands for all names below it.
type Site struct {
	Host       string `json:"host"`
	Subdomains bool   `json:"subdomains"`
}

// Group is a part of the list of allowed websites: government, reference, news or mine.
type Group struct {
	ID    string `json:"id"`
	Sites []Site `json:"sites"`
}

var shipped = []Group{
	{"government", []Site{{"gov.vn", true}}},
	{"reference", []Site{{"wikipedia.org", true}, {"nvidia.com", true}, {"microsoft.com", true}}},
	{"news", []Site{{"vnexpress.net", true}, {"tuoitre.vn", true}, {"thanhnien.vn", true}, {"vietnamnet.vn", true}}},
}

const mine = "mine"

// Verdict is what the lists say about a website.
type Verdict int

const (
	Unknown Verdict = iota
	Allowed
	Blocked
)

// SameSite is true for a name and exactly the same name with one "www." in front. No other name below it counts.
func SameSite(a, b string) bool { return a == b || a == "www."+b || b == "www."+a }

// Twin is the other name of the same website.
func Twin(host string) string {
	if bare, ok := strings.CutPrefix(host, "www."); ok {
		return bare
	}
	return "www." + host
}

func (s Site) covers(host string) bool {
	return SameSite(host, s.Host) || s.Subdomains && strings.HasSuffix(host, "."+s.Host)
}

type entry struct {
	Site
	state string
}

func (w *Web) entries(ctx context.Context) ([]entry, error) {
	rows, err := w.db.QueryContext(ctx, `SELECT host, subdomains, state FROM web_site ORDER BY added_at, host`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []entry
	for rows.Next() {
		var e entry
		if err := rows.Scan(&e.Host, &e.Subdomains, &e.state); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// Sites returns the allowed websites in groups, and the blocked ones.
func (w *Web) Sites(ctx context.Context) ([]Group, []Site, error) {
	list, err := w.entries(ctx)
	if err != nil {
		return nil, nil, err
	}
	own, blocked := Group{mine, []Site{}}, []Site{}
	for _, e := range list {
		switch e.state {
		case "allowed":
			own.Sites = append(own.Sites, e.Site)
		case "blocked":
			blocked = append(blocked, e.Site)
		}
	}
	var out []Group
	for _, g := range shipped {
		g.Sites = slices.DeleteFunc(slices.Clone(g.Sites), func(s Site) bool {
			return slices.ContainsFunc(list, func(e entry) bool { return SameSite(e.Host, s.Host) })
		})
		out = append(out, g)
	}
	return append(out, own), blocked, nil
}

// Judge looks a website up. A block wins over everything.
func (w *Web) Judge(ctx context.Context, host string) (Verdict, error) {
	allowed, blocked, err := w.Sites(ctx)
	if err != nil {
		return Blocked, err
	}
	return judge(allowed, blocked, host), nil
}

func judge(allowed []Group, blocked []Site, host string) Verdict {
	covers := func(s Site) bool { return s.covers(host) }
	if slices.ContainsFunc(blocked, covers) {
		return Blocked
	}
	if slices.ContainsFunc(allowed, func(g Group) bool { return slices.ContainsFunc(g.Sites, covers) }) {
		return Allowed
	}
	return Unknown
}

// Allow adds a website, given as a name or as a whole address.
func (w *Web) Allow(ctx context.Context, text string, subdomains bool) error {
	a, err := netgate.ParseAddress(text)
	if err != nil {
		return err
	}
	if subdomains && tooWide(a.Host) {
		return ErrTooWide
	}
	return w.put(ctx, Site{a.Host, subdomains}, "allowed")
}

// openNames stand in front of a country, and anybody can have a website below them: com.vn, co.uk. Those for authorities and schools are given
// out with care, so gov.vn and edu.vn are not among them.
var openNames = []string{"com", "net", "org", "co", "info", "biz", "name", "pro", "id", "io", "ai", "ne", "or", "web", "blog"}

func tooWide(host string) bool {
	first, country, _ := strings.Cut(host, ".")
	return len(country) == 2 && slices.Contains(openNames, first)
}

// Block adds a website that never opens.
func (w *Web) Block(ctx context.Context, text string, subdomains bool) error {
	a, err := netgate.ParseAddress(text)
	if err != nil {
		return err
	}
	return w.put(ctx, Site{a.Host, subdomains}, "blocked")
}

// put gives a website its entry. A website has only one, whichever of its two names it was given with.
func (w *Web) put(ctx context.Context, s Site, state string) error {
	tx, err := w.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `DELETE FROM web_site WHERE host = ?`, Twin(s.Host)); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO web_site (host, subdomains, state, added_at) VALUES (?, ?, ?, ?)
		ON CONFLICT (host) DO UPDATE SET subdomains = excluded.subdomains, state = excluded.state, added_at = excluded.added_at`, s.Host, s.Subdomains, state, time.Now().UnixMilli()); err != nil {
		return err
	}
	return tx.Commit()
}

// Remove takes a website off both lists: it will be asked about. One that comes with the app stays off until Reset.
func (w *Web) Remove(ctx context.Context, host string) error {
	host, err := netgate.Host(host)
	if err != nil {
		return err
	}
	for _, g := range shipped {
		for _, s := range g.Sites {
			if SameSite(s.Host, host) {
				return w.put(ctx, Site{Host: s.Host}, "removed")
			}
		}
	}
	_, err = w.db.ExecContext(ctx, `DELETE FROM web_site WHERE host IN (?, ?)`, host, Twin(host))
	return err
}

// Reset brings the allowed websites of the app back and forgets those of the person. What is blocked stays blocked.
func (w *Web) Reset(ctx context.Context) error {
	_, err := w.db.ExecContext(ctx, `DELETE FROM web_site WHERE state <> 'blocked'`)
	return err
}
