package flow

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"testing"
)

func TestTheLastShownResultsStay(t *testing.T) {
	r := newRig(t)
	add := func() string { return r.add(t, tA+","+workB+","+showZ, "a.t>b.t", "b.t>z.v") }
	big := func(c string) StartOptions {
		return StartOptions{Form: map[string]json.RawMessage{"a": text(strings.Repeat(c, inlineBytes))}}
	}
	one, two := add(), add()
	old := r.do(t, one, big("o"))
	last := r.do(t, one, big("p"))
	r.keep.Store(1) // room for nothing
	other := r.do(t, two, big("q"))
	third := r.do(t, two, big("r"))
	for _, c := range []struct {
		run, node, port string
		there           bool
	}{
		{old.ID, "z", ResultPort, false}, {last.ID, "z", ResultPort, true}, {last.ID, "b", "t", false},
		{third.ID, "z", ResultPort, true},
	} {
		if there := r.said(t, c.run, c.node, c.port) != "workflow_result_gone"; there != c.there {
			t.Errorf("%+v: %v", c, there)
		}
	}
	r.do(t, one, StartOptions{Form: map[string]json.RawMessage{"a": text("s")}})
	if got := r.said(t, other.ID, "z", ResultPort); got != "workflow_result_gone" {
		t.Error("an older run of the other workflow kept its result")
	}
}

const pickP = `{"id":"p","type":"pick@1"}`

func (r *rig) pick(t *testing.T, name, content string) (StartOptions, FileRef) {
	t.Helper()
	f, err := r.Import(t.Context(), name, strings.NewReader(content), int64(len(content)))
	if err != nil {
		t.Fatal(err)
	}
	return StartOptions{Form: map[string]json.RawMessage{"p": must(f)}}, f
}

func TestFilesThroughAWorkflow(t *testing.T) {
	r := newRig(t)
	id := r.add(t, pickP+`,{"id":"c","type":"copy@1"},`+showZ, "p.f>c.f", "c.f>z.v")
	o, f := r.pick(t, `C:\x\in.txt`, "hello")
	if f.Name != "in.txt" || f.Size != 5 {
		t.Fatalf("%+v", f)
	}
	v := r.do(t, id, o)
	out, err := r.Outputs(t.Context(), v.ID, "z")
	if err != nil {
		t.Fatal(err)
	}
	made := out[ResultPort].Files()[0]
	from, err := r.File(made)
	if err != nil {
		t.Fatal(err)
	}
	b, err := io.ReadAll(from)
	_ = from.Close()
	if err != nil || made.Name != "copy in.txt" || string(b) != "copy of hello" {
		t.Fatal(made, string(b), err)
	}
	if n := r.files(t); n != 2 {
		t.Error(n, "files")
	}
	// A lost file makes the node run again.
	root, _ := r.store.Root()
	defer root.Close()
	if err := root.Remove(filePath(made.ID)); err != nil {
		t.Fatal(err)
	}
	if v = r.do(t, id, o); v.node("c").State != "done" || r.b.count("copy") != 2 {
		t.Errorf("%+v", v.node("c"))
	}
	// The next start keeps what results name, and drops what was chosen and never used.
	r.pick(t, "never.txt", "never used")
	r.Close()
	r.open(t)
	if n := r.files(t); n != 2 {
		t.Error(n, "files after a restart")
	}
	if err := r.Delete(t.Context(), id); err != nil {
		t.Fatal(err)
	}
	if n := r.files(t); n != 0 {
		t.Error(n, "files are left")
	}
	if _, _, err := r.Start(t.Context(), r.add(t, pickP+","+showZ, "p.f>z.v"), o); !errors.Is(err, ErrProblems) {
		t.Error("a file that is gone was taken", err)
	}
}

