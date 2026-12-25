package web

import (
	"errors"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/zalando/go-keyring"
)

var (
	// ErrBadKey means that this text cannot be a key.
	ErrBadKey = errors.New("this is not a key")
	// ErrKeychain means that the keychain of the system did not take or give up a key.
	ErrKeychain = errors.New("the keychain of the system refused")
)

// Keys are the keys of the person for search services. They live in the keychain of the system and never in the database, a log or an answer to the page.
type Keys struct{ service string }

var withKey = []string{Tavily, Exa, Brave}

func account(source string) string { return "web." + source }

// Set stores a key.
func (k Keys) Set(source, key string) error {
	key = strings.TrimSpace(key)
	// It goes into a header, so nothing in it may end that header.
	odd := func(r rune) bool { return r <= ' ' || r > '~' }
	if !slices.Contains(withKey, source) || key == "" || len(key) > 500 || strings.ContainsFunc(key, odd) {
		return ErrBadKey
	}
	if keyring.Set(k.service, account(source), key) != nil {
		return ErrKeychain // without the reason, which could repeat the key
	}
	return nil
}

// Remove forgets a key. It is fine when there is none.
func (k Keys) Remove(source string) error {
	if !slices.Contains(withKey, source) {
		return ErrBadKey
	}
	if err := keyring.Delete(k.service, account(source)); err != nil && !errors.Is(err, keyring.ErrNotFound) {
		return ErrKeychain
	}
	return nil
}

// RemoveAll forgets every key. A computer without a keychain has none to forget.
func (k Keys) RemoveAll() error {
	for _, s := range withKey {
		if k.within(unlockTime, s) != "" {
			if err := k.Remove(s); err != nil {
				return err
			}
		}
	}
	return nil
}

// Has says whether there is a key.
func (k Keys) Has(source string) bool { return k.get(source) != "" }

func (k Keys) get(source string) string { return k.within(answerTime, source) }

const (
	answerTime = 3 * time.Second
	unlockTime = 30 * time.Second // the person may have to type a password
	silentTime = time.Minute
)

var (
	// silent is until when, in Unix nanoseconds, the keychain is not asked, because it did not answer.
	silent atomic.Int64
	fetch  = keyring.Get
)

// within gives nothing when the keychain does not answer in time. On Linux a broken one leaves each question open for minutes.
func (k Keys) within(wait time.Duration, source string) string {
	if !slices.Contains(withKey, source) || time.Now().UnixNano() < silent.Load() {
		return ""
	}
	got := make(chan string, 1)
	go func() {
		key, err := fetch(k.service, account(source))
		if err != nil {
			key = ""
		}
		got <- key
	}()
	select {
	case key := <-got:
		return key
	case <-time.After(wait):
		silent.Store(time.Now().Add(silentTime).UnixNano())
		return ""
	}
}
