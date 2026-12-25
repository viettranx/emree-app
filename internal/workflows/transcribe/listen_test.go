package transcribe

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"localai/internal/llm"
	"localai/internal/llm/llmtest"
	"localai/internal/media"
	"localai/internal/scheduler"
	"localai/internal/storage"
)

func TestListenMakesWayAndGoesOn(t *testing.T) {
	ctx, end := context.WithTimeout(t.Context(), 10*time.Second)
	defer end()
	st, err := storage.Open(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	step, opened, rests := make(chan struct{}), make(chan bool, 10), 0
	d, err := NewDesk(ctx, DeskOptions{
		Store: st, Turn: scheduler.NewSlot().Take,
		Open:    func(context.Context) (Model, string, error) { opened <- true; return ear{step}, "ears", nil },
		GiveWay: func(context.Context, llm.Role) bool { return true },
		Hold:    func() time.Duration { return 0 },
		Emit:    func(string, any) {},
		Rest: func(ctx context.Context, _ time.Duration) error {
			if rests++; rests > 1 {
				return nil
			}
			<-ctx.Done() // the person must not wait for the first rest, which would never end
			return context.Cause(ctx)
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	path := noise(t, 100)
	var lines []Line
	done := make(chan error, 1)
	one := make(chan bool, 100)
	go func() {
		done <- d.Listen(ctx, path, Options{OnProgress: func(p Progress) error { lines = append(lines, p.Lines...); one <- true; return nil }})
	}()
	<-opened
	step <- struct{}{}
	<-one
	_, release, err := d.First(&llmtest.Model{Size: 100}).Use(ctx, llm.Chat) // returns when the speech model is closed
	if err != nil {
		t.Fatal(err)
	}
	if len(opened) != 0 {
		t.Error("the model was opened beside the one of the person")
	}
	release()
	<-opened
	close(step)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	for i, l := range lines[1:] {
		if l.Start <= lines[i].Start {
			t.Fatal("a line came twice", lines)
		}
	}
	if len(lines) < 5 || rests < 2 {
		t.Error(lines)
	}
	if left, _ := filepath.Glob(filepath.Join(storage.CacheDir(st.Dir), "sound-*")); len(left) != 0 {
		t.Error("the sound is left", left)
	}
	if list, _ := d.List(ctx); len(list) != 0 {
		t.Error("the recording is in the list")
	}
	if err := d.Listen(ctx, filepath.Join(t.TempDir(), "no.wav"), Options{}); !errors.Is(err, media.ErrFormat) {
		t.Error(err)
	}
}

func TestSubtitlesWithTwoRows(t *testing.T) {
	lines := []Line{{Start: 0, End: time.Second, Text: "A < B\n\nHai"}, {Start: 1500 * time.Millisecond, End: 2 * time.Second, Text: "C --> D"}}
	if got := Subtitles(lines, true); got != "WEBVTT\n\n1\n00:00:00.000 --> 00:00:01.000\nA &lt; B\nHai\n\n2\n00:00:01.500 --> 00:00:02.000\nC -&gt; D\n\n" {
		t.Errorf("%q", got)
	}
	if got := Subtitles(lines, false); !strings.Contains(got, "00:00:01,000\nA < B\nHai\n") {
		t.Errorf("%q", got)
	}
}
