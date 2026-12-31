package fashion

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"localai/internal/hardware"
	"localai/internal/llm"
)

func untilDrawn(t *testing.T, d *Desk, kind, what string, ok func([]Drawing) bool) []Drawing {
	t.Helper()
	for end := time.Now().Add(30 * time.Second); time.Now().Before(end); {
		all, err := d.Drawings(t.Context(), kind)
		must(t, err)
		if ok(all) {
			return all
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("never came:", what)
	return nil
}

func drawn(n int) func([]Drawing) bool {
	return func(w []Drawing) bool {
		return len(w) == n && !slices.ContainsFunc(w, func(w Drawing) bool { return w.State != "done" })
	}
}

func jpegOf(t *testing.T, w, h int) []byte {
	t.Helper()
	var b bytes.Buffer
	must(t, jpeg.Encode(&b, image.NewGray(image.Rect(0, 0, w, h)), nil))
	return b.Bytes()
}

func filesIn(t *testing.T, d *Desk) (n int) {
	t.Helper()
	for _, dir := range []string{folder, renders} {
		found, _ := os.ReadDir(filepath.Join(d.o.Store.Dir, dir))
		n += len(found)
	}
	return n
}

func TestDraw(t *testing.T) {
	d, p := newDesk(t)
	ctx := t.Context()
	if err := d.Draw(ctx, Order{Words: "bad", Shape: "tall", Count: 1}); !errors.Is(err, ErrRefused) {
		t.Fatal("drew what it must not:", err)
	}
	for _, o := range []Order{{Words: " ", Shape: "tall", Count: 1}, {Words: "a", Shape: "round", Count: 1}, {Words: "a", Shape: "tall", Count: 5}} {
		if err := d.Draw(ctx, o); !errors.Is(err, ErrWish) {
			t.Errorf("%+v gave %v", o, err)
		}
	}
	must(t, d.Draw(ctx, Order{Words: "Ly cà phê sữa đá", Shape: "tall", Count: 2}))
	all := untilDrawn(t, d, DrawMake, "two pictures", drawn(2))
	if p.prompt != "EN Ly cà phê sữa đá" || all[0].Batch != all[1].Batch || all[0].Height != 1120 {
		t.Fatal(p.prompt, all)
	}
	name, plain, err := d.ExportDrawing(ctx, all[0].ID, nil)
	must(t, err)
	if name != "Ly cà phê sữa đá.jpg" {
		t.Error("name", name)
	}
	over := image.NewNRGBA(image.Rect(0, 0, 400, 300))
	for x := range 400 {
		over.Set(x, 5, color.White)
	}
	var b bytes.Buffer
	must(t, png.Encode(&b, over))
	_, written, err := d.ExportDrawing(ctx, all[0].ID, b.Bytes())
	must(t, err)
	if bytes.Equal(plain, written) {
		t.Error("the words are not on the picture")
	}
	b.Reset()
	must(t, png.Encode(&b, image.NewGray(image.Rect(0, 0, 5, 5))))
	if _, _, err := d.ExportDrawing(ctx, all[0].ID, b.Bytes()); !errors.Is(err, ErrWish) {
		t.Error("took words of another size", err)
	}
	must(t, d.RemoveDrawing(ctx, all[0].ID))
	must(t, d.RemoveDrawing(ctx, all[1].ID))
	if n := filesIn(t, d); n != 0 {
		t.Error("files stayed:", n)
	}
}

func TestEdit(t *testing.T) {
	d, p := newDesk(t)
	ctx := t.Context()
	if err := d.Edit(ctx, "đổi màu", true, false); !errors.Is(err, ErrState) {
		t.Fatal("edited nothing", err)
	}
	for range MaxPhotos {
		must(t, d.AddPhoto(ctx, "Túi.jpg", jpegOf(t, 800, 400)))
	}
	if err := d.AddPhoto(ctx, "x.jpg", jpegOf(t, 8, 8)); !errors.Is(err, ErrFull) {
		t.Fatal("took one photo too many", err)
	}
	if err := d.Edit(ctx, "ghép lại", false, false); !errors.Is(err, ErrRights) {
		t.Fatal("edited without a yes", err)
	}
	photos, err := d.Photos(ctx)
	must(t, err)
	must(t, d.RemovePhoto(ctx, photos[2].ID))
	must(t, d.Edit(ctx, "ghép lại", true, false))
	w := untilDrawn(t, d, DrawEdit, "an edited picture", drawn(1))[0]
	if w.Inputs != 2 || w.Width < 2*w.Height-32 || w.Width%16 != 0 || p.prompt != "EN ghép lại" {
		t.Fatal(w, p.prompt)
	}
	if _, err := d.DrawingPicture(ctx, w.ID, 2); err != nil {
		t.Error("the photo it was made of is gone:", err)
	}
	if _, err := d.DrawingPicture(ctx, w.ID, 3); !errors.Is(err, ErrGone) {
		t.Error("a third one gave", err)
	}

	// A picture of this app may be edited without a question, but not one that shows somebody's photo.
	must(t, d.EditDrawing(ctx, w.ID))
	if err := d.Edit(ctx, "sáng hơn", false, false); !errors.Is(err, ErrRights) {
		t.Error("an edited photo lost its question", err)
	}
	must(t, d.Draw(ctx, Order{Words: "Bó hoa", Shape: "square", Count: 1}))
	made := untilDrawn(t, d, DrawMake, "a new picture", drawn(1))[0]
	must(t, d.EditDrawing(ctx, made.ID))
	must(t, d.Edit(ctx, "sáng hơn.", false, false))
	untilDrawn(t, d, DrawEdit, "a second edit", drawn(2))
	if !strings.HasPrefix(p.prompt, "Edit <Picture 1>: EN sáng hơn. Keep") {
		t.Error(p.prompt)
	}
}

// What stops one kind of work leaves the others alone, and other models get another engine.
func TestKindsOfWorkInOneRow(t *testing.T) {
	d, p := newDesk(t)
	ctx := t.Context()
	p.hold = make(chan struct{})
	must(t, d.Draw(ctx, Order{Words: "Ly trà", Shape: "square", Count: 2}))
	untilDrawn(t, d, DrawMake, "work", func(w []Drawing) bool { return w[0].State == "running" })
	must(t, d.AddLook(ctx, "Áo.jpg", []byte("photo")))
	must(t, d.Make(ctx))
	must(t, d.Stop(ctx))
	if l, _ := d.Looks(ctx); l[0].State != "ready" {
		t.Fatal(l)
	}
	if w, _ := d.Drawings(ctx, DrawMake); len(w) != 2 {
		t.Fatal("stopping the outfits stopped a drawing:", w)
	}
	must(t, d.Make(ctx))
	must(t, d.StopDrawing(ctx, DrawMake))
	untilDrawn(t, d, DrawMake, "an empty list", func(w []Drawing) bool { return len(w) == 0 })
	close(p.hold)
	until(t, d, "the outfit", is("done"))
	if want := []Need{NeedMake, NeedFashion}; !slices.Equal(p.needs, want) {
		t.Error("opened for", p.needs)
	}
}

func TestFitsEachKind(t *testing.T) {
	machine := func(card, ram float64) hardware.Profile {
		p := hardware.Profile{GPU: "0", GPUs: []hardware.GPU{{ID: "0", Vendor: hardware.NVIDIA}}}
		p.GPUs[0].Memory.Total, p.RAM.Total = int64(card*(1<<30)), int64(ram*(1<<30))
		return p
	}
	for _, c := range []struct {
		card, ram  float64
		make, edit bool
	}{{7.99, 15.4, true, false}, {5.9, 31, false, false}, {23.6, 30.9, true, true}, {23.6, 15.5, true, false}} {
		can := func(n Need) bool { card, ram := Fits(machine(c.card, c.ram), n); return card && ram }
		if can(NeedMake) != c.make || can(NeedEdit) != c.edit {
			t.Errorf("%+v: make %v, edit %v", c, can(NeedMake), can(NeedEdit))
		}
	}
}

type writer struct {
	answers []string
	asked   llm.Request
}

func (w *writer) ID() string                                      { return "w" }
func (w *writer) Window() int                                     { return 8192 }
func (w *writer) Count(context.Context, llm.Request) (int, error) { return 1, nil }
func (w *writer) Generate(_ context.Context, r llm.Request, _ func(llm.Piece)) (llm.Answer, error) {
	w.asked = r
	a := w.answers[0]
	w.answers = w.answers[1:]
	return llm.Answer{Text: a}, nil
}
func (w *writer) Use(context.Context, llm.Role) (llm.Model, func(), error) {
	return w, func() {}, nil
}

func TestDescribe(t *testing.T) {
	say := func(real, intimate bool, english string) string {
		b, _ := json.Marshal(map[string]any{"real_person": real, "intimate": intimate, "english": english})
		return string(b)
	}
	for name, c := range map[string]struct {
		ask     Ask
		answers []string
		want    string
		err     error
	}{
		"new":                {Ask{Words: "a"}, []string{say(false, false, "A \"cup\"\nof tea")}, "A cup of tea", nil},
		"real person":        {Ask{Words: "a"}, []string{say(true, false, "x")}, "", ErrRealPerson},
		"real person, sure":  {Ask{Words: "a", Sure: true}, []string{say(true, false, "x")}, "x", nil},
		"sure of anything":   {Ask{Words: "a", Sure: true}, []string{say(true, true, "x")}, "", ErrRefused},
		"intimate":           {Ask{Words: "a", Photos: 1}, []string{say(false, true, "x")}, "", ErrRefused},
		"own English":        {Ask{Words: "a", English: "My words"}, []string{say(false, false, "Other words")}, "My words", nil},
		"own English is bad": {Ask{Words: "a", English: "x"}, []string{say(true, false, "x")}, "", ErrRealPerson},
		"photos not named":   {Ask{Words: "a", Photos: 2}, []string{say(false, false, "Join them"), say(false, false, "The bag of <Picture 1>")}, "The bag of <Picture 1>", nil},
		"nonsense":           {Ask{Words: "a"}, []string{"{", "{"}, "", llm.ErrEngine},
	} {
		got, err := Describe(t.Context(), &writer{answers: c.answers}, c.ask)
		if got != c.want || !errors.Is(err, c.err) {
			t.Errorf("%s: %q, %v", name, got, err)
		}
	}
}
