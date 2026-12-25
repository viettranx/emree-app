package assist

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"sync"
	"time"

	"localai/internal/flow"
	"localai/internal/lang"
	"localai/internal/llm"
)

const (
	pace     = 100 * time.Millisecond // between two events while text comes
	paceSize = 64 << 10               // bytes of a draft that make this pause longer by as much again
	mostKept = 10                     // answers that a page can still ask for
)

// ErrEmpty means that nothing was asked.
var ErrEmpty = errors.New("the question is empty")

// Options connects the assistant to the rest of the app.
type Options struct {
	Source llm.Source // goes ahead of background work: the person waits
	Nodes  *flow.Registry
	Ready  []*flow.Workflow // the built-in ones
	Run    func(ctx context.Context, id string) (flow.RunView, error)
	Emit   func(Answer)
	// Steps is how many uses of tools one answer may take, and Repairs how often the model gets its draft back. They are asked each time.
	Steps, Repairs func() int
}

// Assistant makes one answer at a time.
type Assistant struct {
	o    Options
	life context.Context
	end  context.CancelFunc

	mu   sync.Mutex
	shut bool
	last *live   // the newest one, also when it is over
	kept []*live // the newest of each workflow, the oldest first
}

type live struct {
	stop   context.CancelFunc
	done   chan struct{}
	answer Answer // guarded by Assistant.mu
	// Only the goroutine of the answer uses these.
	pace time.Duration
	told time.Time
}

// New returns an assistant. It loads nothing before the first question.
func New(o Options) *Assistant {
	a := &Assistant{o: o}
	a.life, a.end = context.WithCancel(context.Background())
	return a
}

// known is made for each answer, because the language can change in between.
func (a *Assistant) known() *catalogue { return newCatalogue(a.o.Nodes, a.o.Ready) }

// Close ends the answer in progress and refuses new ones.
func (a *Assistant) Close() {
	a.mu.Lock()
	a.shut = true
	last := a.last
	a.mu.Unlock()
	a.end()
	if last != nil {
		<-last.done
	}
}

