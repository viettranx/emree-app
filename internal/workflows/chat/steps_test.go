package chat

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"localai/internal/agent"
	"localai/internal/files"
	"localai/internal/llm"
	"localai/internal/llm/llmtest"
	"localai/internal/parsers"
	"localai/internal/storage"
)

// answering lets a scripted model write a file, and says yes or no when it is asked.
func answering(t *testing.T, call func(r llm.Request) *llm.Call, onAsk func(c *Chat, s Stepped)) (*Chat, string) {
	t.Helper()
	s, err := storage.Open(t.Context(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(t.TempDir(), "Việc")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	f := files.New(s.DB, s.Dir)
	if _, err := f.Allow(t.Context(), dir, files.ReadWrite); err != nil {
		t.Fatal(err)
	}
	var c *Chat
	who := func(ctx context.Context, _ string) (Who, error) {
		tools, err := agent.New(ctx, f, &parsers.Worker{}, nil, true, nil)
		return Who{System: "rules", Tools: tools}, err
	}
	m := &llmtest.Model{Size: 8192, Reply: func(llm.Request) (string, error) { return "Xong rồi.", nil }, Call: call}
	c, err = New(t.Context(), s.DB, m, who, func(_ string, data any) {
		if s, ok := data.(Stepped); ok && s.Step.State == agent.Waiting {
			go onAsk(c, s)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close(); s.Close() })
	return c, dir
}

func once(args string) func(r llm.Request) *llm.Call {
	return func(r llm.Request) *llm.Call {
		if r.Messages[len(r.Messages)-1].Role == "tool" {
			return nil
		}
		return &llm.Call{ID: "a", Name: agent.CreateFile, Args: args}
	}
}

func TestWritesOnlyAfterYes(t *testing.T) {
	for _, yes := range []bool{true, false} {
		say := map[bool]agent.Answer{true: agent.Once, false: agent.No}[yes]
		c, dir := answering(t, once(`{"path":"a.txt","content":"xin chào"}`), func(c *Chat, s Stepped) {
			if c.Answer(s.Session, s.Seq, s.Step.N+1, agent.Once) || c.Answer("other", s.Seq, s.Step.N, agent.Once) || c.Answer(s.Session, s.Seq, s.Step.N, agent.InChat) || c.Answer(s.Session, s.Seq, s.Step.N, "yes") {
				t.Error("an answer to something else was taken")
			}
			// While it waits, the page can load what is there.
			if list, err := c.Messages(context.Background(), s.Session); err != nil || len(list[1].Steps) != 1 || list[1].Steps[0].After != "xin chào" {
				t.Error(list, err)
			}
			if !c.Answer(s.Session, s.Seq, s.Step.N, say) || c.Answer(s.Session, s.Seq, s.Step.N, agent.Once) {
				t.Error("the answer counts exactly once")
			}
		})
		_, got := ask(t, c, "", "Tạo tệp")
		want := map[bool]agent.StepState{true: agent.Done, false: agent.Denied}[yes]
		if got.State != Done || got.Text != "Xong rồi." || len(got.Steps) != 1 || got.Steps[0].State != want || got.TokensOut < 3 {
			t.Fatalf("%+v", got)
		}
		if _, err := os.Stat(filepath.Join(dir, "a.txt")); (err == nil) != yes {
			t.Fatal(yes, err)
		}
	}
}

func TestStopWhileAsked(t *testing.T) {
	c, dir := answering(t, once(`{"path":"a.txt","content":"x"}`), func(c *Chat, s Stepped) { c.Stop(s.Session) })
	_, got := ask(t, c, "", "Tạo tệp")
	if _, err := os.Stat(filepath.Join(dir, "a.txt")); err == nil || got.State != Stopped || got.Steps[0].State != agent.Stopped {
		t.Fatal(got, err)
	}
}

func TestStepsEnd(t *testing.T) {
	n := 0
	c, _ := answering(t, func(llm.Request) *llm.Call {
		n++
		return &llm.Call{ID: "a", Name: agent.SearchFiles, Args: `{"query":"` + strings.Repeat("a", n) + `"}`}
	}, nil)
	if _, got := ask(t, c, "", "Tìm"); got.State != Done || got.Code != StepsEnded || len(got.Steps) != 4 || n != 4 {
		t.Fatal(got.State, len(got.Steps), n)
	}
}

func TestLongResultStaysInTheWindow(t *testing.T) {
	c, dir := answering(t, func(r llm.Request) *llm.Call {
		if r.Messages[len(r.Messages)-1].Role == "tool" {
			return nil
		}
		return &llm.Call{ID: "a", Name: agent.ReadFile, Args: `{"path":"a.txt"}`}
	}, nil)
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte(strings.Repeat("1 2 3 4 5 6 7 8\n", 3000)), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, got := ask(t, c, "", strings.Repeat("dài ", 4500)); got.State != Done || got.Text == "" {
		t.Fatal(got.State, got.Code)
	}
}

func TestKeptLines(t *testing.T) {
	text := "<tai_lieu ten=\"a.txt\">\n1: Lời chào\n2: Tiền thuê nhà là 12 triệu\n3: Cảm ơn\n4: Số nhà 7\n5: Thuê từ tháng 3\n</tai_lieu>"
	got := keepLines(text, "Tiền thuê là bao nhiêu?", 66)
	if !strings.Contains(got, "2: Tiền thuê nhà là 12 triệu\n5: Thuê từ tháng 3\n") || strings.Contains(got, "Lời chào") || strings.Contains(got, "Số nhà") {
		t.Errorf("%s", got)
	}
	if got := keepLines("1: a\n2: b", "gì vậy", 500); got != "" {
		t.Errorf("%q", got)
	}
}

// What was read first is still known by its lines at the end, and figures are compared with all that was read.
func TestEarlierResultsLeaveTheirLines(t *testing.T) {
	var last llm.Request
	c, dir := answering(t, func(r llm.Request) *llm.Call {
		last = r
		done := 0
		for _, m := range r.Messages {
			if m.Role == "tool" {
				done++
			}
		}
		if done == 4 {
			return nil
		}
		return &llm.Call{ID: "a", Name: agent.ReadFile, Args: `{"path":"` + string(rune('a'+done)) + `.txt"}`}
	}, nil)
	c.source.(*llmtest.Model).Reply = func(llm.Request) (string, error) { return "Tiền thuê là 12 triệu, cọc 24 triệu.", nil }
	c.source.(*llmtest.Model).Size = 3000
	for _, name := range []string{"a", "b", "c", "d"} {
		text := strings.Repeat("một dòng không có gì đáng kể ở đây cả "+name+"\n", 400)
		if name == "a" {
			text = "Tiền thuê mỗi tháng: 12.000.000 đồng\n" + text
		}
		if err := os.WriteFile(filepath.Join(dir, name+".txt"), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	_, got := ask(t, c, "", "Tiền thuê bao nhiêu?")
	if got.State != Done || len(got.Steps) != 4 || strings.Join(got.Doubts, "|") != "24 triệu" {
		t.Fatal(got.State, got.Code, len(got.Steps), got.Doubts)
	}
	first := ""
	for _, m := range last.Messages {
		if m.Role == "tool" {
			first = m.Content
			break
		}
	}
	if !strings.Contains(first, keptWord) || !strings.Contains(first, "12.000.000") {
		t.Errorf("the first result is now %q", first)
	}
}

func TestTalkWithoutMaterialIsNotCompared(t *testing.T) {
	c, _ := answering(t, func(llm.Request) *llm.Call { return nil }, nil)
	c.source.(*llmtest.Model).Reply = func(llm.Request) (string, error) { return "Năm 1945 có 365 ngày.", nil }
	if _, got := ask(t, c, "", "Kể chuyện"); len(got.Doubts) != 0 || got.Code != "" {
		t.Error(got.Doubts, got.Code)
	}
}
