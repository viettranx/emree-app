package flow

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func listOf(s string) string {
	return `{"id":"l","type":"words@1","params":{"v":"` + s + `"}}`
}

func workWith(policy string) string {
	if policy == "" {
		return workB
	}
	return `{"id":"b","type":"work@1","run":` + policy + `}`
}

func TestAListRunsTheNodeForEachThing(t *testing.T) {
	r := newRig(t)
	id := r.add(t, listOf("x y z")+","+workB+`,{"id":"j","type":"join@1"},`+showZ, "l.l>b.t", "b.t>j.t_1", "j.t>z.v")
	v := r.do(t, id, StartOptions{})
	if n := v.node("b"); n.Items == nil || *n.Items != 3 || n.Done != 3 || n.State != "done" || v.Progress != 1 {
		t.Errorf("%+v", n)
	}
	if got := r.said(t, v.ID, "b", "t"); got != "[x! y! z!]" {
		t.Error(got)
	}
	if got := r.said(t, v.ID, "z", ResultPort); got != "x! y! z!" {
		t.Error(got)
	}
}

func TestListsAreJoinedThingByThing(t *testing.T) {
	r := newRig(t)
	two := func(a, b string) string {
		return r.add(t, listOf(a)+`,{"id":"m","type":"words@1","params":{"v":"`+b+`"}},`+workB+","+showZ, "l.l>b.t", "m.l>b.o", "b.t>z.v")
	}
	v := r.do(t, two("x y", "1 2"), StartOptions{})
	if got := r.said(t, v.ID, "b", "t"); got != "[x!+1 y!+2]" {
		t.Error(got)
	}
	v = r.reaches(t, r.start(t, two("x y", "1 2 3"), StartOptions{}), "failed")
	if v.Code != "list_length" || len(v.Errors) != 1 || v.Errors[0].Node != "b" {
		t.Errorf("%+v", v)
	}
	v = r.do(t, two("", ""), StartOptions{})
	if got := r.said(t, v.ID, "z", ResultPort); got != "[]" || v.node("b").State != "done" {
		t.Error(got, v.node("b"))
	}
}

func TestTheOtherBranchIsSkipped(t *testing.T) {
	r := newRig(t)
	nodes := `{"id":"a","type":"text@1"},{"id":"c","type":"choose@1"},{"id":"p","type":"work@1"},{"id":"q","type":"work@1"},{"id":"q2","type":"work@1"},{"id":"j","type":"join@1"},` + showZ
	id := r.add(t, nodes, "a.t>c.t", "c.y>p.t", "c.n>q.t", "q.t>q2.t", "p.t>j.t_1", "q2.t>j.t_2", "j.t>z.v")
	v := r.do(t, id, StartOptions{Form: map[string]json.RawMessage{"a": text("yes")}})
	if got := r.said(t, v.ID, "z", ResultPort); got != "yes!" {
		t.Error(got)
	}
	for _, n := range []string{"q", "q2"} {
		if s := v.node(n); s.State != "skipped" || s.Reason != GapBranch {
			t.Errorf("%+v", s)
		}
	}
	if r.b.count("work") != 1 || v.Code != "" {
		t.Error(r.b.ran, v.Code)
	}
	// In a list each thing goes its own way, and the two lists still fit together.
	id = r.add(t, listOf("ya nb yc")+`,{"id":"c","type":"choose@1"},{"id":"p","type":"work@1"},`+showZ+`,{"id":"y","type":"show@1"}`, "l.l>c.t", "c.y>p.t", "l.l>p.o", "p.t>z.v", "c.n>y.v")
	v = r.do(t, id, StartOptions{})
	if a, b := r.said(t, v.ID, "z", ResultPort), r.said(t, v.ID, "y", ResultPort); a != "[ya!+ya yc!+yc]" || b != "[nb]" {
		t.Error(a, b)
	}
}

