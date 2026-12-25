package llm_test

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"localai/internal/llm"
)

// lone is a source with room for one model at a time, like the engine.
type lone struct {
	seat  chan string // holds the name of the loaded model while somebody uses it
	asked atomic.Int32
	next  chan bool // an answer of the long work is ready
}

type loaded struct {
	*lone
	name string
}

func (l *lone) Use(ctx context.Context, role llm.Role) (llm.Model, func(), error) {
	name := string(role)
	select {
	case l.seat <- name:
		return loaded{l, name}, func() { <-l.seat }, nil
	case <-ctx.Done():
		return nil, nil, context.Cause(ctx)
	}
}
func (m loaded) ID() string                                    { return m.name }
func (loaded) Window() int                                     { return 100 }
func (loaded) Count(context.Context, llm.Request) (int, error) { return 1, nil }
func (m loaded) Generate(ctx context.Context, _ llm.Request, _ func(llm.Piece)) (llm.Answer, error) {
	if m.name == "chat" {
		return llm.Answer{Text: "for the person"}, nil
	}
	m.asked.Add(1)
	select {
	case <-m.next:
		return llm.Answer{Text: "done"}, nil
	case <-ctx.Done():
		return llm.Answer{}, context.Cause(ctx)
	}
}

func TestLongWorkMakesWay(t *testing.T) {
	ctx, end := context.WithTimeout(t.Context(), 5*time.Second)
	defer end()
	s := &lone{seat: make(chan string, 1), next: make(chan bool)}
	b := &llm.Behind{Chosen: func(_ context.Context, r llm.Role) string { return string(r) }, Yield: func() bool { return true }, Hold: func() time.Duration { return 20 * time.Millisecond }}
	work, release, err := b.After(s).Use(ctx, llm.Translate)
	if err != nil {
		t.Fatal(err)
	}
	got := make(chan string)
	go func() {
		a, err := work.Generate(ctx, llm.Request{}, nil)
		got <- a.Text
		if err != nil {
			t.Error(err)
		}
	}()
	for s.asked.Load() == 0 {
		time.Sleep(time.Millisecond)
	}
	// The work is in the middle of an answer, and between two answers.
	for range 2 {
		m, done, err := b.First(s).Use(ctx, llm.Chat)
		if err != nil {
			t.Fatal(err)
		}
		if a, err := m.Generate(ctx, llm.Request{}, nil); err != nil || a.Text != "for the person" {
			t.Fatal(a, err)
		}
		done()
	}
	s.next <- true
	if a := <-got; a != "done" || s.asked.Load() < 2 {
		t.Error(a, s.asked.Load())
	}
	release()
	if len(s.seat) != 0 {
		t.Error("a model is still held")
	}
	if _, err := work.Generate(ctx, llm.Request{}, nil); err == nil {
		t.Error("a model was used after its release")
	}
}

func TestLongWorkEndsWhileItWaits(t *testing.T) {
	s := &lone{seat: make(chan string, 1), next: make(chan bool)}
	b := &llm.Behind{Chosen: func(_ context.Context, r llm.Role) string { return string(r) }, Yield: func() bool { return true }, Hold: func() time.Duration { return time.Hour }}
	work, release, err := b.After(s).Use(t.Context(), llm.Translate)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	_, done, err := b.First(s).Use(t.Context(), llm.Chat)
	if err != nil {
		t.Fatal(err)
	}
	ctx, stop := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer stop()
	if _, err := work.Count(ctx, llm.Request{}); err == nil {
		t.Error("the work did not wait")
	}
	done()
	if _, err := work.Count(ctx, llm.Request{}); err == nil {
		t.Error("the work did not hold on")
	}
}

func TestNobodyWaitsForever(t *testing.T) {
	ctx, end := context.WithTimeout(t.Context(), 10*time.Second)
	defer end()
	s := &lone{seat: make(chan string, 1), next: make(chan bool)}
	close(s.next)
	b := &llm.Behind{Chosen: func(_ context.Context, r llm.Role) string { return string(r) }, Yield: func() bool { return true }, Hold: func() time.Duration { return 0 }}
	stop, stopped := make(chan bool), make(chan error, 1)
	go func() {
		for {
			select {
			case <-stop:
				stopped <- nil
				return
			default:
			}
			m, release, err := b.After(s).Use(ctx, llm.Translate)
			for i := 0; i < 3 && err == nil; i++ {
				_, err = m.Generate(ctx, llm.Request{}, nil)
			}
			if err != nil {
				stopped <- err
				return
			}
			release()
		}
	}()
	for range 2000 {
		_, done, err := b.First(s).Use(ctx, llm.Chat)
		if err != nil {
			t.Fatal(err)
		}
		done()
	}
	close(stop)
	if err := <-stopped; err != nil {
		t.Fatal(err)
	}
}
