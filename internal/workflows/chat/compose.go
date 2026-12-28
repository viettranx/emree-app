package chat

import (
	"context"
	"slices"
	"strings"
	"time"

	"localai/internal/agent"
	"localai/internal/clock"
	"localai/internal/lang"
	"localai/internal/llm"
)

const (
	steady = 0.3 // temperature when there are tools: with more, small models talk about a call instead of making it
	// mostAnswer is the longest answer in tokens, about fifteen pages. It ends models that repeat themselves.
	mostAnswer = 8192
	patience   = 10 * time.Minute // how long the person may take to allow a change
	cutShort   = "(Kết quả dài quá nên bị cắt ở đây. Hãy đọc ít dòng hơn mỗi lần.)"
	// StepsEnded is the code of a finished answer for which the model would have liked to look further.
	StepsEnded = "steps_ended"
	// NotSearched is the code of a finished answer that says it searched, although nothing was looked up for it.
	NotSearched = "not_searched"
	leftOut     = "(Đã lược bớt cho gọn. Cần thì gọi lại công cụ.)"
)

// compose lets the model answer the last message of history. grown is called after each piece, with true when a step ended.
func (c *Chat) compose(ctx context.Context, a *answer, m *Message, who Who, history []Message, think bool, grown func(now bool)) error {
	role := llm.Chat
	if slices.ContainsFunc(history, func(m Message) bool { return len(m.pictures()) > 0 }) {
		role = llm.Look
	}
	ctx = llm.Prefer(ctx, who.Model)
	out := sender{chat: c, at: a.Started}
	ask := llm.Request{Temperature: temperature, Think: think}
	if who.Tools != nil {
		ask.Tools = who.Tools.List()
		if who.Tools.HasFolders() || who.Tools.HasWeb() {
			ask.Temperature = steady
		}
		if who.Tools.HasFolders() {
			ask.Think = true // small models ask where a file is instead of looking when they do not think first
		}
		defer func() {
			m.Sources = append([]agent.Source{}, who.Tools.Sources()...)
			if slices.ContainsFunc(m.Steps, onWeb) || slices.ContainsFunc(history, func(h Message) bool { return slices.ContainsFunc(h.Steps, onWeb) }) {
				m.Text = references(m.Text, m.Sources)
			}
		}()
	}
	var prompt, work []llm.Message
	var results []string // of the tools, whole: work may only hold parts of them
	question, steps := history[len(history)-1].Text, who.Steps
	globe := who.Tools.Globe(ctx)
	must := globe && asksForWeb(history) // small models talk about looking instead of doing it
	for {
		var got llm.Answer
		pretends := false
		free := 0 // tokens the results may still take
		// The model is given back before a tool runs: waiting for the person must not keep it from other work.
		err := c.with(ctx, role, func(model llm.Model) error {
			m.Model = model.ID()
			longest, room := llm.Share(model.Window())
			if steps == 0 {
				steps = stepsFor(model.Window())
			}
			ask.MaxTokens = longest
			if prompt == nil {
				var err error
				// Results need room. Most answers do not touch the web, so without folders the room is only made when something was used.
				tight := who.Tools != nil && (who.Tools.HasFolders() || len(work) > 0)
				if prompt, m.SeenFrom, err = fit(ctx, model, history, who.System, ask, tight); err != nil {
					return err
				}
			}
			if err := shorten(ctx, model, prompt, work, results, question, ask, room); err != nil {
				return err
			}
			if n := len(m.Steps); n > 0 && m.Steps[n-1].Tool == agent.WebRead && work[len(work)-1].Content != results[n-1] {
				m.Steps[n-1].Cut = true
			}
			ask.Messages, ask.MustCall = slices.Concat(prompt, work), !ask.NoCall && (must || agent.OnlyFound(m.Steps))
			if len(work) == 0 && (who.Tools == nil || !who.Tools.HasFolders()) { // with files and pages the room belongs to them
				n, err := model.Count(ctx, ask)
				if err != nil {
					return err
				}
				ask.MaxTokens = longestAfter(model.Window(), n)
			}
			free = room
			writing, stop := context.WithCancel(ctx)
			defer stop()
			var err error
			got, err = model.Generate(writing, ask, func(p llm.Piece) {
				if pretends {
					return
				}
				m.Text += p.Text
				m.Thinking += p.Thinking
				if globe && !must && !ask.NoCall && !slices.ContainsFunc(m.Steps, looked) && p.Text != "" && saysItSearched(m.Text) {
					pretends = true
					stop()
					return
				}
				out.add(p)
				grown(false)
			})
			if pretends && ctx.Err() == nil {
				return nil
			}
			return err
		})
		out.flush()
		if err != nil {
			return err
		}
		if pretends { // it says that it searched: now it has to
			must, m.Text, m.Thinking = true, "", ""
			continue
		}
		m.Text, m.Thinking = got.Text, got.Thinking
		m.TokensIn, m.TokensOut, m.Speed = got.PromptTokens, m.TokensOut+got.AnswerTokens, got.Speed
		if who.Tools != nil && !ask.NoCall {
			if len(got.Calls) > 0 { // also one that was cut off by the longest answer: the model is told and can write less
				call := got.Calls[0]
				again := len(results) == 0 && !who.Tools.HasFolders() // the earlier messages now have to make room
				left := free / 5                                      // one result must not take the place of the next ones
				if !again {
					left = min(left, free-got.PromptTokens-got.AnswerTokens)
				}
				must = must && call.Name == agent.GetTime // the clock is not what it has to look at
				who.Tools.Fit(left)
				results = append(results, c.step(ctx, a, m, who.Tools, call))
				work = append(work, llm.Message{Role: "assistant", Content: got.Text, Thinking: got.Thinking, Calls: []llm.Call{call}},
					llm.Message{Role: "tool", CallID: call.ID, Content: results[len(results)-1]})
				if again {
					prompt = nil
				}
				grown(true)
				if ctx.Err() != nil {
					return ctx.Err()
				}
				if ask.NoCall = who.Tools.Tired(); !ask.NoCall && len(m.Steps) >= steps {
					ask.NoCall, m.Code = true, StepsEnded
				}
				continue
			}
			if strings.TrimSpace(m.Text) == "" { // it thought until nothing was left to say
				ask.NoCall, ask.Think = true, false
				continue
			}
		}
		if got.Stop == llm.StopLength {
			m.State = Cut
		}
		if strings.TrimSpace(m.Text) == "" && m.State != Cut {
			m.Code = ""
			return llm.ErrEngine // an empty answer helps nobody; the page offers another try
		}
		if m.State != Cut && !slices.ContainsFunc(m.Steps, looked) && who.Tools.HasWeb() && saysItSearched(m.Text) {
			m.Code = NotSearched
		}
		withFile := slices.ContainsFunc(history, func(h Message) bool { return h.Seq >= m.SeenFrom && h.hasText() })
		m.Doubts = doubts(references(m.Text, nil), prompt, results, withFile, clock.Now())
		return nil
	}
}