func TestWhatHappensAfterAnError(t *testing.T) {
	for _, c := range []struct {
		name, policy, state, code string
		want                      string // what the result shows
		tries                     int    // of the thing that fails
	}{
		{"by default the thing is left out", "", "done", "partial", "[a! c!]", 2},
		{"left out without another try", `{"retry":0,"on_error":"skip"}`, "done", "partial", "[a! c!]", 1},
		{"the run ends", `{"retry":0,"on_error":"stop"}`, "failed", "unexpected", "workflow_result_gone", 1},
		{"the fallback is used", `{"retry":0,"on_error":"value","value":{"t":"none"}}`, "done", "partial", "[a! none c!]", 1},
		{"the error goes its own way", `{"retry":3,"on_error":"branch"}`, "done", "partial", "[a! c!]", 4},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := newRig(t)
			nodes, wires := listOf("a bad c")+","+workWith(c.policy)+","+showZ, []string{"l.l>b.t", "b.t>z.v"}
			if strings.Contains(c.policy, "branch") {
				nodes, wires = nodes+`,{"id":"e","type":"show@1"}`, append(wires, "b.error>e.v")
			}
			v := r.reaches(t, r.start(t, r.add(t, nodes, wires...), StartOptions{}), c.state)
			if v.Code != c.code || r.b.count("work bad") != c.tries || len(v.Errors) != 1 || v.Errors[0].Item != 1 || v.Errors[0].Attempts != c.tries {
				t.Errorf("%+v, %d tries", v, r.b.count("work bad"))
			}
			if got := r.said(t, v.ID, "z", ResultPort); got != c.want {
				t.Error(got)
			}
			if strings.Contains(c.policy, "branch") {
				if got := r.said(t, v.ID, "e", ResultPort); got != "["+messages["unexpected"]+"]" {
					t.Error(got)
				}
			}
			if c.state == "failed" && r.b.count("work c") != 0 {
				t.Error("the run went on")
			}
		})
	}
}

func TestErrorsThatPass(t *testing.T) {
	r := newRig(t)
	r.b.flaky = 1
	id := r.add(t, `{"id":"a","type":"text@1"},`+workB+","+showZ, "a.t>b.t", "b.t>z.v")
	v := r.do(t, id, StartOptions{Form: map[string]json.RawMessage{"a": text("x")}})
	if v.Code != "" || r.b.count("work") != 2 {
		t.Error(v.Code, r.b.ran)
	}
	v = r.reaches(t, r.start(t, id, StartOptions{Form: map[string]json.RawMessage{"a": text("panic")}}), "failed")
	if v.Code != "unexpected" || v.node("z").Reason != GapFailed {
		t.Errorf("%+v", v)
	}
	// Going on after the end tries again only what failed.
	l := r.add(t, listOf("p q")+","+workWith(`{"retry":0}`)+","+showZ, "l.l>b.t", "b.t>z.v")
	r.b.flaky = 1
	v = r.do(t, l, StartOptions{})
	if got := r.said(t, v.ID, "z", ResultPort); got != "[q!]" || v.Code != "partial" {
		t.Fatal(got, v.Code)
	}
	if err := r.Resume(t.Context(), v.ID); err != nil {
		t.Fatal(err)
	}
	for v.Code != "" || v.State != "done" {
		v = r.reaches(t, v.ID, "done")
	}
	if got := r.said(t, v.ID, "z", ResultPort); got != "[p! q!]" || r.b.count("work q") != 1 {
		t.Error(got, r.b.ran)
	}
	if err := r.Resume(t.Context(), v.ID); !errors.Is(err, ErrRunState) {
		t.Error(err)
	}
}

func TestTimeLimit(t *testing.T) {
	r := newRig(t)
	id := r.add(t, `{"id":"a","type":"text@1"},{"id":"s","type":"slow@1","run":{"retry":0,"timeout_s":1}},`+showZ, "a.t>s.t", "s.t>z.v")
	if v := r.reaches(t, r.start(t, id, StartOptions{}), "failed"); v.Code != "timeout" {
		t.Error(v.Code)
	}
}

func TestCancelAndHeavyWork(t *testing.T) {
	r := newRig(t)
	id := r.add(t, listOf("x y")+`,{"id":"s","type":"slow@1"},`+showZ, "l.l>s.t", "s.t>z.v")
	first, second := r.start(t, id, StartOptions{}), r.start(t, id, StartOptions{})
	<-r.b.started
	r.b.hold <- struct{}{}
	<-r.b.started // the second thing is at work
	if err := r.Cancel(t.Context(), first); err != nil {
		t.Fatal(err)
	}
	v := r.reaches(t, first, "cancelled")
	if n := v.node("s"); n.State != "waiting" || v.node("z").State != "" {
		t.Errorf("%+v", v.Nodes)
	}
	// The next run takes over what was finished.
	<-r.b.started
	r.b.hold <- struct{}{}
	r.reaches(t, second, "done")
	if got := r.said(t, second, "z", ResultPort); got != "[x y]" || r.b.count("slow") != 3 || r.b.clash {
		t.Error(got, r.b.ran, r.b.clash)
	}
	if err := r.Cancel(t.Context(), first); !errors.Is(err, ErrRunState) {
		t.Error(err)
	}
}

