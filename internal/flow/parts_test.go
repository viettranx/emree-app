package flow

import (
	"encoding/json"
	"testing"
)

func (r *rig) parts(t *testing.T) (n int) {
	t.Helper()
	if err := r.db.QueryRow(`SELECT (SELECT count(*) FROM node_part) + (SELECT count(*) FROM node_work)`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestFinishedPartsSurvive(t *testing.T) {
	r := newRig(t)
	id := r.add(t, tA+`,{"id":"b","type":"long@1"},`+showZ, "a.t>b.t", "b.t>z.v")
	o := StartOptions{Form: map[string]json.RawMessage{"a": text("một hai ba bốn năm")}}
	r.b.allowed = 1
	run := r.start(t, id, o)
	r.reaches(t, run, "failed") // after two tries
	if n := r.parts(t); n != 2 {
		t.Fatal(n, "rows after the first word")
	}
	r.Close()
	r.open(t) // the app was closed and opened again
	r.b.allowed = 2
	if err := r.Resume(t.Context(), run); err != nil {
		t.Fatal(err)
	}
	r.reaches(t, run, "failed")
	if err := r.Remove(t.Context(), run); err != nil {
		t.Fatal(err)
	}
	if n := r.parts(t); n != 0 {
		t.Error(n, "rows are left of a removed run")
	}

	r.b.allowed = 3
	run = r.start(t, id, o)
	r.reaches(t, run, "failed")
	r.b.allowed = 10
	second := r.do(t, id, o) // another run with the same input goes on too
	if got := r.said(t, second.ID, "b", "t"); got != "một hai ba bốn năm" {
		t.Error(got)
	}
	if n := r.b.count("word một"); n != 2 { // once for each of the two beginnings
		t.Error("the first word was written", n, "times")
	}
	if n := r.parts(t); n != 0 {
		t.Error(n, "rows are left beside the result")
	}
	if again := r.do(t, id, StartOptions{Form: o.Form, Again: []Again{{Node: "b"}}}); r.b.count("word một") != 3 || again.State != "done" {
		t.Error("another result was made from the old parts")
	}
}