// longestAfter lets an answer use what a prompt of n tokens leaves free, but only so much that the model can still see the whole exchange at the next question.
func longestAfter(window, n int) int {
	answer, room := llm.Share(window)
	return max(answer, min(mostAnswer, room-n-window/16))
}

func (c *Chat) with(ctx context.Context, role llm.Role, f func(llm.Model) error) error {
	model, release, err := c.source.Use(ctx, role)
	if err != nil {
		return err
	}
	defer release()
	return f(model)
}

// shorten takes the oldest results out of work until everything fits. The newest one, which the model has not used yet, is only cut.
// Of a result that goes, the lines about the question stay while there is room for them.
func shorten(ctx context.Context, model llm.Model, prompt, work []llm.Message, results []string, question string, ask llm.Request, room int) error {
	for _, lines := range []bool{true, false} {
		for i := 1; i < len(work)-1; i += 2 {
			ask.Messages = slices.Concat(prompt, work)
			n, err := model.Count(ctx, ask)
			if err != nil || n <= room {
				return err
			}
			less := ""
			if lines {
				less = keepLines(results[i/2], question, min(room/10, mostKept))
			}
			if less == "" {
				less = lang.T(leftOut)
			}
			if len(less) < len(work[i].Content) {
				work[i].Content = less
			}
			work[i-1].Thinking = ""
			if len(work[i-1].Calls[0].Args) > len(leftOut) {
				work[i-1].Calls[0].Args = "{}"
			}
		}
	}
	for len(work) > 0 {
		newest := &work[len(work)-1]
		ask.Messages = slices.Concat(prompt, work)
		n, err := model.Count(ctx, ask)
		if err != nil || n <= room || len(newest.Content) < 400 {
			return err // Generate says when it is still too long
		}
		newest.Content = strings.ToValidUTF8(newest.Content[:len(newest.Content)/2], "") + "\n…\n</tai_lieu>\n" + lang.T(cutShort)
	}
	return nil
}

// step lets the app do what the model asked for, and returns what the model is told.
func (c *Chat) step(ctx context.Context, a *answer, m *Message, tools *agent.Tools, call llm.Call) string {
	s := agent.Step{N: len(m.Steps) + 1, Tool: call.Name, State: agent.Running, Thinking: m.Thinking, Text: strings.TrimSpace(m.Text), Sites: []agent.Site{}}
	m.Steps = append(m.Steps, s)
	m.Text, m.Thinking = "", ""
	show := func() {
		m.Steps[s.N-1] = s
		c.mu.Lock()
		a.steps = slices.Clone(m.Steps)
		c.mu.Unlock()
		c.emit("chat.step", Stepped{a.Session, a.Seq, s})
	}
	result := tools.Run(ctx, call, &s, show, func() (agent.Answer, error) {
		answer := make(chan agent.Answer, 1)
		c.mu.Lock()
		a.ask = answer
		c.mu.Unlock()
		defer func() {
			c.mu.Lock()
			a.ask = nil
			c.mu.Unlock()
		}()
		s.State = agent.Waiting
		show()
		select {
		case say := <-answer:
			if say != agent.No {
				s.State = agent.Running
				show()
			}
			return say, nil
		case <-ctx.Done():
			return agent.No, ctx.Err()
		case <-time.After(patience):
			return agent.No, agent.ErrNoAnswer
		}
	})
	show()
	return result
}

// Answer gives the person's answer to the step that waits for it. It returns false when that step no longer waits, or when the answer does not suit it.
func (c *Chat) Answer(session string, seq, n int, say agent.Answer) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	a := c.live
	if a == nil || a.Session != session || a.Seq != seq || a.ask == nil || len(a.steps) != n || !say.Suits(a.steps[n-1].Tool) {
		return false
	}
	a.ask <- say // has room for one
	a.ask = nil
	return true
}

// endSteps closes what was still open when the answer ended.
func (m *Message) endSteps() {
	for i := range m.Steps {
		if s := &m.Steps[i].State; *s == agent.Running || *s == agent.Waiting {
			*s = agent.Stopped
		}
	}
}

// looked says whether a step was about files or the web, and not only about the time.
func looked(s agent.Step) bool { return s.Tool != agent.GetTime }

func onWeb(s agent.Step) bool { return agent.OnWeb(s.Tool) }

func (m *Message) changedFiles() bool {
	return slices.ContainsFunc(m.Steps, func(s agent.Step) bool { return agent.Changes(s.Tool) && s.State == agent.Done })
}