func TestFilesOnlyComeFromTheForm(t *testing.T) {
	r := newRig(t)
	_, f := r.pick(t, "a.txt", "a")
	for _, raw := range []string{string(must(f)), `{"id":"../../app.db","name":"x","size":1}`, `"a.txt"`} {
		if _, ok := NewValue(File, json.RawMessage(raw)); ok {
			t.Error("a value was made from", raw)
		}
	}
	id := r.add(t, pickP+","+showZ, "p.f>z.v")
	for _, raw := range []string{`{"id":"../../app.db","name":"x","size":1}`, `{"id":"` + f.ID + `","name":"a.txt","size":2}`, `"/etc/hosts"`, `null`} {
		_, problems, err := r.Start(t.Context(), id, StartOptions{Form: map[string]json.RawMessage{"p": json.RawMessage(raw)}})
		if !errors.Is(err, ErrProblems) || len(problems) != 1 || problems[0].Code != "file_gone" {
			t.Error(raw, problems, err)
		}
	}
	// A fallback in a workflow file cannot name a file either.
	w := graph(t, pickP+`,{"id":"c","type":"copy@1","run":{"retry":0,"on_error":"value","value":{"f":"`+f.ID+`"}}},`+showZ, "p.f>c.f", "c.f>z.v")
	if plan, _ := r.b.nodes(t).Check(w); plan != nil {
		t.Error("a fallback file was accepted")
	}
}

func TestTables(t *testing.T) {
	for raw, want := range map[string]bool{
		`{"columns":["a","b"],"rows":[["x",1],[null,true]]}`: true,
		`{"columns":["a"],"rows":[]}`:                        true,
		`{"columns":["a","a"],"rows":[]}`:                    false,
		`{"columns":["a"],"rows":[["x","y"]]}`:               false,
		`{"columns":["a"],"rows":[[{}]]}`:                    false,
		`{"columns":[],"rows":[]}`:                           false,
		`[1]`:                                                false,
	} {
		if _, ok := NewValue(Table, json.RawMessage(raw)); ok != want {
			t.Error(raw)
		}
	}
}

func TestAVeryLargeFileGoesFirst(t *testing.T) {
	r := newRig(t)
	id := r.add(t, pickP+","+showZ, "p.f>z.v")
	words := r.add(t, tA+","+workB+","+showZ, "a.t>b.t", "b.t>z.v")
	small := r.do(t, words, StartOptions{Form: map[string]json.RawMessage{"a": text("s")}})
	o, _ := r.pick(t, "video.mov", strings.Repeat("v", 100_000))
	video := r.do(t, id, StartOptions{Form: o.Form, Until: "p"}) // nothing shows it
	r.keep.Store(50_000)
	o, _ = r.pick(t, "b.txt", "b")
	r.do(t, id, o)
	if got := r.said(t, small.ID, "b", "t"); got == "workflow_result_gone" {
		t.Error("a small result went for a video")
	}
	if got := r.said(t, video.ID, "p", "f"); got != "workflow_result_gone" {
		t.Error("the video is still there")
	}
	if n := r.files(t); n != 1 {
		t.Error(n, "files")
	}
}

func TestFilesThatAreNotTaken(t *testing.T) {
	r := newRig(t)
	if _, err := r.Import(t.Context(), "a.mov", strings.NewReader("x"), MaxMedia+1); asFailure(err).Code != "file_too_big" {
		t.Error(err)
	}
	r.o.MinFree = func() int64 { return 1 << 60 }
	if _, err := r.Import(t.Context(), "a.mov", strings.NewReader("x"), 1); asFailure(err).Code != "disk_full" {
		t.Error(err)
	}
	r.o.MinFree = func() int64 { return 0 }
	ctx, stop := context.WithCancel(t.Context())
	stop()
	if _, err := r.Import(ctx, "a.mov", strings.NewReader("x"), 1); !errors.Is(err, context.Canceled) {
		t.Error(err)
	}
	if n := r.files(t); n != 0 {
		t.Error(n, "files are left")
	}
}

func TestScripts(t *testing.T) {
	for raw, want := range map[string]bool{
		`{"lines":[]}`: true,
		`{"lines":[{"start_ms":0,"end_ms":5,"text":"a","doubt":"cut"},{"start_ms":5,"end_ms":9,"text":"b"}]}`: true,
		`{"lines":[{"start_ms":5,"end_ms":4,"text":"a"}]}`:                                                    false,
		`{"lines":[{"start_ms":5,"end_ms":6,"text":"a"},{"start_ms":1,"end_ms":6,"text":"a"}]}`:               false,
		`{"lines":[{"start_ms":0,"end_ms":6,"text":" "}]}`:                                                    false,
		`{"lines":[{"start_ms":0,"end_ms":6,"text":"a\nb"}]}`:                                                 false,
		`{"lines":[{"start_ms":0,"end_ms":6,"text":"a","doubt":"x"}]}`:                                        false,
		`"a"`: false,
	} {
		if _, ok := NewValue(Transcript, json.RawMessage(raw)); ok != want {
			t.Error(raw)
		}
	}
}
