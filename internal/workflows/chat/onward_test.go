package chat

import (
	"context"
	"errors"
	"strings"
	"testing"

	"localai/internal/llm"
	"localai/internal/llm/llmtest"
)

func joined(old string, pieces ...string) string {
	j := newJoiner(old)
	out := j.kept
	for _, p := range pieces {
		out += j.add(p)
	}
	return out + j.end()
}

func TestTheEndOfAnAnswerIsJoined(t *testing.T) {
	table := "## Việc\n\n| Ban | Việc |\n|---|---|\n| A | Đặt chỗ |\n| B | Viết kịch b"
	for name, x := range map[string]struct {
		old    string
		pieces []string
		want   string
	}{
		"a row":            {table, []string{"| B ", "| Viết kịch bản |\n| C | Quà |"}, "## Việc\n\n| Ban | Việc |\n|---|---|\n| A | Đặt chỗ |\n| B | Viết kịch bản |\n| C | Quà |"},
		"the head again":   {table, []string{"| Ban | Vi", "ệc |\n|---|---|\n| A | Đặt chỗ |\n| B", " | Hát |"}, "## Việc\n\n| Ban | Việc |\n|---|---|\n| A | Đặt chỗ |\n| B | Hát |"},
		"after the table":  {table, []string{"Hết bảng."}, "## Việc\n\n| Ban | Việc |\n|---|---|\n| A | Đặt chỗ |\n\nHết bảng."},
		"one line":         {"Câu một. Câu hai bị dở", []string{" Câu", " hai trọn vẹn."}, "Câu một. Câu hai trọn vẹn."},
		"no sentence":      {"một hai b", []string{"ba bốn"}, "một hai ba bốn"},
		"a new paragraph":  {"Đoạn một.\n\nĐoạn h", []string{"Đoạn hai."}, "Đoạn một.\n\nĐoạn hai."},
		"open code":        {"```go\na := 1\nb :", []string{"```", "go\nb := 2\n```"}, "```go\na := 1\nb := 2\n```"},
		"a line of dashes": {"Hết.\n\n---", []string{"## Tiếp"}, "Hết.\n\n---\n## Tiếp"},
		"the wish again":   {"Hết.\n- Một nử", []string{"Dòng đang viết", " dở là: - Một nử\n- Một nửa"}, "Hết.\n- Một nửa"},
		"nothing new":      {"Đoạn một.\nĐoạn h", []string{"Đoạn một."}, "Đoạn một."},
	} {
		if got := joined(x.old, x.pieces...); got != x.want {
			t.Errorf("%s:\n%q\nwant\n%q", name, got, x.want)
		}
	}
}

// cutting writes only so many words as it may, and says so.
type cutting struct{ *llmtest.Model }

func (m cutting) Generate(ctx context.Context, r llm.Request, on func(llm.Piece)) (llm.Answer, error) {
	a, err := m.Model.Generate(ctx, r, func(llm.Piece) {})
	if words := strings.SplitAfter(a.Text, " "); len(words) > r.MaxTokens {
		a.Text, a.AnswerTokens, a.Stop = strings.Join(words[:r.MaxTokens], ""), r.MaxTokens, llm.StopLength
	}
	if a.Text != "" {
		on(llm.Piece{Text: a.Text})
	}
	return a, err
}
func (m cutting) Use(ctx context.Context, role llm.Role) (llm.Model, func(), error) {
	_, release, err := m.Model.Use(ctx, role)
	return m, release, err
}

func TestAnAnswerUsesTheFreeRoom(t *testing.T) {
	m := &llmtest.Model{Size: 8192, Reply: func(llm.Request) (string, error) { return strings.Repeat("chữ ", 4000), nil }}
	c, _ := open(t, m)
	c.source = cutting{m}
	at, got := ask(t, c, "", strings.Repeat("hỏi ", 700))
	if got.State != Done {
		t.Fatalf("%s after %d tokens", got.State, got.TokensOut)
	}
	ask(t, c, at.Session, "Sửa phần đầu")
	if n := len(m.Asked[1].Messages); n != 4 {
		t.Fatal("the long answer is out of sight at the next question", n)
	}
	for window, want := range map[int]int{4096: 1024, 8192: 1365, 65536: 8192} {
		_, room := llm.Share(window)
		if got := longestAfter(window, room); got != want {
			t.Errorf("a full window of %d leaves %d, want %d", window, got, want)
		}
	}
}

func TestACutAnswerGoesOn(t *testing.T) {
	replies := []string{strings.Repeat("Một câu dài.\n", 4500), "Một câu dài.\nPhần kết."}
	m := &llmtest.Model{Size: 8192, Reply: func(llm.Request) (string, error) {
		r := replies[0]
		replies = replies[1:]
		return r, nil
	}}
	c, p := open(t, m)
	c.source = cutting{m}
	at, cut := ask(t, c, "", "Viết kế hoạch")
	if cut.State != Cut {
		t.Fatal(cut.State)
	}
	clear(p.text)
	if _, err := c.Continue(t.Context(), at.Session); err != nil {
		t.Fatal(err)
	}
	c.wait()
	list, err := c.Messages(t.Context(), at.Session)
	if err != nil || len(list) != 2 {
		t.Fatal(len(list), err)
	}
	got := list[1]
	if got.State != Done || !strings.HasPrefix(got.Text, cut.Text[:len(cut.Text)-20]) || !strings.HasSuffix(got.Text, "dài.\nPhần kết.") {
		t.Fatalf("%s …%q", got.State, got.Text[len(got.Text)-60:])
	}
	if p.text[2] != got.Text {
		t.Error("the page saw something else")
	}
	if got.TokensOut <= cut.TokensOut || got.TokensIn != cut.TokensIn {
		t.Error("tokens", got.TokensIn, got.TokensOut)
	}
	if last := m.Asked[1].Messages; last[len(last)-2].Role != "assistant" || m.Asked[1].Think {
		t.Error("asked in another way")
	}
	if _, err := c.Continue(t.Context(), at.Session); !errors.Is(err, ErrNoSession) {
		t.Error("a complete answer went on", err)
	}
}

func TestAFailedContinuationCostsNothing(t *testing.T) {
	fail := false
	m := &llmtest.Model{Size: 8192, Reply: func(llm.Request) (string, error) {
		if fail {
			return "", llm.ErrEngine
		}
		return strings.Repeat("Một câu dài.\n", 4500), nil
	}}
	c, _ := open(t, m)
	c.source = cutting{m}
	at, cut := ask(t, c, "", "Viết kế hoạch")
	fail = true
	if _, err := c.Continue(t.Context(), at.Session); err != nil {
		t.Fatal(err)
	}
	c.wait()
	if list, err := c.Messages(t.Context(), at.Session); err != nil || list[1].State != Cut || list[1].Text != cut.Text {
		t.Fatal(list[1].State, err)
	}
}
