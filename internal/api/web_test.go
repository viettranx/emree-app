package api

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"localai/internal/agent"
	"localai/internal/bots"
	"localai/internal/llm"
	"localai/internal/llm/llmtest"
	"localai/internal/workflows/chat"
)

func TestNothingIsSentBeforeThePersonAllowsIt(t *testing.T) {
	d := &desktop{quit: make(chan struct{})}
	c := New(filepath.Join(t.TempDir(), "LocalAI"))
	c.System = d
	m := &llmtest.Model{Size: 8192, Reply: func(llm.Request) (string, error) { return "Mình chưa tìm trên web [1].", nil }}
	m.Call = func(r llm.Request) *llm.Call {
		if r.Messages[len(r.Messages)-1].Role == "tool" || len(r.Tools) == 0 {
			return nil
		}
		return &llm.Call{Name: agent.WebSearch, Args: `{"query":"RTX 5070"}`}
	}
	c.Models = m
	c.Open(t.Context())
	defer c.Close()
	s, w := NewChatService(c), NewWebService(c)
	if g := s.GetWeb(t.Context(), ""); !g.OK || g.Data.On {
		t.Fatalf("%+v", g)
	}
	at := s.SendMessage(t.Context(), "", "assistant", "RTX 5070 có gì mới?", false, false, nil)
	if !at.OK {
		t.Fatal(at.Error)
	}
	last := func(ready func(chat.Message) bool) chat.Message {
		t.Helper()
		for range 400 {
			if l := s.GetMessages(t.Context(), at.Data.Session); l.OK && ready(l.Data[len(l.Data)-1]) {
				return l.Data[len(l.Data)-1]
			}
			time.Sleep(5 * time.Millisecond)
		}
		t.Fatal("nothing happened")
		return chat.Message{}
	}
	quiet := func() {
		t.Helper()
		if l := NewPrivacyService(c).GetNetLedger(t.Context()); !l.OK || len(l.Data) != 0 {
			t.Errorf("there was a request: %+v", l)
		}
	}
	got := last(func(m chat.Message) bool { return len(m.Steps) == 1 && m.Steps[0].State == agent.Waiting })
	if got.Steps[0].Query != "RTX 5070" || got.Steps[0].Reason != agent.ReasonOff {
		t.Errorf("%+v", got.Steps[0])
	}
	quiet()
	if r := s.AnswerStep(at.Data.Session, at.Data.Seq, 1, agent.No); !r.OK || !r.Data {
		t.Fatalf("%+v", r)
	}
	got = last(func(m chat.Message) bool { return m.State == chat.Done })
	if got.Steps[0].State != agent.Denied || got.Text != "Mình chưa tìm trên web." || len(got.Sources) != 0 {
		t.Errorf("%+v", got)
	}
	quiet()
	if r := s.OpenSource(t.Context(), at.Data.Session, at.Data.Seq, 1); r.OK || r.Error.Code != "source_gone" || d.opened != "" {
		t.Errorf("%+v", r)
	}
	// The key never comes back, and the lists answer with codes the page knows.
	if r := w.SetKey("tavily", "tvly-secret"); !r.OK {
		t.Fatal(r.Error)
	}
	all := w.GetWebAccess(t.Context())
	if b, _ := json.Marshal(all); !all.OK || strings.Contains(string(b), "secret") || !all.Data.Sources[2].HasKey || len(all.Data.Groups) != 4 {
		t.Errorf("%+v", all)
	}
	if r := w.AllowSite(t.Context(), "192.168.1.1", false); r.OK || r.Error.Code != "site_local" {
		t.Errorf("%+v", r)
	}
	if err := c.web.Keys().RemoveAll(); err != nil {
		t.Fatal(err)
	}
	// Without the setting, and for an assistant that is only there to talk, there is no web.
	web := func(b bots.Bot) bool {
		tools, _, err := c.tools(t.Context(), b)
		if err != nil {
			t.Fatal(err)
		}
		return tools.HasWeb()
	}
	if !web(bots.Bot{Access: bots.Read}) || web(bots.Bot{Access: bots.None}) {
		t.Error("the web does not follow the rights of the assistant")
	}
	if r := NewSettingsService(c).Set(t.Context(), "web.enabled", false); !r.OK || web(bots.Bot{Access: bots.Write}) {
		t.Error("the web is offered although it is off")
	}
}
