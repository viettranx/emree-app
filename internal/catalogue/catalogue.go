package catalogue

import (
	"context"
	"crypto/ed25519"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"sync"
	"time"

	bundled "localai/catalogue"
	"localai/internal/netgate"
)

const maxSignature = 200

var (
	// ErrOlder means the list has a lower serial number than one that was accepted before.
	ErrOlder = errors.New("the catalogue is older than the one in use")
	// ErrNoSource means no address for new lists is known.
	ErrNoSource = errors.New("there is no address for the catalogue")
	// ErrNotAllowed means the person switched off the automatic check.
	ErrNotAllowed = errors.New("the automatic check is off")
	// ErrFetch means the list could not be read from its source.
	ErrFetch = errors.New("the catalogue could not be fetched")
)

// Net is the way to the internet. The network gate is the only real one. The caller closes the body.
type Net interface {
	Get(ctx context.Context, purpose netgate.Purpose, url string, headers map[string]string) (status int, header map[string][]string, body io.ReadCloser, err error)
}

// Trigger is a reason to look for a new list. There are no others, so that the app never goes online by itself.
type Trigger int

const (
	// WithUpdateCheck goes along with the check for a new app version.
	WithUpdateCheck Trigger = iota + 1
	// ByPerson means the person pressed the button or opened the models screen.
	ByPerson
)

// Options is what the catalogue needs from the rest of the app.
type Options struct {
	DB         *sql.DB
	Net        Net
	Keys       []ed25519.PublicKey // see Keys
	AppVersion string
	Source     string      // address of the list; the signature is at the same address plus ".sig". Empty: none yet
	AutoCheck  func() bool // whether the person allows the automatic check
}

// Catalogue holds the list in use. It is safe for use from several goroutines.
type Catalogue struct {
	o      Options
	accept sync.Mutex // one new list at a time
	mu     sync.RWMutex
	list   *List
}

// Open starts with the newest list that can be trusted: the one accepted last, or the one built into the app.
func Open(ctx context.Context, o Options) (*Catalogue, error) {
	// Trusted because it is part of the program. The version is not asked, so that a development build has a list too.
	l, err := Parse(bundled.List, "999999.0.0")
	if err != nil {
		return nil, fmt.Errorf("built-in catalogue: %w", err)
	}
	c := &Catalogue{o: o, list: l}
	var data, sig []byte
	err = o.DB.QueryRowContext(ctx, `SELECT list, signature FROM catalogue_state`).Scan(&data, &sig)
	if errors.Is(err, sql.ErrNoRows) {
		return c, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read the catalogue: %w", err)
	}
	// Checked again, because the database is an ordinary file and the keys may have changed with the app.
	if Verify(o.Keys, data, sig) == nil {
		if stored, err := Parse(data, o.AppVersion); err == nil && stored.Serial > l.Serial {
			c.list = stored
		}
	}
	return c, nil
}

// List returns the list in use. It must not be changed.
func (c *Catalogue) List() *List {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.list
}

// Refresh looks for a newer list. It reports whether the list in use changed. After an error the old one stays.
func (c *Catalogue) Refresh(ctx context.Context, why Trigger) (bool, error) {
	switch {
	case why != WithUpdateCheck && why != ByPerson:
		return false, errors.New("unknown trigger")
	case why == WithUpdateCheck && !c.o.AutoCheck():
		return false, ErrNotAllowed
	case len(c.o.Keys) == 0: // the answer could not be trusted, so nothing is asked
		return false, ErrNoKeys
	case c.o.Source == "":
		return false, ErrNoSource
	}
	ctx, stop := context.WithTimeout(ctx, time.Minute)
	defer stop()
	sig, err := c.fetch(ctx, c.o.Source+".sig", maxSignature)
	if err != nil {
		return false, err
	}
	data, err := c.fetch(ctx, c.o.Source, MaxSize)
	if err != nil {
		return false, err
	}
	return c.take(ctx, data, sig)
}

func (c *Catalogue) fetch(ctx context.Context, url string, limit int64) ([]byte, error) {
	status, _, body, err := c.o.Net.Get(ctx, netgate.Catalogue, url, nil)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrFetch, err)
	}
	defer body.Close()
	if status != 200 {
		return nil, fmt.Errorf("%w: status %d", ErrFetch, status)
	}
	return read(body, limit)
}

// Import takes a list and its signature from files, for example on a USB stick. The same rules apply as for a fetched one.
func (c *Catalogue) Import(ctx context.Context, list, signature io.Reader) (bool, error) {
	data, err := read(list, MaxSize)
	if err != nil {
		return false, err
	}
	sig, err := read(signature, maxSignature)
	if err != nil {
		return false, err
	}
	return c.take(ctx, data, sig)
}

func read(r io.Reader, limit int64) ([]byte, error) {
	b, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrFetch, err)
	}
	if int64(len(b)) > limit {
		return nil, invalid("too large")
	}
	return b, nil
}

func (c *Catalogue) take(ctx context.Context, data, sig []byte) (bool, error) {
	// The signature comes first: bytes nobody vouches for are not even parsed.
	if err := Verify(c.o.Keys, data, sig); err != nil {
		return false, err
	}
	l, err := Parse(data, c.o.AppVersion)
	if err != nil {
		return false, err
	}
	c.accept.Lock()
	defer c.accept.Unlock()
	var stored int64 // counts even when its list can no longer be read
	if err := c.o.DB.QueryRowContext(ctx, `SELECT coalesce(max(serial), 0) FROM catalogue_state`).Scan(&stored); err != nil {
		return false, fmt.Errorf("read the catalogue: %w", err)
	}
	now := c.List().Serial
	if l.Serial < max(now, stored) {
		return false, ErrOlder
	}
	if l.Serial == now {
		return false, nil
	}
	if _, err := c.o.DB.ExecContext(ctx, `INSERT INTO catalogue_state (id, serial, list, signature, accepted_at) VALUES (1, ?, ?, ?, ?)
		ON CONFLICT (id) DO UPDATE SET serial = excluded.serial, list = excluded.list, signature = excluded.signature, accepted_at = excluded.accepted_at`,
		l.Serial, data, sig, time.Now().Unix()); err != nil {
		return false, fmt.Errorf("store the catalogue: %w", err)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.list = l
	return true, nil
}
