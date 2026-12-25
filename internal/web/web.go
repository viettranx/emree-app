// Package web searches the web and reads pages for an assistant. It keeps the lists of websites that the person allowed or blocked and the keys
// of the search services. Whether a conversation may go online at all is decided by who calls it.
package web

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"localai/internal/netgate"
)

var (
	// ErrBusy means that every source of results is over its limit, blocks us or does not work now.
	ErrBusy = errors.New("no search service answers now")
	// ErrNoKey means that the chosen search service only works with a key of the person.
	ErrNoKey = errors.New("this search service needs a key")
	// ErrRefused means that the website does not let us read the page.
	ErrRefused = errors.New("the website refused")
	// ErrNothing means that there is no text on the page that can be read.
	ErrNothing = errors.New("there is no text on the page")
)

// Gate is the door to the internet: *netgate.Gate, or a stand-in in tests.
type Gate interface {
	Offline() bool
	Search(ctx context.Context, method, address string, headers map[string]string, body []byte) (netgate.Reply, error)
	ReadPage(ctx context.Context, a netgate.Address) (netgate.Page, error)
}

// Web is safe for use from several goroutines.
type Web struct {
	db     *sql.DB
	gate   Gate
	source func() string
	keys   Keys
	rest   rest
}

// New returns the web behind a gate. source names the search service the person chose, or "auto". service is the name of the app in the system's keychain.
func New(db *sql.DB, gate Gate, source func() string, service string) *Web {
	return &Web{db: db, gate: gate, source: source, keys: Keys{service}, rest: rest{now: time.Now, until: map[turn]time.Time{}}}
}

// Offline says whether the person switched all connections off.
func (w *Web) Offline() bool { return w.gate.Offline() }

// Keys returns the keys of the person.
func (w *Web) Keys() Keys { return w.keys }
