package api

import (
	"path/filepath"
	"slices"
	"testing"
	"time"

	"localai/internal/flow/assist"
	"localai/internal/llm"
	"localai/internal/llm/llmtest"
)

func TestTheAssistantOnlyMakesADraft(t *testing.T) {
	d := &desktop{}
	c := New(filepath.Join(t.TempDir(), "LocalAI"))
	c.System = d
	called := false
	c.Models = &llmtest.Model{Size: 8192, Reply: func(llm.Request) (string, error) { return "Xong rồi.", nil }, Call: func(llm.Request) *llm.Call {
		if called {
			return nil
		}
		called = true
		return &llm.Call{ID: "a", Name: "change_node", Args: `{"node":"minutes","title":"Biên bản tiếng Việt"}`}
	}}
	c.Open(t.Context())
	defer c.Close()
	s := NewWorkflowService(c)
	const id = "meeting-minutes"
	if r := s.AssistantAnswer(id); !r.OK || r.Data != nil {
		t.Fatalf("%+v", r)
	}
	if r := s.AskAssistant(assist.Question{}); r.OK || r.Error.Code != "text_empty" {
		t.Fatalf("%+v", r)
	}
	r := s.AskAssistant(assist.Question{Graph: *s.Get(t.Context(), id, 0).Data.Graph, Text: "Đổi tên kết quả", Run: "gone"})
	if !r.OK {
		t.Fatalf("%+v", r.Error)
	}
	var a *assist.Answer
	for end := time.Now().Add(5 * time.Second); a == nil || a.State == assist.Working; time.Sleep(time.Millisecond) {
		if a = s.AssistantAnswer(id).Data; time.Now().After(end) {
			t.Fatalf("%+v", a)
		}
	}
	if a.ID != r.Data || a.State != assist.Done || len(a.Changes) != 1 || a.Changes[0].Name != "Biên bản tiếng Việt" || a.Draft == nil {
		t.Fatalf("%+v %+v", a, a.Failure)
	}
	for _, n := range s.Get(t.Context(), id, 0).Data.Graph.Nodes {
		if n.Title == "Biên bản tiếng Việt" {
			t.Error("the draft was stored")
		}
	}
	if r := s.StopAssistant(a.ID); !r.OK {
		t.Fatalf("%+v", r.Error)
	}
	a = s.AssistantAnswer(id).Data // it says that it is done a moment before its last event is counted, and stopping waits for that
	c.Close()
	if n := len(slices.DeleteFunc(d.events, func(e string) bool { return e != assistEvent })); n != a.N {
		t.Error(n, "events reached the page, not", a.N) // a whole draft is larger than other events may be
	}
}
