package chat

import (
	"context"
	"fmt"
	"slices"
	"sort"

	"localai/internal/agent"
	"localai/internal/llm"
)

// fit builds the prompt for the last message of history. When the conversation is too long, whole older exchanges are left out.
// ask holds what else goes into the prompt. tight leaves most of the room to the results of tools. It returns the number of the first message that the model still sees.
func fit(ctx context.Context, m llm.Model, history []Message, system string, ask llm.Request, tight bool) ([]llm.Message, int, error) {
	question := history[len(history)-1]
	var pairs [][2]Message // an exchange without an answer teaches the model nothing and breaks the order of roles
	before := 1
	for i := 0; i+1 < len(history); i++ {
		if a := history[i+1]; history[i].Role == "user" && a.Role == "assistant" {
			before = max(before, a.SeenFrom)
			if a.Text != "" {
				pairs = append(pairs, [2]Message{history[i], a})
			}
		}
	}
	// What was left out once stays out. Otherwise the start of the prompt would move with every message and the engine would read it all again each time.
	pairs = pairs[sort.Search(len(pairs), func(i int) bool { return pairs[i][0].Seq >= before }):]

	online := slices.ContainsFunc(ask.Tools, func(t llm.Tool) bool { return t.Name == agent.WebRead })
	build := func(from int) []llm.Message {
		out := []llm.Message{{Role: "system", Content: system}}
		for _, p := range pairs[from:] {
			out = append(out, llm.Message{Role: "user", Content: p[0].content(), Pictures: p[0].pictures()})
			if online {
				out = append(out, agent.Earlier(fmt.Sprintf("web%06d", p[1].Seq), p[1].Steps)...)
			}
			out = append(out, llm.Message{Role: "assistant", Content: p[1].past()})
		}
		return append(out, llm.Message{Role: "user", Content: question.content(), Pictures: question.pictures()})
	}
	seen := func(from int) int {
		if from == len(pairs) {
			return question.Seq
		}
		if from == 0 && before == 1 {
			return 1
		}
		return pairs[from][0].Seq
	}
	_, room := llm.Share(m.Window())
	limit := room
	count := func(from int) (int, error) {
		ask.Messages = build(from)
		return m.Count(ctx, ask)
	}
	if tight && len(pairs) > 0 {
		alone, err := count(len(pairs))
		if err != nil {
			return nil, 0, err
		}
		limit = min(room, alone+pastShare(room))
	}
	n, err := count(0)
	if err != nil {
		return nil, 0, err
	}
	if n <= limit {
		return build(0), seen(0), nil
	}
	// Going down to half leaves space for several more messages before this happens again.
	var failed error
	from := sort.Search(len(pairs), func(i int) bool {
		n, err := count(i)
		if err != nil {
			failed = err
		}
		return err != nil || n <= min(room/2, limit)
	})
	if failed != nil {
		return nil, 0, failed
	}
	if from == len(pairs) {
		if n, err := count(from); err != nil {
			return nil, 0, err
		} else if n > room {
			return nil, 0, llm.ErrTooLong
		}
	}
	return build(from), seen(from), nil
}

// past is an answer as the model sees it later. The numbers of its sources would mean other pages by then.
func (m Message) past() string {
	if len(m.Sources) == 0 {
		return m.Text
	}
	return references(m.Text, nil)
}
