package nodes

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/jpeg"
	"slices"
	"strings"
	"testing"

	"localai/internal/fashion"
	"localai/internal/flow"
)

type fakePainter struct{ asked []string }

func (f *fakePainter) note(words ...string) ([]byte, error) {
	f.asked = append(f.asked, strings.Join(words, "/"))
	if words[1] == "bad" {
		return nil, fashion.ErrRefused
	}
	return jpegOf(8, 6), nil
}

func (f *fakePainter) NewPicture(_ context.Context, words, shape string) ([]byte, error) {
	return f.note("new", words, shape)
}

func (f *fakePainter) ChangePicture(_ context.Context, words string, photos [][]byte) ([]byte, error) {
	return f.note("change", words, strings.Repeat("p", len(photos)))
}

func (f *fakePainter) Dress(_ context.Context, face, outfit, place []byte, spot, note string) ([]byte, error) {
	own := map[bool]string{true: "own", false: "none"}
	return f.note("dress", own[face != nil], own[outfit != nil], own[place != nil], spot, note)
}

func (f *fakePainter) Move(_ context.Context, first []byte, motion, words string) ([]byte, error) {
	_, err := f.note("move", motion, words)
	return []byte("clip"), err
}

func jpegOf(w, h int) []byte {
	var b bytes.Buffer
	_ = jpeg.Encode(&b, image.NewGray(image.Rect(0, 0, w, h)), nil)
	return b.Bytes()
}

func paints(t *testing.T) (bench, *fakePainter) {
	all, _ := allNodes(func(_, _ string, _ bool) string { return "Bài" })
	f := &fakePainter{}
	all = slices.DeleteFunc(all, func(d flow.Definition) bool {
		return slices.ContainsFunc(WithPictures(nil, nil), func(p flow.Definition) bool { return p.Type == d.Type })
	})
	return readyBench(t, append(all, WithPictures(f, worker())...)...), f
}

func TestOutfitsBecomeClipsOfTheApprovedPictures(t *testing.T) {
	b, f := paints(t)
	ctx := t.Context()
	run := b.runs("outfit-clips", `{"outfits":[`+b.file("Áo đỏ.png", jpegOf(30, 40))+`,`+b.file("Váy.jpg", jpegOf(31, 40))+`,`+b.file("Quần.jpg", jpegOf(32, 40))+`]}`)
	b.ends(run, "waiting_confirm")
	list, err := b.Questions(ctx, run)
	if err != nil || len(list) != 1 || len(list[0].Value.Items) != 3 || len(f.asked) != 3 || f.asked[0] != "dress/none/own/none/cafe/" {
		t.Fatalf("%+v %v %v", list, f.asked, err)
	}
	for _, keep := range [][]int{{3}, {-1}, {1, 1}, {2, 0}} {
		if err := b.Answer(ctx, run, "check", 0, flow.Reply{OK: true, Keep: keep}); err == nil {
			t.Error("took a place that is not there", keep)
		}
	}
	if err := b.Answer(ctx, run, "check", 0, flow.Reply{OK: true, Keep: []int{0, 2}}); err != nil {
		t.Fatal(err)
	}
	b.until(run, "done")
	names := func(node string) (out []string) {
		res, err := b.Outputs(ctx, run, node)
		if err != nil {
			t.Fatal(err)
		}
		for _, v := range res[flow.ResultPort].Items {
			var r flow.FileRef
			_ = json.Unmarshal(v.Data, &r)
			out = append(out, string(v.Kind)+" "+r.Name+map[bool]string{true: " marked"}[r.Mark])
		}
		return out
	}
	if got := names("pictures"); !slices.Equal(got, []string{"image Áo đỏ.jpg marked", "image Quần.jpg marked"}) {
		t.Error(got)
	}
	if got := names("clips"); !slices.Equal(got, []string{"video Áo đỏ.mp4", "video Quần.mp4"}) || len(f.asked) != 5 || f.asked[4] != "move/stand/" {
		t.Error(got, f.asked)
	}
}

func TestOneWishForManyPictures(t *testing.T) {
	b, f := paints(t)
	form := func(wish string) string {
		return `{"wish":"` + wish + `","photos":[` + b.file("a.jpg", jpegOf(30, 40)) + `,` + b.file("b.webp.png", jpegOf(31, 40)) + `]}`
	}
	b.until(b.runs("edit-many-pictures", form("nền gỗ")), "done")
	if !slices.Equal(f.asked, []string{"change/nền gỗ/p", "change/nền gỗ/p"}) {
		t.Error(f.asked)
	}
	if v := b.ends(b.runs("edit-many-pictures", form("bad")), "failed"); v.Code != "picture_refused" {
		t.Error(v.Code)
	}
	v := b.ends(b.runs("edit-many-pictures", `{"wish":"x","photos":[`+b.file("c.jpg", []byte("no picture"))+`]}`), "failed")
	if v.Code != "picture_unreadable" {
		t.Error(v.Code)
	}
}

func TestPostWithPicture(t *testing.T) {
	b, f := paints(t)
	run := b.runs("post-with-picture", `{"idea":"Cà phê mới","scene":"ly cà phê, 3.5 cm","shape":"Dọc"}`)
	b.until(run, "done")
	if name, _ := b.made(run, "picture"); name != "ly cà phê, 3.5 cm.jpg" || f.asked[0] != "new/ly cà phê, 3.5 cm/tall" || b.shows(run, "post") != "Bài" {
		t.Error(name, f.asked)
	}
}