func TestHeavyWorkWaitsForTheSharedSlot(t *testing.T) {
	r := newRig(t)
	release, err := r.o.Heavy.Take(t.Context()) // for example a document being translated
	if err != nil {
		t.Fatal(err)
	}
	r.b.hold <- struct{}{}
	run := r.start(t, r.add(t, `{"id":"a","type":"text@1"},{"id":"s","type":"slow@1"},`+showZ, "a.t>s.t", "s.t>z.v"), StartOptions{})
	time.Sleep(30 * time.Millisecond)
	if r.b.count("slow") != 0 {
		t.Fatal("two heavy tasks at once")
	}
	release()
	r.reaches(t, run, "done")
}

func TestARunGoesOnAfterARestart(t *testing.T) {
	r := newRig(t)
	id := r.add(t, listOf("x y")+`,{"id":"b","type":"work@1","run":{"always":true}},{"id":"s","type":"slow@1"},`+showZ, "l.l>b.t", "b.t>s.t", "s.t>z.v")
	run := r.start(t, id, StartOptions{})
	<-r.b.started
	r.b.hold <- struct{}{}
	<-r.b.started
	r.Close()
	r.open(t)
	r.reaches(t, run, "interrupted")
	if err := r.Resume(t.Context(), run); err != nil {
		t.Fatal(err)
	}
	<-r.b.started
	r.b.hold <- struct{}{}
	r.reaches(t, run, "done")
	// Also a node that always runs again does so only in another run.
	if got := r.said(t, run, "z", ResultPort); got != "[x! y!]" || r.b.count("work") != 2 || r.b.count("slow") != 3 {
		t.Error(got, r.b.ran)
	}
}

func asking(t *testing.T, r *rig, late string) string {
	return r.add(t, `{"id":"a","type":"text@1","params":{"v":"draft"}},{"id":"q","type":"ask@1","params":{"late":"`+late+`"}},{"id":"s","type":"work@1"},{"id":"o","type":"work@1"},{"id":"j","type":"join@1"},`+showZ,
		"a.t>q.v", "q.o>s.t", "a.t>o.t", "s.t>j.t_1", "o.t>j.t_2", "j.t>z.v")
}

func note(ok bool, value *Value) Reply {
	return Reply{OK: ok, Value: value, Fields: map[string]json.RawMessage{"f": text("ghi")}}
}

func TestWaitingForThePerson(t *testing.T) {
	r := newRig(t)
	id := asking(t, r, "")
	run := r.start(t, id, StartOptions{})
	v := r.reaches(t, run, "waiting_confirm")
	// The other branch is done; what needs both does not run with half of its input.
	if v.node("q").State != "asking" || v.node("s").State != "waiting" || v.node("o").State != "done" || v.node("j").State != "waiting" || r.b.count("join") != 0 {
		t.Fatalf("%+v", v.Nodes)
	}
	r.Close()
	r.open(t) // the question outlives the app
	q, err := r.Questions(t.Context(), "")
	if err != nil || len(q) != 1 || q[0].Node != "q" || q[0].Question != "Đúng chưa?" || q[0].Type != "text" || q[0].Value.Text() != "draft" {
		t.Fatalf("%+v %v", q, err)
	}
	better := TextValue("final")
	number := NumberValue(1)
	for code, reply := range map[string]Reply{"answer_missing": {OK: true}, "answer_invalid": note(true, &number)} {
		if err := r.Answer(t.Context(), run, "q", 0, reply); err == nil || asFailure(err).Code != code {
			t.Errorf("%s: %v", code, err)
		}
	}
	if err := r.Answer(t.Context(), run, "q", 0, note(true, &better)); err != nil {
		t.Fatal(err)
	}
	r.reaches(t, run, "done")
	if got := r.said(t, run, "z", ResultPort); got != "final! draft!" || r.b.count("work draft") != 1 {
		t.Error(got, r.b.ran)
	}
	if err := r.Answer(t.Context(), run, "q", 0, note(true, nil)); !errors.Is(err, ErrNotAsked) {
		t.Error(err)
	}
	// The same question about the same text is not asked twice in this workflow, but it is in another one.
	if v := r.do(t, id, StartOptions{}); v.node("q").State != "cached" {
		t.Errorf("%+v", v.node("q"))
	}
	other := r.start(t, asking(t, r, ""), StartOptions{})
	r.reaches(t, other, "waiting_confirm")
	if err := r.Answer(t.Context(), other, "q", 0, note(false, nil)); err != nil {
		t.Fatal(err)
	}
	if v := r.reaches(t, other, "failed"); v.Code != "rejected" {
		t.Error(v.Code)
	}
	// After a "no" the person can look at it again.
	if err := r.Resume(t.Context(), other); err != nil {
		t.Fatal(err)
	}
	r.reaches(t, other, "waiting_confirm")
	if err := r.Cancel(t.Context(), other); err != nil {
		t.Fatal(err)
	}
	r.reaches(t, other, "cancelled")
	if err := r.Answer(t.Context(), other, "q", 0, note(true, nil)); !errors.Is(err, ErrNotAsked) {
		t.Error(err)
	}
}

