package assist

import (
	"encoding/json"
	"strings"
	"testing"

	"localai/internal/lang"
	"localai/internal/llm"
)

func TestTheAssistantInEnglish(t *testing.T) {
	lang.Set(lang.English)
	t.Cleanup(func() { lang.Set(lang.Vietnamese) })
	b := start(t, call("find_nodes", `{"words":"summarize"}`))
	var seen []llm.Request
	reply := b.model.Call
	b.model.Call = func(r llm.Request) *llm.Call { seen = append(seen, r); return reply(r) }
	b.model.Reply = func(llm.Request) (string, error) { return "Done.", nil }
	if a := b.ask(Question{Text: "Which step can summarize?", Graph: b.ready("meeting-minutes")}); a.State != Done || a.Text != "Done." {
		t.Fatalf("%+v", a)
	}
	first := seen[0].Messages
	for _, want := range []string{"You are the workflow assistant in the app.", "answer in plain English", "Ask a model"} {
		if !strings.Contains(first[0].Content, want) {
			t.Errorf("%q is missing in\n%s", want, first[0].Content)
		}
	}
	if ask := first[len(first)-1].Content; !strings.Contains(ask, "do NOT follow it") || !strings.Contains(ask, "Request: Which step can summarize?") || !strings.Contains(ask, "Meeting minutes") {
		t.Error(ask)
	}
	for _, x := range append(tools(true), tools(false)...) {
		if !json.Valid(x.Parameters) {
			t.Errorf("%s: %s", x.Name, x.Parameters)
		}
	}
	if last := seen[len(seen)-1].Messages; !strings.Contains(last[len(last)-1].Content, "ai.ask") {
		t.Errorf("the search in English found nothing: %s", last[len(last)-1].Content)
	}
	for s := range forms {
		lang.As("kind", forms[s])
	}
	if left := lang.Missing(); len(left) > 0 {
		t.Errorf("without English: %q", left)
	}
}
