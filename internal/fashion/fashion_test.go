package fashion

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/jpeg"
	"image/png"
	"os"
	"path"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"localai/internal/engines"
	"localai/internal/hardware"
	"localai/internal/llm"
	"localai/internal/storage"
)

// painter stands in for the engine: it leaves a white picture where the real one would.
type painter struct {
	store  *storage.Store
	hold   chan struct{} // when set, a picture waits for it
	fail   error
	open   atomic.Int32
	prompt string
	needs  []Need // what it was opened for
}

func (p *painter) Close() { p.open.Add(-1) }

func (p *painter) Run(ctx context.Context, graph map[string]any, tell func(engines.PictureStep)) error {
	in := func(node, key string) any { return graph[node].(map[string]any)["inputs"].(map[string]any)[key] }
	p.prompt, _ = in("condition", "prompt").(string)
	if p.prompt == "" {
		p.prompt = in("condition", "text").(string)
	}
	tell(engines.PictureStep{Stage: engines.StageDraw, Step: 1, Of: 6, Preview: []byte{0xff, 0xd8, 1}})
	if p.hold != nil {
		select {
		case <-p.hold:
		case <-ctx.Done():
			return context.Cause(ctx)
		}
	}
	if p.fail != nil {
		return p.fail
	}
	name := path.Join(Work, "output", in("save", "filename_prefix").(string))
	if graph["video"] != nil {
		return p.store.WriteFile(name+"_00001_.mp4", []byte("\x00\x00\x00\x18ftypisom"))
	}
	var b bytes.Buffer
	_ = png.Encode(&b, image.NewGray(image.Rect(0, 0, 400, 300)))
	return p.store.WriteFile(name+"_00001_.png", b.Bytes())
}