func TestAnAnswerWhileTheRunGoesOn(t *testing.T) {
	r := newRig(t)
	id := r.add(t, `{"id":"a","type":"text@1"},{"id":"q","type":"ask@1"},{"id":"s","type":"slow@1"},`+showZ+`,{"id":"y","type":"show@1"}`, "a.t>q.v", "a.t>s.t", "q.o>z.v", "s.t>y.v")
	run := r.start(t, id, StartOptions{})
	<-r.b.started
	if err := r.Answer(t.Context(), run, "q", 0, note(true, nil)); err != nil {
		t.Fatal(err)
	}
	r.b.hold <- struct{}{}
	if v := r.reaches(t, run, "done"); v.node("z").Done != 1 || r.b.count("slow") != 1 {
		t.Errorf("%+v", v.Nodes)
	}
}

func TestNobodyAnswers(t *testing.T) {
	r := newRig(t)
	if run := r.start(t, asking(t, r, LateUse), StartOptions{}); r.reaches(t, run, "done").Code != "" {
		t.Error("the present value was not used")
	}
	if v := r.reaches(t, r.start(t, asking(t, r, LateStop), StartOptions{}), "failed"); v.Code != "rejected" {
		t.Error(v.Code)
	}
}

func TestResultsAreUsedAgain(t *testing.T) {
	r := newRig(t)
	id := r.add(t, listOf("x y")+","+workB+","+showZ, "l.l>b.t", "b.t>z.v")
	r.do(t, id, StartOptions{})
	if v := r.do(t, id, StartOptions{}); v.node("b").State != "cached" || r.b.count("work") != 2 {
		t.Error("an unchanged node ran again", v.node("b"), r.b.ran)
	}
	one := 1
	v := r.do(t, id, StartOptions{Again: []Again{{Node: "b", Item: &one}}})
	if got := r.said(t, v.ID, "z", ResultPort); got != "[x! y!!]" || r.b.count("work") != 3 {
		t.Error("another one", got, r.b.ran)
	}
	v = r.do(t, id, StartOptions{}) // the new one stays
	if got := r.said(t, v.ID, "z", ResultPort); got != "[x! y!!]" || r.b.count("work") != 3 {
		t.Error(got, r.b.ran)
	}
	w, err := r.Get(t.Context(), id, 0)
	if err != nil {
		t.Fatal(err)
	}
	w.Nodes[0].Params["v"] = text("x new")
	if w, err = r.Save(t.Context(), w); err != nil {
		t.Fatal(err)
	}
	if v = r.do(t, id, StartOptions{}); r.said(t, v.ID, "z", ResultPort) != "[x! new!]" || r.b.count("work") != 4 {
		t.Error("only the changed thing is new", r.b.ran)
	}
	w.Nodes[1].Params = map[string]json.RawMessage{"n": must(2)}
	if w, err = r.Save(t.Context(), w); err != nil {
		t.Fatal(err)
	}
	if r.do(t, id, StartOptions{}); r.b.count("work") != 6 {
		t.Error("another setting needs another result", r.b.ran)
	}
	w.Nodes[1].Run = &Policy{Always: true}
	if _, err = r.Save(t.Context(), w); err != nil {
		t.Fatal(err)
	}
	if r.do(t, id, StartOptions{}); r.b.count("work") != 8 {
		t.Error("always run again", r.b.ran)
	}
}