// Ask starts an answer and returns its id. The answer before it is stopped.
func (a *Assistant) Ask(q Question) (string, error) {
	if strings.TrimSpace(q.Text) == "" {
		return "", ErrEmpty
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.shut {
		return "", context.Canceled
	}
	ctx, stop := context.WithCancel(a.life)
	l := &live{stop: stop, done: make(chan struct{}), pace: pace, answer: Answer{ID: rand.Text(), Workflow: q.Graph.ID, State: Working, Steps: []Step{}, Choices: []Choice{}}}
	l.answer.drop()
	before := a.last
	if before != nil {
		before.stop()
	}
	a.last = l
	a.kept = append(slices.DeleteFunc(a.kept, func(o *live) bool { return o.answer.Workflow == q.Graph.ID }), l)
	a.kept = a.kept[max(0, len(a.kept)-mostKept):]
	go func() {
		defer close(l.done)
		defer stop()
		if before != nil {
			<-before.done // it still holds the model
		}
		a.run(ctx, l, q)
	}()
	return l.answer.ID, nil
}

// Stop ends an answer and waits until the model is free. An answer that is over stays as it is.
func (a *Assistant) Stop(id string) {
	a.mu.Lock()
	l := a.last
	a.mu.Unlock()
	if l != nil && l.answer.ID == id { // the id never changes
		l.stop()
		<-l.done
	}
}

// Newest returns the newest answer about a workflow, or nil.
func (a *Assistant) Newest(workflow string) *Answer {
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, l := range a.kept {
		if l.answer.Workflow == workflow {
			now := l.answer.copy()
			return &now
		}
	}
	return nil
}

// drop takes everything about a draft away.
func (a *Answer) drop() { a.Draft, a.Changes, a.Problems = nil, []Change{}, []flow.Problem{} }

// copy can be read while the answer goes on. Drafts, changes and problems are never changed in place, only replaced.
func (a *Answer) copy() Answer {
	c := *a
	c.Steps = slices.Clone(a.Steps)
	return c
}

// update changes an answer and tells the page, unless it was told just now and it is not worth an event of its own.
func (a *Assistant) update(l *live, now bool, change func(*Answer)) {
	a.set(l, change)
	if !now && time.Since(l.told) < l.pace {
		return
	}
	l.told = time.Now()
	var c Answer
	a.set(l, func(x *Answer) { x.N++; c = x.copy() })
	a.o.Emit(c) // only the goroutine of the answer comes here, so the order stays
}

func (a *Assistant) set(l *live, change func(*Answer)) {
	a.mu.Lock()
	defer a.mu.Unlock()
	change(&l.answer)
}

func (a *Assistant) run(ctx context.Context, l *live, q Question) {
	err := a.answer(ctx, l, q)
	a.update(l, true, func(x *Answer) {
		if err == nil && ctx.Err() == nil {
			return // finish has set the rest
		}
		x.State = Stopped
		if ctx.Err() == nil {
			x.State, x.Failure = Failed, failure(err)
		}
		x.drop()
		x.Choices = []Choice{}
		for i := range x.Steps {
			if x.Steps[i].State == "running" {
				x.Steps[i].State = "failed"
			}
		}
	})
}

var errPanic = errors.New("the code failed")

// answer makes the answer. Whatever a model or a strange workflow brings about ends here, and the model is given back on the way.
func (a *Assistant) answer(ctx context.Context, l *live, q Question) (err error) {
	defer func() {
		if recover() != nil { // its text may quote the workflow
			err = errPanic
		}
	}()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	b, err := flow.Encode(&q.Graph)
	if errors.Is(err, flow.ErrTooBig) || len(b) > maxDraft || len([]rune(q.Text)) > maxQuestion {
		return llm.ErrTooLong
	}
	if err != nil {
		return err
	}
	l.pace = pace * time.Duration(1+len(b)/paceSize)
	d := newDraft(a.known(), copyOf(&q.Graph))
	failed := ""
	if q.Run != "" {
		if v, err := a.o.Run(ctx, q.Run); err == nil && v.Workflow == q.Graph.ID { // a run that is gone explains nothing
			failed = d.errorsOf(v)
		}
	}
	w := &worker{talk: newTalk(d, q, failed), a: a, l: l, limit: a.o.Steps(), repairs: a.o.Repairs()}
	return w.converse(ctx)
}

// result is what the page gets of the draft. Nothing is a draft without a change.
func (d *draft) result() (*flow.Workflow, []Change, []flow.Problem) {
	changes := d.changes()
	if len(changes) == 0 {
		return nil, changes, []flow.Problem{}
	}
	_, problems := d.reg.Check(d.now)
	return d.now, changes, problems
}

func decode(s string, a *args) error {
	if err := json.Unmarshal([]byte(s), a); err != nil || *a == nil {
		return errors.New("not an object")
	}
	return nil
}

func failure(err error) *Failure {
	code, text := "unexpected", "Có lỗi ngoài dự kiến nên trợ lý phải dừng. Quy trình của bạn không bị đổi gì. Bạn thử lại giúp nhé."
	switch {
	case errors.Is(err, errTooMuch):
		code, text = "too_much", "Việc này hơi nhiều cho một lần, các ô chưa nối đúng hết. Quy trình của bạn không bị đổi gì. Bạn thử nhờ từng việc một nhé."
	case errors.Is(err, llm.ErrTooLong):
		code, text = "too_long", "Quy trình hoặc câu hỏi này quá dài với mô hình đang dùng. Bạn hãy hỏi ngắn hơn, hoặc dùng mô hình lớn hơn nhé."
	case errors.Is(err, llm.ErrNoModel):
		code, text = "no_model", "Trợ lý cần một mô hình trò chuyện mà trên máy chưa có. Bạn hãy tải một mô hình trước nhé."
	case errors.Is(err, llm.ErrNoEngine):
		code, text = "engine", flow.Fail("no_engine").Message()
	case errors.Is(err, llm.ErrNoMemory):
		code, text = "engine", flow.Fail("no_memory").Message()
	case errors.Is(err, llm.ErrEngine):
		code, text = "engine", flow.Fail("engine").Message()
	}
	return &Failure{code, lang.T(text)}
}
