package llm_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"localai/internal/llm"
	"localai/internal/llm/llmtest"
)

type notes struct{ list []string }

func (n *notes) Worked(time.Duration) { n.list = append(n.list, "worked") }
func (n *notes) Wait(ctx context.Context) error {
	n.list = append(n.list, "rest")
	return ctx.Err()
}

func TestRestsBeforeTheNextAnswer(t *testing.T) {
	n := &notes{}
	s := &llmtest.Model{Size: 100, Reply: func(llm.Request) (string, error) { n.list = append(n.list, "answer"); return "a", nil }}
	m, release, err := llm.Rested(s, n).Use(t.Context(), llm.Chat)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	r := llm.Request{Messages: []llm.Message{{Role: "user", Content: "a"}}}
	for range 2 {
		if _, err := m.Generate(t.Context(), r, nil); err != nil {
			t.Fatal(err)
		}
	}
	if got := strings.Join(n.list, " "); got != "rest answer worked rest answer worked" {
		t.Error(got)
	}
	ended, end := context.WithCancel(t.Context())
	end()
	if _, err := m.Generate(ended, r, nil); err == nil || strings.Count(strings.Join(n.list, " "), "answer") != 2 {
		t.Error("it answered after the end", n.list)
	}
}
