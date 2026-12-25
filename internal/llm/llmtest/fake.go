// Package llmtest is a stand-in for a model, for tests only.
package llmtest

import (
	"context"
	"strings"

	"localai/internal/llm"
)

// Model answers with Reply. It counts one token per word.
type Model struct {
	Size  int
	Reply func(r llm.Request) (string, error)
	Call  func(r llm.Request) *llm.Call // when it gives one, there is no text
	Asked []llm.Request
	Roles []llm.Role // what it was opened as
}

func (m *Model) ID() string  { return "fake" }
func (m *Model) Window() int { return m.Size }

func (m *Model) Count(_ context.Context, r llm.Request) (int, error) {
	n := 0
	for _, x := range r.Messages {
		n += len(strings.Fields(x.Content))
	}
	return n, nil
}

func (m *Model) Generate(ctx context.Context, r llm.Request, onPiece func(llm.Piece)) (llm.Answer, error) {
	m.Asked = append(m.Asked, r)
	n, _ := m.Count(ctx, r)
	if n+r.MaxTokens > m.Size {
		return llm.Answer{}, llm.ErrTooLong
	}
	if m.Call != nil && !r.NoCall {
		if c := m.Call(r); c != nil {
			if onPiece != nil {
				onPiece(llm.Piece{Calling: c.Name})
			}
			return llm.Answer{Stop: llm.StopCall, Calls: []llm.Call{*c}, PromptTokens: n, AnswerTokens: 1}, nil
		}
	}
	text, err := m.Reply(r)
	if err != nil {
		return llm.Answer{}, err
	}
	a := llm.Answer{Stop: llm.StopDone, PromptTokens: n}
	for _, w := range strings.SplitAfter(text, " ") {
		if ctx.Err() != nil {
			return a, ctx.Err()
		}
		a.Text += w
		a.AnswerTokens++
		if onPiece != nil {
			onPiece(llm.Piece{Text: w})
		}
	}
	return a, nil
}

// Use makes the model its own source.
func (m *Model) Use(_ context.Context, role llm.Role) (llm.Model, func(), error) {
	m.Roles = append(m.Roles, role)
	return m, func() {}, nil
}
