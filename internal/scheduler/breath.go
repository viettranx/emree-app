package scheduler

import (
	"context"
	"sync"
	"time"
)

// mostRest is the longest rest after one piece of work.
const mostRest = 20 * time.Second

// Breath lets the computer cool down between the pieces of long work: it rests half as long as it worked. Nothing rests after the last piece, because the rest is taken before the next one.
type Breath struct {
	On func() bool // asked each time, so that a change counts at once

	mu    sync.Mutex
	until time.Time
}

// Worked notes how long a piece of work took.
func (b *Breath) Worked(took time.Duration) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.until = time.Now().Add(min(took/2, mostRest))
}

// Wait returns when the rest is over, or when ctx ends.
func (b *Breath) Wait(ctx context.Context) error {
	b.mu.Lock()
	left := time.Until(b.until)
	b.mu.Unlock()
	if left <= 0 || !b.On() {
		return ctx.Err()
	}
	select {
	case <-time.After(left):
		return nil
	case <-ctx.Done():
		return context.Cause(ctx)
	}
}