func TestAnotherModelNeedsAnotherResult(t *testing.T) {
	r := newRig(t)
	id := r.add(t, listOf("x")+`,{"id":"m","type":"think@1"},`+workB+","+showZ, "l.l>m.t", "m.t>b.t", "b.t>z.v")
	picked := r.add(t, listOf("x")+`,{"id":"m","type":"think@1","params":{"model":"own"}},`+showZ, "l.l>m.t", "m.t>z.v")
	for _, c := range []struct {
		usual         string
		think, picked int
	}{{"small", 1, 1}, {"small", 1, 1}, {"large", 2, 1}, {"small", 2, 1}} {
		r.usual.Store(c.usual)
		r.do(t, id, StartOptions{})
		usual := r.b.count("think ")
		r.do(t, picked, StartOptions{})
		if usual != c.think || r.b.count("think own") != c.picked || r.b.count("work") != 1 {
			t.Error(c, r.b.ran)
		}
	}
}

func TestPinnedNodesDoNotRun(t *testing.T) {
	r := newRig(t)
	id := r.add(t, tA+","+workB+","+showZ, "a.t>b.t", "b.t>z.v")
	form := func(s string) StartOptions { return StartOptions{Form: map[string]json.RawMessage{"a": text(s)}} }
	v := r.do(t, id, form("x"))
	if err := r.Pin(t.Context(), v.ID, "b"); err != nil {
		t.Fatal(err)
	}
	v = r.do(t, id, form("other"))
	if got := r.said(t, v.ID, "z", ResultPort); got != "x!" || v.node("b").State != "pinned" || v.node("a").State != "" {
		t.Errorf("%s %+v", got, v.Nodes)
	}
	if err := r.Unpin(t.Context(), id, "b"); err != nil {
		t.Fatal(err)
	}
	v = r.do(t, id, form("other"))
	if got := r.said(t, v.ID, "z", ResultPort); got != "other!" {
		t.Error(got)
	}
}

func (r *rig) files(t *testing.T) int {
	t.Helper()
	l, err := filepath.Glob(filepath.Join(r.store.Dir, filesDir, "*", "*"))
	if err != nil {
		t.Fatal(err)
	}
	return len(l)
}

