// Package chat keeps conversations and lets a model answer in them.
package chat

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"localai/internal/agent"
	"localai/internal/llm"
)

var (
	// ErrBusy means another answer is being written. The computer can only write one at a time.
	ErrBusy      = errors.New("an answer is being written")
	ErrNoSession = errors.New("no such conversation")
	ErrEmpty     = errors.New("the text is empty")
	ErrTooBig    = errors.New("the message is too big")
)

const (
	maxMessage  = 1 << 20 // bytes; far above any window, so that the model's own count decides
	temperature = 0.7
	pieceEvery  = 50 * time.Millisecond
	pieceBytes  = 1500
	saveEvery   = 2 * time.Second // how much of an answer a crash may cost
)

// Delta is one small part of an answer. N counts from 1, so the page notices a missing one and loads the conversation again.
type Delta struct {
	Session  string `json:"session"`
	Seq      int    `json:"seq"`
	N        int    `json:"n"`
	Text     string `json:"text"`
	Thinking string `json:"thinking"`
	// Calling is set alone: the model is now writing what it wants from this tool, which can take a while for a long file.
	Calling string `json:"calling"`
}

// Stepped tells about one use of a tool each time its state changes. What was written before it is in the step,
// so the page takes the live text and thinking away when a new step begins.
type Stepped struct {
	Session string     `json:"session"`
	Seq     int        `json:"seq"`
	Step    agent.Step `json:"step"`
}

// Changed says that a message has another state. The page loads the text itself.
type Changed struct {
	Session string `json:"session"`
	Seq     int    `json:"seq"`
	State   State  `json:"state"` // how the attempt ended
	Code    string `json:"code"`
	Kept    bool   `json:"kept"` // a new attempt gave nothing better, so the earlier answer is still there
}

// Started says where a new answer will appear.
type Started struct {
	Session string `json:"session"`
	Seq     int    `json:"seq"`
}

// Who is the assistant that answers.
type Who struct {
	System string       // its instructions
	Model  string       // the model it should use; empty means the usual one
	Tools  *agent.Tools // for this one answer; nil when the model gets none
	Steps  int          // how often it may use them for one answer; 0 follows the window of the model
}

// Turn is one message of a conversation that is not stored.
type Turn struct {
	Role string `json:"role"` // user or assistant
	Text string `json:"text"`
}

// Chat runs one answer at a time.
type Chat struct {
	db     *sql.DB
	source llm.Source
	who    func(ctx context.Context, bot string) (Who, error)
	emit   func(name string, data any)
	life   context.Context
	end    context.CancelFunc

	mu   sync.Mutex
	live *answer
	shut bool
	// unsaved is the last answer that could not be written to the disk. It is shown until another one is written.
	unsaved map[string]Message
}

type answer struct {
	Started
	before Message // the answer that is written again; empty for a new one
	onward bool    // before is not replaced but gets longer
	stop   context.CancelFunc
	done   chan struct{}
	// Both are guarded by Chat.mu.
	steps []agent.Step
	ask   chan agent.Answer // where the person's answer to the last step goes; nil when nothing was asked
}

// New opens the chats. who describes an assistant by its id. Answers that were cut off by the end of the app are marked as stopped.
func New(ctx context.Context, db *sql.DB, source llm.Source, who func(ctx context.Context, bot string) (Who, error), emit func(name string, data any)) (*Chat, error) {
	if _, err := db.ExecContext(ctx, `UPDATE message SET state = ? WHERE state = ?`, Stopped, Writing); err != nil {
		return nil, err
	}
	c := &Chat{db: db, source: source, who: who, emit: emit, unsaved: map[string]Message{}}
	c.life, c.end = context.WithCancel(context.Background())
	return c, nil
}

// Close stops the answer in progress, keeps what is there and refuses new ones.
func (c *Chat) Close() {
	c.mu.Lock()
	c.shut = true
	live := c.live
	c.mu.Unlock()
	c.end()
	if live != nil {
		<-live.done
	}
}

// Busy says whether an answer is being written.
func (c *Chat) Busy() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.live != nil
}

