// Package scheduler keeps heavy work apart, so that the computer never does two such things at once.
package scheduler

import (
	"context"
	"sync"
)

// Slot lets one heavy task run at a time. Everything that loads a model in the background should share the same one.
type Slot struct{ free chan struct{} }

// NewSlot returns a free slot.
func NewSlot() *Slot { return &Slot{make(chan struct{}, 1)} }

// Take waits for the slot, in the order of asking, and keeps it until release is called.
func (s *Slot) Take(ctx context.Context) (release func(), err error) {
	if ctx.Err() != nil {
		return nil, context.Cause(ctx)
	}
	select {
	case s.free <- struct{}{}:
		return sync.OnceFunc(func() { <-s.free }), nil
	case <-ctx.Done():
		return nil, context.Cause(ctx)
	}
}

// Busy says whether a task has the slot now.
func (s *Slot) Busy() bool { return len(s.free) > 0 }