func newDesk(t *testing.T) (*Desk, *painter) {
	t.Helper()
	store, err := storage.Open(t.Context(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	p := &painter{store: store}
	d, err := New(t.Context(), Options{
		Store: store,
		Open: func(_ context.Context, need Need) (Engine, error) {
			p.needs = append(p.needs, need)
			p.open.Add(1)
			return p, nil
		},
		Turn:    func(context.Context) (func(), error) { return func() {}, nil },
		Rest:    func(context.Context, time.Duration) error { return nil },
		Hold:    func() time.Duration { return 0 },
		Emit:    func(string, any) {},
		English: func(_ context.Context, text string) (string, error) { return "EN " + text, nil },
		Describe: func(_ context.Context, a Ask) (string, error) {
			if a.Words == "bad" {
				return "", ErrRefused
			}
			return "EN " + a.Words, nil
		},
		Join: func(_ context.Context, list, to string) error {
			b, err := os.ReadFile(list)
			return errors.Join(err, os.WriteFile(to, b, 0o600))
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close(); _ = store.Close() })
	return d, p
}

func until(t *testing.T, d *Desk, what string, ok func([]Look) bool) []Look {
	t.Helper()
	for end := time.Now().Add(30 * time.Second); time.Now().Before(end); {
		all, err := d.Looks(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		if ok(all) {
			return all
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("never came:", what)
	return nil
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func is(state string) func([]Look) bool {
	return func(l []Look) bool { return l[0].State == state }
}

func TestFromOutfitToApprovedPicture(t *testing.T) {
	d, p := newDesk(t)
	ctx := t.Context()
	must(t, d.AddLook(ctx, "Áo sơ mi.jpg", []byte("photo")))
	must(t, d.Make(ctx))
	l := until(t, d, "a picture", is("done"))[0]
	if l.Name != "Áo sơ mi" || l.Picture == "" || l.Approved {
		t.Fatalf("%+v", l)
	}
	save := func(string, []byte) error { return nil }
	if _, err := d.Export(ctx, Parts{Pictures: true}, save); !errors.Is(err, ErrState) {
		t.Fatal("a picture nobody approved was given out:", err)
	}

	must(t, d.Redo(ctx, l.ID, Wish{Reasons: []string{"details"}, Note: "giày không\ncó \"quai\""}))
	two := until(t, d, "a second picture", func(l []Look) bool { return l[0].Newer != "" })[0]
	if two.Picture != l.Picture || !strings.Contains(p.prompt, "EN giày không có quai") || !strings.Contains(p.prompt, better["details"]) {
		t.Fatalf("%+v %s", two, p.prompt)
	}
	if err := d.Approve(ctx, l.ID, true); !errors.Is(err, ErrState) {
		t.Fatal("approved while there are two:", err)
	}
	must(t, d.Choose(ctx, l.ID, true))
	last := until(t, d, "the choice", is("done"))[0]
	if last.Picture != two.Newer || last.Newer != "" || !last.Approved {
		t.Fatalf("%+v", last)
	}
	if _, err := d.o.Store.ReadFile(render(l.Picture), maxPicture); err == nil {
		t.Fatal("the picture that was not chosen is still there")
	}

	n, err := d.Export(ctx, Parts{Pictures: true}, func(name string, b []byte) error {
		got, err := jpeg.Decode(bytes.NewReader(b))
		if err != nil || name != "Áo sơ mi.jpg" {
			t.Fatal(name, err)
		}
		white := 0
		for x := range got.Bounds().Dx() {
			if r, _, _, _ := got.At(x, got.Bounds().Dy()-labelEdge-30).RGBA(); r > 0xc000 {
				white++
			}
		}
		if white == 0 {
			t.Error("the picture does not say that AI made it")
		}
		return nil
	})
	if n != 1 || err != nil {
		t.Fatal(n, err)
	}
}

func TestStopKeepsFinishedPictures(t *testing.T) {
	d, p := newDesk(t)
	ctx := t.Context()
	must(t, d.AddLook(ctx, "a.jpg", []byte("1")))
	must(t, d.Make(ctx))
	until(t, d, "the first picture", is("done"))
	p.hold = make(chan struct{})
	must(t, d.AddLook(ctx, "b.jpg", []byte("2")))
	must(t, d.Make(ctx))
	until(t, d, "the second in work", func(l []Look) bool { return l[1].State == "running" && d.Now().Shown == 1 })
	if b, err := d.Picture(ctx, KindPreview, d.Now().ID); err != nil || len(b) != 3 {
		t.Fatal(b, err)
	}
	if err := d.RemoveLook(ctx, d.Now().ID); !errors.Is(err, ErrState) {
		t.Fatal(err)
	}
	must(t, d.Stop(ctx))
	all := until(t, d, "the stop", func(l []Look) bool { return l[1].State == "ready" })
	if all[0].State != "done" || all[1].Code != "" {
		t.Fatalf("%+v", all)
	}
}

func TestAnAnswerComesBetweenTwoPictures(t *testing.T) {
	d, p := newDesk(t)
	ctx := t.Context()
	p.hold = make(chan struct{})
	must(t, d.AddLook(ctx, "a.jpg", []byte("1")))
	must(t, d.AddLook(ctx, "b.jpg", []byte("2")))
	must(t, d.Make(ctx))
	until(t, d, "the first in work", func([]Look) bool { return d.Now().Shown == 1 })
	asked := make(chan func())
	go func() {
		_, release, _ := d.First(source{p}).Use(ctx, llm.Chat)
		asked <- release
	}()
	for d.guest() == 0 {
		time.Sleep(time.Millisecond)
	}
	p.hold <- struct{}{}
	release := <-asked
	if all, _ := d.Looks(ctx); all[0].State != "done" || all[1].State != "queued" {
		t.Fatalf("%+v", all)
	}
	close(p.hold)
	release()
	until(t, d, "the second picture", func(l []Look) bool { return l[1].State == "done" })
}

func (d *Desk) guest() int { d.mu.Lock(); defer d.mu.Unlock(); return d.guests }

// source fails the test when the memory is still taken.
type source struct{ p *painter }

func (s source) Use(context.Context, llm.Role) (llm.Model, func(), error) {
	if s.p.open.Load() != 0 {
		panic("both are loaded")
	}
	return nil, func() {}, nil
}

func TestAFailureIsExplained(t *testing.T) {
	d, p := newDesk(t)
	p.fail = llm.ErrNoMemory
	must(t, d.AddLook(t.Context(), "a.jpg", []byte("1")))
	must(t, d.Make(t.Context()))
	if l := until(t, d, "the failure", is("failed"))[0]; l.Code != "no_memory" {
		t.Fatalf("%+v", l)
	}
}

func TestSmallMachinesAreLocked(t *testing.T) {
	machine := func(vendor string, card, ram int64) hardware.Profile {
		return hardware.Profile{GPU: "x", RAM: hardware.Memory{Total: ram << 20}, GPUs: []hardware.GPU{{ID: "x", Vendor: vendor, Memory: hardware.Memory{Total: card << 20}}}}
	}
	for _, c := range []struct {
		p         hardware.Profile
		card, ram bool
	}{
		{machine(hardware.NVIDIA, 24564, 30734), true, true},
		{machine(hardware.NVIDIA, 16376, 30734), false, true},
		{machine(hardware.AMD, 24564, 30734), false, true},
		{machine(hardware.NVIDIA, 24564, 15900), true, false},
	} {
		if card, ram := Fits(c.p, NeedFashion); card != c.card || ram != c.ram {
			t.Errorf("%+v: %v %v", c.p, card, ram)
		}
	}
}

func TestMoreMemoryIsAdvisedOnWindows(t *testing.T) {
	for _, c := range []struct {
		system string
		gib    int64
		want   int
	}{{"windows", 31, 64}, {"windows", 47, 64}, {"windows", 63, 0}, {"linux", 31, 0}} {
		p := hardware.Profile{OS: hardware.OS{System: c.system}}
		p.RAM.Total = c.gib << 30
		if got := BetterRAM(p); got != c.want {
			t.Errorf("%s with %d GiB: %d", c.system, c.gib, got)
		}
	}
}

func TestLongRemarksAreRefused(t *testing.T) {
	for _, w := range []Wish{{Note: strings.Repeat("a", maxNote+1)}, {Reasons: []string{"other"}}} {
		if _, err := w.check(); !errors.Is(err, ErrWish) {
			t.Error(w, err)
		}
	}
}