// Send stores a message with its files and starts the answer. An empty session starts a new conversation with the assistant bot, which is not used otherwise.
// web is the globe as the person sees it when sending.
func (c *Chat) Send(ctx context.Context, session, bot, text string, think, web bool, list ...File) (Started, error) {
	if strings.TrimSpace(text) == "" && len(list) == 0 {
		return Started{}, ErrEmpty
	}
	size := len(text)
	for _, f := range list {
		size += len(f.Text)
	}
	if size > maxMessage || len(list) > maxFiles {
		return Started{}, ErrTooBig
	}
	return c.start(think, false, func() (string, Message, error) {
		// An answer that was only in memory goes to the disk first, or the question is refused: it would be lost otherwise.
		if m, ok := c.unsaved[session]; ok {
			if err := c.save(session, m); err != nil {
				return "", Message{}, err
			}
			delete(c.unsaved, session)
		}
		id, seq, err := c.begin(ctx, session, bot, text, web, list)
		return id, Message{Seq: seq}, err
	})
}

// Retry writes the last answer of a conversation again. The earlier one stays until the new one is complete.
func (c *Chat) Retry(ctx context.Context, session string, think bool) (Started, error) {
	return c.start(think, false, func() (string, Message, error) {
		m, err := c.again(ctx, session, false)
		return session, m, err
	})
}

// Continue writes the last answer of a conversation on from where it was cut off or stopped.
func (c *Chat) Continue(ctx context.Context, session string) (Started, error) {
	return c.start(false, true, func() (string, Message, error) {
		m, err := c.again(ctx, session, true)
		return session, m, err
	})
}

func (c *Chat) start(think, onward bool, prepare func() (string, Message, error)) (Started, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.live != nil || c.shut {
		return Started{}, ErrBusy
	}
	session, before, err := prepare()
	if err != nil {
		return Started{}, err
	}
	ctx, stop := context.WithCancel(c.life)
	a := &answer{Started: Started{session, before.Seq}, before: before, onward: onward, stop: stop, done: make(chan struct{})}
	if onward {
		a.steps = before.Steps // they stay in sight
	}
	c.live = a
	go c.run(ctx, a, think)
	return a.Started, nil
}

// Try answers without storing anything, for a person who is still working on an assistant. It returns when the answer is complete.
// The pieces come as chat.delta under the name key, which also works for Stop.
func (c *Chat) Try(ctx context.Context, key string, who Who, turns []Turn) (Message, error) {
	history, size := make([]Message, len(turns)), 0
	for i, t := range turns {
		if t.Role != "user" && t.Role != "assistant" {
			return Message{}, ErrEmpty
		}
		history[i] = Message{Seq: i + 1, Role: t.Role, State: Done, Text: t.Text}
		size += len(t.Text)
	}
	if len(turns) == 0 || turns[len(turns)-1].Role != "user" || strings.TrimSpace(turns[len(turns)-1].Text) == "" {
		return Message{}, ErrEmpty
	}
	if size > maxMessage {
		return Message{}, ErrTooBig
	}
	c.mu.Lock()
	if c.live != nil || c.shut {
		c.mu.Unlock()
		return Message{}, ErrBusy
	}
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	defer context.AfterFunc(c.life, stop)()
	a := &answer{Started: Started{key, len(turns) + 1}, stop: stop, done: make(chan struct{})}
	c.live = a
	c.mu.Unlock()
	defer func() {
		c.mu.Lock()
		c.live = nil
		c.mu.Unlock()
		close(a.done)
	}()
	m := Message{Seq: a.Seq, Role: "assistant", State: Done, SeenFrom: 1, CreatedAt: time.Now()}
	if who.Tools != nil {
		who.Tools.In(&passing{known: addresses(history)}, history[len(history)-1].Text)
	}
	err := c.compose(ctx, a, &m, who, history, false, func(bool) {})
	if ctx.Err() != nil {
		m.State, err = Stopped, nil
	}
	m.endSteps()
	return m, err
}

// StopBot ends the answer in progress if this assistant is writing it.
func (c *Chat) StopBot(ctx context.Context, bot string) {
	c.mu.Lock()
	a := c.live
	c.mu.Unlock()
	if a == nil {
		return
	}
	if id, err := c.botOf(ctx, a.Session); err == nil && id == bot {
		c.Stop(a.Session)
	}
}

// Stop ends the answer that is being written in a conversation and waits until what is there is stored.
func (c *Chat) Stop(session string) {
	c.mu.Lock()
	a := c.live
	c.mu.Unlock()
	if a == nil || a.Session != session {
		return
	}
	a.stop()
	<-a.done
}

