package scheduler

import (
	"context"
	"errors"
	"testing"
)

func TestOneAtATime(t *testing.T) {
	s := NewSlot()
	release, err := s.Take(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	why := errors.New("given up")
	ctx, stop := context.WithCancelCause(t.Context())
	got := make(chan error)
	go func() { _, err := s.Take(ctx); got <- err }()
	stop(why)
	if err := <-got; !errors.Is(err, why) {
		t.Fatal(err)
	}
	release()
	release() // a second call must not free somebody else's turn
	again, err := s.Take(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	release()
	if len(s.free) != 1 {
		t.Fatal("the slot was freed for its new holder")
	}
	again()
}
