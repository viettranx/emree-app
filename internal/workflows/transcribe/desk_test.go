package transcribe

import (
	"context"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
	"time"

	"localai/internal/llm"
	"localai/internal/llm/llmtest"
	"localai/internal/scheduler"
	"localai/internal/speech"
	"localai/internal/storage"
)

// ear hears one line in every piece, and waits for go before each.
type ear struct{ next chan struct{} }

func (e ear) Hear(ctx context.Context, sound []byte, _ speech.Options) (speech.Heard, error) {
	select {
	case <-e.next:
		return speech.Heard{Segments: []speech.Segment{{End: time.Second, Text: "xin chào"}}}, nil
	case <-ctx.Done():
		return speech.Heard{}, context.Cause(ctx)
	}
}
func (ear) Close() {}

// noise is a WAV file of so many seconds without a pause, so it is cut into several pieces.
func noise(t *testing.T, seconds int) string {
	n := seconds * rate * 2
	b := []byte("RIFF\x00\x00\x00\x00WAVEfmt \x10\x00\x00\x00\x01\x00\x01\x00")
	b = binary.LittleEndian.AppendUint32(b, rate)
	b = binary.LittleEndian.AppendUint32(b, rate*2)
	b = append(b, "\x02\x00\x10\x00data"...)
	b = binary.LittleEndian.AppendUint32(b, uint32(n))
	for i := range n / 2 {
		b = binary.LittleEndian.AppendUint16(b, uint16(int16(8000*(i%16/8*2-1))))
	}
	binary.LittleEndian.PutUint32(b[4:], uint32(len(b)-8))
	p := filepath.Join(t.TempDir(), "họp.wav")
	if err := os.WriteFile(p, b, 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestDesk(t *testing.T) {
	ctx := t.Context()
	st, err := storage.Open(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	step := make(chan struct{})
	o := DeskOptions{
		Store: st, Turn: scheduler.NewSlot().Take,
		Open:    func(context.Context) (Model, string, error) { return ear{step}, "ears", nil },
		GiveWay: func(context.Context, llm.Role) bool { return true },
		Hold:    func() time.Duration { return 0 },
		Emit:    func(string, any) {},
	}
	open := func() *Desk {
		d, err := NewDesk(ctx, o)
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	d := open()
	var got Transcript
	until := func(what string, ok func() bool) {
		t.Helper()
		for end := time.Now().Add(5 * time.Second); ; time.Sleep(5 * time.Millisecond) {
			var err error
			if got, err = d.Get(ctx, got.ID); err == nil && ok() {
				return
			}
			if time.Now().After(end) {
				t.Fatalf("not %s: %+v %v", what, got, err)
			}
		}
	}
	state := func(s string) { t.Helper(); until(s, func() bool { return got.State == s }) }

	it, err := d.Add(ctx, "họp.wav", noise(t, 100))
	if err != nil || it.LengthMS != 100_000 {
		t.Fatal(it, err)
	}
	got.ID = it.ID
	if l, _ := d.List(ctx); len(l) != 0 {
		t.Fatal("a recording that was not started is in the list")
	}
	if err := d.Start(ctx, it.ID, "xx", nil); err != ErrOption {
		t.Fatal(err)
	}
	if err := d.Start(ctx, it.ID, "vi", []string{" Gò  Vấp ", ""}); err != nil {
		t.Fatal(err)
	}
	step <- struct{}{}
	until("one line", func() bool { return got.Lines == 1 })
	if len(got.Words) != 1 || got.Words[0] != "Gò Vấp" || got.Model != "ears" {
		t.Fatalf("%+v", got)
	}

	// The person asks something: the model leaves the memory, and the work goes on afterwards.
	_, release, err := d.First(&llmtest.Model{Size: 100}).Use(ctx, llm.Chat)
	if err != nil {
		t.Fatal(err)
	}
	state("queued")
	release()
	state("running")
	if err := d.Pause(ctx, it.ID); err != nil {
		t.Fatal(err)
	}
	state("paused")
	if err := d.Resume(ctx, it.ID); err != nil {
		t.Fatal(err)
	}
	step <- struct{}{}
	until("two lines", func() bool { return got.Lines == 2 })

	d.Close()
	d = open()
	defer func() { d.Close() }()
	state("interrupted")
	if err := d.Resume(ctx, it.ID); err != nil {
		t.Fatal(err)
	}
	close(step)
	state("done")
	if n := len(got.Text); n < 5 || got.DoneMS != got.LengthMS || got.Text[1].StartMS <= got.Text[0].StartMS {
		t.Fatalf("%+v", got)
	}
	if left, _ := filepath.Glob(filepath.Join(storage.CacheDir(st.Dir), "sound-*")); len(left) != 0 {
		t.Fatal("the sound of a finished recording is left", left)
	}
	if got.Doubts == 0 {
		t.Fatal("the same words again and again are not doubted")
	}
	was := got.Doubts
	if err := d.Edit(ctx, it.ID, got.Text[4].Seq, "tạm  biệt"); err != nil {
		t.Fatal(err)
	}
	until("edited", func() bool { return got.Text[4].Text == "tạm biệt" && got.Text[4].Edited && got.Doubts == was-1 })
	if err := d.Remove(ctx, it.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Get(ctx, it.ID); err != ErrGone {
		t.Fatal(err)
	}
}