func TestMakingRoom(t *testing.T) {
	r := newRig(t)
	id := r.add(t, tA+","+workB+","+showZ, "a.t>b.t", "b.t>z.v")
	big := func(c string) StartOptions {
		return StartOptions{Form: map[string]json.RawMessage{"a": text(strings.Repeat(c, inlineBytes))}}
	}
	first := r.do(t, id, big("p"))
	if n := r.files(t); n != 3 {
		t.Fatal(n, "files")
	}
	asked := r.start(t, asking(t, r, ""), StartOptions{})
	r.reaches(t, asked, "waiting_confirm")
	r.keep.Store(5 * inlineBytes) // room for one run and a half
	second := r.do(t, id, big("q"))
	if got := r.said(t, first.ID, "a", "t"); got != "workflow_result_gone" {
		t.Error("the oldest result is still there")
	}
	if got := r.said(t, second.ID, "z", ResultPort); len(got) != inlineBytes+1 {
		t.Error("the newest result is gone")
	}
	if got := r.said(t, asked, "o", "t"); got != "draft!" {
		t.Error("an unfinished run lost a result", got)
	}
	if n := r.files(t); n >= 6 {
		t.Error(n, "files are left")
	}
	before := r.b.count("text")
	if r.do(t, id, big("p")); r.b.count("text") != before+2 { // once to check the form, once in the run
		t.Error("a removed result was used")
	}
	// A damaged file counts as no result.
	l, _ := filepath.Glob(filepath.Join(r.store.Dir, filesDir, "*", "*"))
	for _, f := range l {
		if err := os.WriteFile(f, []byte("{}"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	v := r.do(t, id, big("p"))
	if got := r.said(t, v.ID, "z", ResultPort); len(got) != inlineBytes+2 { // made new, as the second result for this input
		t.Error("a damaged result was used", len(got))
	}
	// Deleting takes everything along.
	if err := r.Delete(t.Context(), id); err != nil {
		t.Fatal(err)
	}
	if n := r.files(t); n != 0 {
		t.Error(n, "files are left")
	}
	if _, err := r.View(t.Context(), v.ID); !errors.Is(err, ErrNoRun) {
		t.Error(err)
	}
}

func TestStart(t *testing.T) {
	r := newRig(t)
	broken := r.add(t, workB)
	if _, problems, err := r.Start(t.Context(), broken, StartOptions{}); !errors.Is(err, ErrProblems) || len(problems) != 1 {
		t.Error(problems, err)
	}
	id := r.add(t, tA+","+workB+`,{"id":"c","type":"work@1"},`+showZ, "a.t>b.t", "b.t>c.t", "c.t>z.v")
	for _, form := range []map[string]json.RawMessage{{"a": must(5)}, {"b": text("x")}, {"gone": text("x")}} {
		if _, problems, err := r.Start(t.Context(), id, StartOptions{Form: form}); !errors.Is(err, ErrProblems) || len(problems) != 1 {
			t.Error(form, problems, err)
		}
	}
	v := r.do(t, id, StartOptions{Until: "b"})
	if len(v.Nodes) != 2 || r.b.count("work") != 1 {
		t.Errorf("%+v", v.Nodes)
	}
	if _, _, err := r.Start(t.Context(), id, StartOptions{Until: "q"}); !errors.Is(err, ErrNoNode) {
		t.Error(err)
	}
}

func TestSwitchedOffAndBypassed(t *testing.T) {
	r := newRig(t)
	for how, want := range map[string]string{Bypass: "x", Off: "-"} {
		id := r.add(t, tA+`,{"id":"b","type":"work@1","disabled":"`+how+`"},{"id":"j","type":"join@1"},`+showZ, "a.t>b.t", "b.t>j.t_1", "a.t>j.t_2", "j.t>z.v")
		v := r.do(t, id, StartOptions{Form: map[string]json.RawMessage{"a": text("x")}})
		if want = strings.TrimPrefix(want+" x", "- "); r.said(t, v.ID, "z", ResultPort) != want {
			t.Error(how, r.said(t, v.ID, "z", ResultPort))
		}
	}
	if r.b.count("work") != 0 {
		t.Error("it ran")
	}
}

func TestSavingAWorkflow(t *testing.T) {
	r := newRig(t)
	id := r.add(t, tA)
	w, err := r.Get(t.Context(), id, 0)
	if err != nil {
		t.Fatal(err)
	}
	w.Name = "Tên mới"
	if _, err := r.Save(t.Context(), w); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Save(t.Context(), w); !errors.Is(err, ErrConflict) {
		t.Error("a change made elsewhere was overwritten", err)
	}
	w.ID = "gone"
	if _, err := r.Save(t.Context(), w); !errors.Is(err, ErrNoWorkflow) {
		t.Error(err)
	}
	if l, err := r.List(t.Context()); err != nil || len(l) != 1 || l[0].Name != "Tên mới" || l[0].Rev != 2 {
		t.Error(l, err)
	}
	if w, err := r.Get(t.Context(), id, 1); err != nil || w.Name != "Thử" {
		t.Error("the earlier version is gone", err)
	}
}

func TestTextsThatGrowAtEveryNode(t *testing.T) {
	r := newRig(t)
	nodes, wires := tA, []string{}
	for i := range 9 { // ten times as long each time
		id, from := "j"+string(rune('0'+i)), "a"
		if i > 0 {
			from = "j" + string(rune('0'+i-1))
		}
		nodes += `,{"id":"` + id + `","type":"join@1"}`
		for n := range 10 {
			wires = append(wires, from+".t>"+id+".t_"+strconv.Itoa(n+1))
		}
	}
	run := r.start(t, r.add(t, nodes, wires...), StartOptions{Form: map[string]json.RawMessage{"a": text("0123456789")}})
	if v := r.reaches(t, run, "failed"); v.Code != "value_too_big" {
		t.Errorf("%+v", v.RunInfo)
	}
}
