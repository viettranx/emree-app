package scheduler

import (
	"context"
	"testing"
	"testing/synctest"
	"time"
)

func TestRestsHalfAsLongAsItWorked(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		on := true
		b := &Breath{On: func() bool { return on }}
		rest := func(worked time.Duration) time.Duration {
			b.Worked(worked)
			at := time.Now()
			if err := b.Wait(t.Context()); err != nil {
				t.Fatal(err)
			}
			return time.Since(at)
		}
		for worked, want := range map[time.Duration]time.Duration{0: 0, 10 * time.Second: 5 * time.Second, time.Hour: mostRest} {
			if got := rest(worked); got != want {
				t.Error(worked, got)
			}
		}
		on = false
		if got := rest(time.Minute); got != 0 {
			t.Error("rests although it is off", got)
		}
		on = true
		b.Worked(time.Minute)
		ctx, stop := context.WithCancel(t.Context())
		stop()
		if b.Wait(ctx) == nil {
			t.Error("the end was not noticed")
		}
	})
}
