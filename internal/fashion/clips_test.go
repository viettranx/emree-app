package fashion

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"localai/internal/llm"
)

func untilClips(t *testing.T, d *Desk, what string, ok func([]Clip) bool) []Clip {
	t.Helper()
	for end := time.Now().Add(30 * time.Second); time.Now().Before(end); {
		all, err := d.Clips(t.Context())
		must(t, err)
		if ok(all) {
			return all
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("never came:", what)
	return nil
}

func allDone(n int) func([]Clip) bool {
	return func(c []Clip) bool {
		return len(c) == n && !slices.ContainsFunc(c, func(c Clip) bool { return c.State != "done" })
	}
}

func approvedLook(t *testing.T, d *Desk) string {
	t.Helper()
	must(t, d.AddLook(t.Context(), "Áo.jpg", []byte("photo")))
	must(t, d.Make(t.Context()))
	l := until(t, d, "a picture", is("done"))[0]
	must(t, d.Approve(t.Context(), l.ID, true))
	return l.ID
}

func saved(t *testing.T, d *Desk, want Parts) map[string]string {
	t.Helper()
	out := map[string]string{}
	n, err := d.Export(t.Context(), want, func(name string, b []byte) error { out[name] = string(b); return nil })
	if n == 0 && !errors.Is(err, ErrState) || n > 0 && err != nil {
		t.Fatal(n, err)
	}
	return out
}

func TestOnlyApprovedPicturesBecomeClips(t *testing.T) {
	d, p := newDesk(t)
	ctx := t.Context()
	id := approvedLook(t, d)
	must(t, d.Approve(ctx, id, false))
	if err := d.Film(ctx, []string{id}, "stand", ""); !errors.Is(err, ErrState) {
		t.Fatal("a picture nobody approved was filmed:", err)
	}
	must(t, d.Approve(ctx, id, true))
	for _, c := range [][2]string{{"dance", ""}, {"own", " \n"}, {"own", strings.Repeat("a", maxNote+1)}} {
		if err := d.Film(ctx, []string{id}, c[0], c[1]); !errors.Is(err, ErrWish) {
			t.Error(c, err)
		}
	}
	must(t, d.Film(ctx, []string{id}, "own", "vuốt \"tóc\"\nnhẹ"))
	first := untilClips(t, d, "a clip", allDone(1))[0]
	if !strings.Contains(p.prompt, "exactly this: EN vuốt tóc nhẹ.") || strings.Contains(p.prompt, "{motion}") {
		t.Fatal(p.prompt)
	}
	must(t, d.FilmAgain(ctx, first.ID))
	two := untilClips(t, d, "a second clip", allDone(2))
	if two[0].ID != first.ID {
		t.Fatal("the first clip is gone")
	}
	got := saved(t, d, Parts{Clips: true, Joined: true})
	if len(got) != 2 || !strings.Contains(got["Áo.mp4"], "ftyp") || got["Video ghép.mp4"] != "file "+two[0].ID+".mp4\nfile "+two[1].ID+".mp4\n" {
		t.Fatalf("%q", got)
	}

	must(t, d.Approve(ctx, id, false))
	if all, _ := d.Clips(ctx); !all[0].Old || len(saved(t, d, Parts{Pictures: true, Clips: true})) != 0 {
		t.Fatalf("clips of a picture that is no longer approved are given out: %+v", all)
	}
	must(t, d.RemoveLook(ctx, id))
	if _, err := d.o.Store.ReadFile(film(first.ID), maxClip); err == nil {
		t.Fatal("the clip of a deleted outfit is still on the disk")
	}
}

func TestStoppingClipsKeepsFinishedOnes(t *testing.T) {
	d, p := newDesk(t)
	ctx := t.Context()
	id := approvedLook(t, d)
	must(t, d.Film(ctx, []string{id}, "stand", ""))
	untilClips(t, d, "a clip", allDone(1))
	p.hold = make(chan struct{})
	must(t, d.Film(ctx, []string{id, id}, "turn", ""))
	untilClips(t, d, "the second in work", func(c []Clip) bool { return c[1].State == "running" && d.Now().ID == c[1].ID })
	if err := d.RemoveLook(ctx, id); !errors.Is(err, ErrState) {
		t.Fatal("an outfit was deleted while its clip was in work:", err)
	}
	must(t, d.Stop(ctx))
	untilClips(t, d, "the stop", allDone(1))
}

func TestAFailedClipIsMadeAgainInItsPlace(t *testing.T) {
	d, p := newDesk(t)
	id := approvedLook(t, d)
	p.fail = llm.ErrNoModel
	must(t, d.Film(t.Context(), []string{id}, "stand", ""))
	c := untilClips(t, d, "the failure", func(c []Clip) bool { return c[0].State == "failed" })[0]
	if c.Code != "no_model" {
		t.Fatalf("%+v", c)
	}
	p.fail = nil
	must(t, d.FilmAgain(t.Context(), c.ID))
	untilClips(t, d, "the clip", allDone(1))
}
