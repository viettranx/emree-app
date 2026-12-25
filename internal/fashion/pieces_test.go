package fashion

import (
	"bytes"
	"context"
	"errors"
	"image/jpeg"
	"strings"
	"testing"
	"time"
)

func TestPicturesForWorkflows(t *testing.T) {
	d, p := newDesk(t)
	ctx := t.Context()
	one, err := d.Dress(ctx, nil, []byte("outfit"), nil, "cafe", "")
	must(t, err)
	if now := d.Now(); now.ID != "" {
		t.Error("the page would go on showing a finished picture:", now)
	}
	if _, err := jpeg.DecodeConfig(bytes.NewReader(one)); err != nil || !strings.Contains(p.prompt, "bangs") {
		t.Error("the picture with the app's own model:", err)
	}
	_, err = d.Dress(ctx, []byte("face"), []byte("outfit"), []byte("place"), "", "bỏ áo ngoài")
	must(t, err)
	if strings.Contains(p.prompt, "bangs") || herWords.MatchString(p.prompt) || !strings.Contains(p.prompt, "no other people") || !strings.Contains(p.prompt, "EN bỏ áo ngoài") {
		t.Error("words for another person:", p.prompt)
	}
	clip, err := d.Move(ctx, one, "turn", "")
	must(t, err)
	if !bytes.Contains(clip, []byte("ftyp")) || herWords.MatchString(p.prompt) {
		t.Error("the clip:", p.prompt)
	}
	if len(p.needs) != 1 {
		t.Error("the engine was opened again for the same work:", p.needs)
	}
	_, err = d.ChangePicture(ctx, "nền gỗ", [][]byte{jpegOf(t, 800, 400), jpegOf(t, 80, 40)})
	must(t, err)
	_, err = d.NewPicture(ctx, "ly cà phê", "wide")
	must(t, err)
	if _, err := d.NewPicture(ctx, "bad", "wide"); !errors.Is(err, ErrRefused) {
		t.Error("drew what it must not:", err)
	}
	if _, err := d.Move(ctx, one, "own", " "); !errors.Is(err, ErrWish) {
		t.Error("a motion without words:", err)
	}
	if n := filesIn(t, d); n != 0 {
		t.Error("the desk kept pictures of workflows:", n)
	}
}

func TestAWorkflowThatStopsStopsItsPicture(t *testing.T) {
	d, p := newDesk(t)
	p.hold = make(chan struct{})
	ctx, stop := context.WithCancelCause(For(t.Context(), "run/node"))
	gone := errors.New("gone")
	done := make(chan error, 2)
	for range 2 { // one is drawn, one waits
		go func() { _, err := d.NewPicture(ctx, "ly", "wide"); done <- err }()
	}
	for d.Now().Stage != "draw" {
		time.Sleep(time.Millisecond)
	}
	if place := d.Now().Place; place != "run/node" {
		t.Error("whose preview is it?", place)
	}
	must(t, d.StopDrawing(t.Context(), DrawMake)) // that of the page is another one
	select {
	case err := <-done:
		t.Fatal("the page stopped the work of a workflow", err)
	case <-time.After(20 * time.Millisecond):
	}
	stop(gone)
	for range 2 {
		if err := <-done; !errors.Is(err, gone) {
			t.Error(err)
		}
	}
	for end := time.Now().Add(5 * time.Second); d.Busy(); time.Sleep(time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("something is still in work")
		}
	}
}
