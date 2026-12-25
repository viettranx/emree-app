package engines

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"localai/internal/llm"
)

type chunk struct {
	Choices []struct {
		Finish string `json:"finish_reason"`
		Delta  struct {
			Text     string     `json:"content"`
			Thinking string     `json:"reasoning_content"`
			Calls    []toolCall `json:"tool_calls"`
		} `json:"delta"`
	} `json:"choices"`
	Usage *struct {
		Prompt int `json:"prompt_tokens"`
		Answer int `json:"completion_tokens"`
	} `json:"usage"`
	Timings *timings     `json:"timings"`
	Error   *engineError `json:"error"`
}

// timings is what the engine measured itself. Text that it still knew from the question before is not part of ReadTokens.
type timings struct {
	ReadTokens  int     `json:"prompt_n"`
	ReadSpeed   float64 `json:"prompt_per_second"`
	WriteTokens int     `json:"predicted_n"`
	WriteSpeed  float64 `json:"predicted_per_second"`
}

// generate streams one answer. Ending ctx closes the connection, and that is what makes the engine stop.
// What was written before an error is returned with it.
func (c *client) generate(ctx context.Context, r llm.Request, silence time.Duration, onPiece func(llm.Piece), onTimings func(timings)) (llm.Answer, error) {
	q := ask(r)
	q.Stream, q.Options = true, map[string]bool{"include_usage": true}
	q.Progress = true // otherwise nothing is sent while a long prompt is read, and a stuck engine looks the same as a slow one

	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	watch := time.AfterFunc(silence, func() { cancel(errSilent) })
	defer watch.Stop()

	var a llm.Answer
	var text, thinking strings.Builder
	var first, latest time.Time // of the written text
	measured := false
	end := func(err error) (llm.Answer, error) {
		a.Text, a.Thinking = text.String(), thinking.String()
		if err != nil && context.Cause(ctx) == errSilent {
			err = errSilent
		}
		return a, err
	}
	resp, err := c.send(ctx, http.MethodPost, pathGenerate, q)
	if err != nil {
		return end(err)
	}
	defer resp.Body.Close()

	limit := int64(maxOverhead) + int64(r.MaxTokens)*maxPerToken
	lines := bufio.NewScanner(io.LimitReader(resp.Body, limit))
	lines.Buffer(nil, maxLine)
	for lines.Scan() {
		if ctx.Err() != nil {
			return end(ctx.Err())
		}
		data, ok := bytes.CutPrefix(lines.Bytes(), []byte("data:"))
		if !ok {
			continue // an empty line, or a ping, which does not prove progress
		}
		watch.Stop() // a slow reader of the pieces is not the engine's fault
		if data = bytes.TrimSpace(data); string(data) == "[DONE]" {
			if a.Stop == "" {
				return end(failed(whyAnswer))
			}
			if took := latest.Sub(first).Seconds(); !measured && took > 0 && a.AnswerTokens > 1 {
				own := timings{WriteTokens: a.AnswerTokens, WriteSpeed: float64(a.AnswerTokens-1) / took}
				if a.Speed = own.WriteSpeed; onTimings != nil {
					onTimings(own)
				}
			}
			return end(nil)
		}
		var k chunk
		if json.Unmarshal(data, &k) != nil {
			return end(failed(whyAnswer))
		}
		if k.Error != nil {
			return end(k.Error.asError())
		}
		if k.Timings != nil {
			measured = true
			if k.Timings.WriteTokens > 1 { // one token alone has no speed
				a.Speed = max(k.Timings.WriteSpeed, 0)
			}
			if onTimings != nil {
				onTimings(*k.Timings)
			}
		}
		if k.Usage != nil {
			a.PromptTokens, a.AnswerTokens = max(k.Usage.Prompt, 0), max(k.Usage.Answer, 0)
		}
		for _, x := range k.Choices {
			for _, p := range []llm.Piece{{Thinking: x.Delta.Thinking}, {Text: x.Delta.Text}} {
				if p == (llm.Piece{}) {
					continue
				}
				if latest = time.Now(); first.IsZero() {
					first = latest
				}
				thinking.WriteString(p.Thinking)
				text.WriteString(p.Text)
				if onPiece != nil {
					onPiece(p)
				}
			}
			for _, k := range x.Delta.Calls {
				if k.Index == len(a.Calls) && k.Index < maxCalls {
					a.Calls = append(a.Calls, llm.Call{ID: k.ID, Name: k.Function.Name})
					if onPiece != nil {
						onPiece(llm.Piece{Calling: k.Function.Name})
					}
				} else if k.Index < 0 || k.Index >= len(a.Calls) {
					return end(failed(whyAnswer))
				}
				a.Calls[k.Index].Args += k.Function.Args
			}
			switch x.Finish {
			case "":
			case "stop":
				a.Stop = llm.StopDone
			case "tool_calls":
				if a.Stop = llm.StopCall; len(a.Calls) == 0 {
					return end(failed(whyAnswer))
				}
			case "length":
				a.Stop = llm.StopLength
			default:
				return end(failed(whyAnswer))
			}
		}
		watch.Reset(silence)
	}
	if errors.Is(lines.Err(), bufio.ErrTooLong) {
		return end(failed(whyAnswer))
	}
	return end(errBroken)
}
