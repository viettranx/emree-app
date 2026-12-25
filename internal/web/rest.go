package web

import (
	"sync"
	"time"
)

const (
	usualRest   = time.Minute // when a service does not say how long
	longestRest = 10 * time.Minute
)

// turn is one service with the key it is asked with. Another key has a limit of its own.
type turn struct{ id, key string }

// held is the error of a service that is over its limit or blocks us. It is left alone for a while.
type held struct{ wait time.Duration }

func (h *held) Error() string { return "this search service wants to be left alone" }
func (h *held) Unwrap() error { return errStep }

// rest remembers which services are left alone, until the app closes.
type rest struct {
	now   func() time.Time
	mu    sync.Mutex
	until map[turn]time.Time
}

func (r *rest) begin(t turn, wait time.Duration) {
	if wait <= 0 {
		wait = usualRest
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.until[t] = r.now().Add(min(wait, longestRest))
}

func (r *rest) has(t turn) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.now().Before(r.until[t])
}