func (c *Chat) run(ctx context.Context, a *answer, think bool) {
	defer a.stop()
	m := Message{Seq: a.Seq, SeenFrom: 1}
	err := c.write(ctx, a, &m, think)
	switch {
	case ctx.Err() != nil:
		m.State = Stopped
	case err != nil:
		m.State, m.Code = Failed, code(err)
	case m.State == "":
		m.State = Done
	}
	m.endSteps()
	end := Changed{Session: a.Session, Seq: a.Seq, State: m.State, Code: m.Code}
	longer := a.onward && m.State == Stopped && len(m.Text) > len(a.before.Text)
	if m.State != Done && m.State != Cut && a.before.Text != "" && !longer && (a.onward || !m.changedFiles()) {
		m, end.Kept = a.before, true
	}
	err = c.save(a.Session, m)
	c.mu.Lock()
	delete(c.unsaved, a.Session)
	if err != nil {
		m.Code = "not_saved"
		end.Code = m.Code
		c.unsaved[a.Session] = m
	}
	c.live = nil
	c.mu.Unlock()
	close(a.done)
	c.emit("chat.changed", end)
}

func (c *Chat) write(ctx context.Context, a *answer, m *Message, think bool) error {
	history, err := c.Messages(ctx, a.Session)
	if err != nil {
		return err
	}
	if len(history) < 2 {
		return ErrNoSession
	}
	if err := c.attach(ctx, a.Session, history, true); err != nil {
		return err
	}
	bot, err := c.botOf(ctx, a.Session)
	if err != nil {
		return err
	}
	who, err := c.who(ctx, bot)
	if err != nil {
		return err
	}
	if a.onward {
		return c.goOn(ctx, a, m, who, history[:len(history)-1])
	}
	if past := history[:len(history)-1]; who.Tools != nil {
		who.Tools.In(&stored{c, a.Session, addresses(past), usedFiles(past)}, past[len(past)-1].Text)
	}
	saved := time.Now()
	return c.compose(ctx, a, m, who, history[:len(history)-1], think, func(now bool) {
		if a.before.Text == "" && (now || time.Since(saved) >= saveEvery) {
			now := *m
			now.State = Writing
			_ = c.save(a.Session, now) // the end tells whether saving works
			saved = time.Now()
		}
	})
}

// sender groups pieces, because one event per word is too much for the page.
type sender struct {
	chat *Chat
	at   Started
	n    int
	last time.Time
	wait llm.Piece
}

func (s *sender) add(p llm.Piece) {
	// Thinking and text never share an event, so their order is kept.
	if p.Calling != "" {
		s.flush()
		s.n++
		s.chat.emit("chat.delta", Delta{Session: s.at.Session, Seq: s.at.Seq, N: s.n, Calling: p.Calling})
		return
	}
	if p.Text != "" && s.wait.Thinking != "" || p.Thinking != "" && s.wait.Text != "" {
		s.flush()
	}
	s.wait.Text += p.Text
	s.wait.Thinking += p.Thinking
	if time.Since(s.last) >= pieceEvery || len(s.wait.Text)+len(s.wait.Thinking) >= pieceBytes {
		s.flush()
	}
}

func (s *sender) flush() {
	for s.wait != (llm.Piece{}) {
		var now llm.Piece
		now.Text, s.wait.Text = head(s.wait.Text)
		now.Thinking, s.wait.Thinking = head(s.wait.Thinking)
		s.n++
		s.chat.emit("chat.delta", Delta{Session: s.at.Session, Seq: s.at.Seq, N: s.n, Text: now.Text, Thinking: now.Thinking})
	}
	s.last = time.Now()
}

// head takes at most pieceBytes without splitting a letter.
func head(s string) (string, string) {
	if len(s) <= pieceBytes {
		return s, ""
	}
	i := pieceBytes
	for i > pieceBytes-utf8.UTFMax && !utf8.RuneStart(s[i]) {
		i--
	}
	return s[:i], s[i:]
}

// code is what the page translates into a sentence.
func code(err error) string {
	switch {
	case errors.Is(err, llm.ErrTooLong):
		return "too_long"
	case errors.Is(err, llm.ErrNoModel):
		return "no_model"
	case errors.Is(err, llm.ErrNoLook):
		return "no_look"
	case errors.Is(err, llm.ErrNoEngine):
		return "no_engine"
	case errors.Is(err, llm.ErrNoMemory):
		return "no_memory"
	}
	return "engine"
}
