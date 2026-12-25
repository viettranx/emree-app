package assist

import (
	"context"
	"errors"
	"strings"

	"localai/internal/lang"
	"localai/internal/llm"
)

const (
	steady = 0.3 // temperature: with more, small models talk about a call instead of making it
	tired  = 5   // calls in a row that did not work, or were made before
)

var errTooMuch = errors.New("the draft still has mistakes")

// worker makes one answer.
type worker struct {
	*talk
	a       *Assistant
	l       *live
	ask     llm.Request
	limit   int // uses of tools
	repairs int
	steps   int
	bad     int  // calls in a row that led to nothing
	missed  bool // something that should have changed the draft did not
	open    bool // the last step was shown before its call was complete
}

// converse talks with the model until it answers the person and its draft holds.
func (w *worker) converse(ctx context.Context) error {
	m, release, err := w.a.o.Source.Use(ctx, llm.Chat)
	if err != nil {
		return err
	}
	defer release()
	w.a.update(w.l, true, func(a *Answer) { a.Model = m.ID() })
	longest, room := llm.Share(m.Window())
	// Small models ask back instead of looking when they do not think first.
	w.ask = llm.Request{Temperature: steady, Think: true, MaxTokens: longest, Tools: tools(w.fresh)}
	if err := w.begin(ctx, m, w.ask, room); err != nil {
		return err
	}
	for round := 0; ; {
		if w.ask.Messages, err = w.room(ctx, m, w.ask, room); err != nil {
			return err
		}
		got, err := m.Generate(ctx, w.ask, w.piece)
		if err != nil {
			return err
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if len(got.Calls) > 0 && !w.ask.NoCall {
			q := w.call(got)
			if q != nil {
				w.finish(q.text, q.choices, false)
				return nil
			}
			w.ask.NoCall = w.steps >= w.limit || w.bad >= tired
			continue
		}
		w.closeStep()
		text := strings.TrimSpace(got.Text)
		changed := len(w.changes()) > 0
		if text == "" && !w.ask.NoCall { // it thought until nothing was left to say
			w.ask.NoCall, w.ask.Think = !w.ask.Think, false
			continue
		}
		if !changed {
			if w.missed && !w.ask.NoCall { // it may believe that its calls worked
				w.missed = false
				w.a.update(w.l, true, func(a *Answer) { a.Text = "" }) // what it said was not true
				w.note = lang.T("(App: bản nháp vẫn y như cũ, chưa có gì được đổi. Hãy sửa bằng công cụ, hoặc nói thật là chưa làm được.)")
				if err := w.begin(ctx, m, w.ask, room); err != nil {
					return err
				}
				continue
			}
			if text == "" {
				return llm.ErrEngine
			}
			w.finish(text, []Choice{}, false)
			return nil
		}
		left := w.left()
		n := w.step(Step{Tool: "check", State: "running"})
		w.setStep(n, func(s *Step) { s.State = map[bool]string{true: "done", false: "failed"}[len(left) == 0] })
		if len(left) == 0 {
			if text == "" {
				text = lang.T("Tôi đã sửa bản nháp. Bạn xem các thay đổi rồi quyết định nhé.")
			}
			w.finish(text, []Choice{}, true)
			return nil
		}
		if round++; round > w.repairs || w.steps >= w.limit {
			return errTooMuch
		}
		w.note = "(" + lang.T("App: bạn đã sửa bản nháp nhưng chưa xong. Hãy gọi công cụ để sửa hết các chỗ này, rồi trả lời người dùng:") + "\n" + w.bullets(left) + ")"
		w.bad, w.ask.NoCall = 0, false
		if err := w.begin(ctx, m, w.ask, room); err != nil {
			return err
		}
	}
}

func (w *worker) piece(p llm.Piece) {
	switch {
	case p.Calling != "":
		if tool := stepOf[p.Calling]; tool != "" && !w.ask.NoCall {
			w.closeStep()
			w.step(Step{Tool: tool, State: "running"})
			w.open = true
		}
	case p.Text != "":
		w.a.update(w.l, false, func(a *Answer) { a.Text += p.Text })
	}
}

// step shows a new step. What the model wrote before it was only on the way.
func (w *worker) step(s Step) (n int) {
	w.a.update(w.l, true, func(a *Answer) {
		s.N = len(a.Steps) + 1
		n, a.Steps, a.Text = s.N, append(a.Steps, s), ""
	})
	return n
}

func (w *worker) setStep(n int, set func(s *Step)) {
	w.a.update(w.l, true, func(a *Answer) { set(&a.Steps[n-1]) })
}

// closeStep ends a step that was shown but whose call never came.
func (w *worker) closeStep() {
	if w.open {
		w.a.update(w.l, true, func(a *Answer) { a.Steps[len(a.Steps)-1].State = "failed" })
	}
	w.open = false
}

// call does the first thing the model asked for. It returns a question for the person when there is one.
func (w *worker) call(got llm.Answer) *asked {
	c := got.Calls[0] // one after the other: the next one may depend on the result
	w.steps++
	a := args{}
	result, err := "", error(nil)
	if len(c.Args) > maxDraft || decode(c.Args, &a) != nil {
		err = no("Lệnh bị ngắt giữa chừng hoặc viết sai. Hãy gọi lại, viết gọn hơn.")
	}
	if c.Name == askPerson && err == nil {
		q, bad := ask(a)
		if bad == nil {
			w.closeStep()
			return q
		}
		err = bad
	}
	before := w.now
	s := Step{Tool: stepOf[c.Name]}
	if key := c.Name + "\x00" + c.Args; err == nil && w.called[key] {
		err = no("Bạn vừa gọi y hệt lệnh này rồi. Hãy làm bước khác hoặc trả lời người dùng.")
	} else if err == nil {
		w.called[key] = true
		result, err = w.use(c.Name, a, &s)
	}
	s.State = "done"
	if err != nil {
		s.State, result = "failed", told(err)
		w.bad++
		w.missed = w.missed || c.Name != "find_nodes" && c.Name != askPerson
	} else {
		w.bad = 0
	}
	if w.now != before {
		clear(w.called) // doing the same again can be right now
	}
	if s.Tool != "" {
		if !w.open {
			w.step(Step{Tool: s.Tool, State: "running"})
		}
		draft, changes, problems := w.result()
		w.a.update(w.l, true, func(a *Answer) {
			s.N = len(a.Steps)
			a.Steps[s.N-1] = s
			a.Text = ""
			a.Draft, a.Changes, a.Problems = draft, changes, problems
		})
	}
	w.open = false
	w.work = append(w.work, llm.Message{Role: "assistant", Content: got.Text, Thinking: got.Thinking, Calls: []llm.Call{c}}, llm.Message{Role: "tool", CallID: c.ID, Content: result})
	return nil
}

// finish fills in the end. The page is told when the model was given back.
func (w *worker) finish(text string, choices []Choice, keep bool) {
	draft, changes, problems := w.result()
	w.a.set(w.l, func(a *Answer) {
		a.State, a.Text, a.Choices = Done, text, choices
		if a.Draft, a.Changes, a.Problems = draft, changes, problems; !keep {
			a.drop()
		}
	})
}
