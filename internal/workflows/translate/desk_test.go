package translate

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"localai/internal/llm"
)

// desk has a model that waits for a permit before each answer.
func desk(t *testing.T, permits chan struct{}) (*Desk, setup) {
	s := start(t, func(r llm.Request) (string, error) { <-permits; return good(r) })
	d := NewDesk(s.Translator, DeskOptions{GiveWay: func(context.Context, llm.Role) bool { return true }, Hold: func() time.Duration { return 10 * time.Millisecond }, Emit: func(string, any) {}})
	t.Cleanup(d.Close)
	return d, s
}

func (d *Desk) reaches(t *testing.T, run, state string) {
	t.Helper()
	var last string
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		list, err := d.List(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		for _, i := range list {
			if i.ID == run {
				last = i.State
			}
		}
		if last == state {
			return
		}
	}
	t.Fatalf("%s is %s, not %s", run, last, state)
}

const three = "One sheep\n\nTwo sheep and a dog\n\nThree sheep and a cat"

func TestAQuestionOfThePersonGoesFirst(t *testing.T) {
	permits := make(chan struct{}, 100)
	d, s := desk(t, permits)
	run := s.create(t, "a.txt", three, toViet)
	if err := d.Start(t.Context(), run); err != nil {
		t.Fatal(err)
	}
	permits <- struct{}{}
	d.reaches(t, run, "running")
	leave := d.guest(t.Context(), llm.Chat)
	permits <- struct{}{} // the paragraph in work is finished
	d.reaches(t, run, "queued")
	asked := len(s.model.Asked)
	permits <- struct{}{}
	permits <- struct{}{}
	time.Sleep(50 * time.Millisecond)
	if len(s.model.Asked) != asked {
		t.Fatal("the document went on while the person was waiting")
	}
	leave()
	d.reaches(t, run, "done")
	if r, err := d.Result(t.Context(), run); err != nil || len(r.Failed) != 0 || len(s.model.Asked) != 3 {
		t.Fatalf("%+v %v, asked %d", r, err, len(s.model.Asked))
	}
	if err := d.Remove(t.Context(), run); err != nil {
		t.Fatal(err)
	}
	var left int
	if err := s.store.DB.QueryRow(`SELECT (SELECT count(*) FROM run) + (SELECT count(*) FROM run_step) + (SELECT count(*) FROM step_cache) + (SELECT count(*) FROM artifact)`).Scan(&left); err != nil || left != 0 {
		t.Fatal("text of a deleted document is left", left, err)
	}
}

func TestPauseCountsAlsoWhileMakingWay(t *testing.T) {
	permits := make(chan struct{}, 100)
	d, s := desk(t, permits)
	a, b := s.create(t, "a.txt", three, toViet), s.create(t, "b.txt", "Good night", toViet)
	for _, id := range []string{a, b} {
		if err := d.Start(t.Context(), id); err != nil {
			t.Fatal(err)
		}
	}
	d.reaches(t, a, "running")
	leave := d.guest(t.Context(), llm.Chat)
	if err := d.Pause(t.Context(), a); err != nil {
		t.Fatal(err)
	}
	for range 10 {
		permits <- struct{}{}
	}
	d.reaches(t, a, "paused")
	leave()
	d.reaches(t, b, "done")
	d.reaches(t, a, "paused")
	if err := d.Start(t.Context(), a); err != nil {
		t.Fatal(err)
	}
	d.reaches(t, a, "done")
	if err := d.Start(t.Context(), a); err == nil {
		t.Fatal("a finished document started again")
	}
}

func TestPastedText(t *testing.T) {
	permits := make(chan struct{}, 100)
	d, s := desk(t, permits)
	var mu sync.Mutex
	shown := map[int]string{}
	done := make(chan struct{})
	d.o.Emit = func(name string, data any) {
		mu.Lock()
		defer mu.Unlock()
		if e, ok := data.(TextPiece); ok {
			if len(e.Text) > eventBytes {
				t.Error("an event is too big")
			}
			if e.Reset {
				shown[e.Paragraph] = ""
			}
			shown[e.Paragraph] += e.Text
		} else if name == "translate.text_done" {
			close(done)
		}
	}
	long := strings.TrimSpace(strings.Repeat("sheep and dogs ", 200))
	id, err := d.StartText(long, toViet)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.StartText("Hello", toViet); err != ErrBusy {
		t.Fatal(err)
	}
	if _, err := d.TextOf(id); err == nil {
		t.Fatal("a text that is not checked yet was handed out")
	}
	permits <- struct{}{}
	<-done
	r, err := d.TextOf(id)
	if err != nil || r.Text != "Bản dịch của đoạn: "+long || shown[0] != r.Text {
		t.Fatalf("%v %d %d", err, len(r.Text), len(shown[0]))
	}
	var kept int
	if err := s.store.DB.QueryRow(`SELECT count(*) FROM step_cache`).Scan(&kept); err != nil || kept != 0 {
		t.Fatal("a pasted text was written to the disk", err)
	}
}

func TestClosingDoesNotWaitForAPausedParagraph(t *testing.T) {
	d, s := desk(t, nil)
	begun := make(chan struct{})
	d.models = stuck{begun}
	run := s.create(t, "a.txt", three, toViet)
	if err := d.Start(t.Context(), run); err != nil {
		t.Fatal(err)
	}
	<-begun
	if err := d.Pause(t.Context(), run); err != nil {
		t.Fatal(err)
	}
	closed := make(chan struct{})
	go func() { d.Close(); close(closed) }()
	select {
	case <-closed:
	case <-time.After(3 * time.Second):
		t.Fatal("the desk waits for a model that does not answer")
	}
	d.reaches(t, run, "paused")
}

// stuck is a model that answers only when it is told to stop.
type stuck struct{ begun chan struct{} }

func (m stuck) Use(context.Context, llm.Role) (llm.Model, func(), error) { return m, func() {}, nil }
func (m stuck) ID() string                                               { return "stuck" }
func (m stuck) Window() int                                              { return 8192 }
func (m stuck) Count(context.Context, llm.Request) (int, error)          { return 10, nil }
func (m stuck) Generate(ctx context.Context, _ llm.Request, _ func(llm.Piece)) (llm.Answer, error) {
	close(m.begun)
	<-ctx.Done()
	return llm.Answer{}, ctx.Err()
}
