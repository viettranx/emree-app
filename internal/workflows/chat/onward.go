package chat

import (
	"context"
	"slices"
	"strings"
	"unicode"

	"localai/internal/clock"
	"localai/internal/lang"
	"localai/internal/llm"
)

const (
	goOnAfter = "Câu trả lời trên bị ngắt giữa chừng. Hãy viết tiếp ngay sau dòng cuối cùng, giữ nguyên ngôn ngữ và cách trình bày, cho tới khi trọn vẹn. Không chào hỏi, không giải thích, không nhắc lại phần đã viết."
	halfLine  = "Dòng đang viết dở là: %s\nHãy viết lại trọn vẹn dòng này trước rồi viết tiếp."
	longEnd   = 400 // bytes; a longer last line is only taken back to its last sentence
	leastEnd  = 600 // bytes of the answer that the model has to see at least
	seenAgain = 40  // lines in which a repetition is looked for
)

// goOn writes on at the end of a.before. The model does not use tools for it: what it looked up is no longer there.
func (c *Chat) goOn(ctx context.Context, a *answer, m *Message, who Who, history []Message) error {
	*m = a.before
	m.State, m.Code = "", ""
	join := newJoiner(m.Text)
	m.Text = join.kept
	out := sender{chat: c, at: a.Started}
	out.add(llm.Piece{Text: join.kept}) // the page draws the whole answer
	out.flush()

	role := llm.Chat
	if slices.ContainsFunc(history, func(m Message) bool { return len(m.pictures()) > 0 }) {
		role = llm.Look
	}
	return c.with(llm.Prefer(ctx, who.Model), role, func(model llm.Model) error {
		m.Model = model.ID()
		ask := llm.Request{Temperature: steady}
		past, _, err := fit(ctx, model, history, who.System, ask, true)
		if err != nil {
			return err
		}
		wish := lang.T(goOnAfter)
		if join.half != "" { // or the model takes it for written
			wish += "\n" + lang.T(halfLine, join.half)
		}
		n, err := endFitting(ctx, model, &ask, past, join.kept, wish)
		if err != nil {
			return err
		}
		ask.MaxTokens = longestAfter(model.Window(), n)
		fresh := ""
		write := func(s string) {
			if s != "" {
				fresh += s
				m.Text += s
				out.add(llm.Piece{Text: s})
			}
		}
		got, err := model.Generate(ctx, ask, func(p llm.Piece) { write(join.add(p.Text)) })
		if err == nil || ctx.Err() != nil {
			write(join.end())
		}
		out.flush()
		if err != nil {
			return err
		}
		m.TokensOut, m.Speed = m.TokensOut+got.AnswerTokens, got.Speed
		if got.Stop == llm.StopLength {
			m.State = Cut
		}
		if strings.TrimSpace(fresh) == "" { // nothing was missing
			m.Text = a.before.Text
			return nil
		}
		m.Text = references(m.Text, m.Sources)
		if len(m.Steps) == 0 { // otherwise the figures may come from what was looked up
			withFile := slices.ContainsFunc(history, func(h Message) bool { return h.Seq >= m.SeenFrom && h.hasText() })
			m.Doubts = append(slices.Clone(m.Doubts), doubts(fresh, ask.Messages, nil, withFile, clock.Now())...)
			slices.Sort(m.Doubts)
			m.Doubts = slices.Compact(m.Doubts)
		}
		return nil
	})
}

// endFitting asks to go on after as much of the end of an answer as there is room for. Earlier messages go before the last of it. It returns the length of the prompt.
func endFitting(ctx context.Context, model llm.Model, ask *llm.Request, past []llm.Message, answer, wish string) (int, error) {
	_, room := llm.Share(model.Window())
	for _, before := range [][]llm.Message{past, {past[0], past[len(past)-1]}} {
		for end := answer; ; end = lastHalf(end) {
			ask.Messages = append(slices.Clone(before), llm.Message{Role: "assistant", Content: end}, llm.Message{Role: "user", Content: wish})
			n, err := model.Count(ctx, *ask)
			if err != nil || n <= room {
				return n, err
			}
			if len(end) < 2*leastEnd {
				break
			}
		}
	}
	return 0, llm.ErrTooLong
}

// lastHalf begins at a line when there is one.
func lastHalf(s string) string {
	s = strings.ToValidUTF8(s[len(s)/2:], "")
	if _, rest, ok := strings.Cut(s, "\n"); ok && len(rest) > leastEnd {
		return rest
	}
	return s
}

// joiner puts the end of an answer behind its beginning. The model starts at a new line, because half a word or half a row of a table is hard to go on from,
// and lines that it says once more are left out.
type joiner struct {
	kept  string // the beginning without the part that is written again
	glue  string // what stood between the two
	half  string // the part that is written again
	said  []string
	echo  string // how the wish of the app begins, which a small model may say again
	wait  string
	begun bool
}

func newJoiner(text string) *joiner {
	j := &joiner{}
	j.echo, _, _ = strings.Cut(lang.T(halfLine), ":")
	text = strings.TrimRight(text, " \t\n")
	j.kept, j.glue = takeBack(text)
	j.half = strings.TrimSpace(text[len(j.kept):])
	all := strings.Split(j.kept, "\n")
	for _, l := range all[max(0, len(all)-seenAgain):] {
		if l = strings.TrimSpace(l); len(l) > 3 { // "}" or "---" may well come twice
			j.said = append(j.said, l)
		}
	}
	return j
}

// takeBack removes an unfinished end and tells what stood before it.
func takeBack(text string) (kept, glue string) {
	at := strings.LastIndexByte(text, '\n') + 1
	last := text[at:]
	if !strings.HasPrefix(last, "|") && !strings.ContainsFunc(last, func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }) {
		return text, "\n" // a line of dashes or the end of code
	}
	if at > 0 && (len(last) <= longEnd || strings.HasPrefix(strings.TrimSpace(last), "|")) {
		kept = strings.TrimRight(text[:at], " \t\n")
		if kept != "" {
			return kept, text[len(kept):at]
		}
	}
	end := -1
	for _, stop := range []string{". ", "! ", "? ", "… "} {
		if i := strings.LastIndex(last, stop); i >= 0 {
			end = max(end, i+len(stop)-1)
		}
	}
	if end < 0 {
		end = strings.LastIndexByte(last, ' ')
	}
	if end <= 0 {
		return text, ""
	}
	return text[:at+end], " "
}

// add takes what the model writes and returns what can be shown of it.
func (j *joiner) add(s string) string {
	if j.begun {
		return s
	}
	j.wait += s
	for {
		rest := strings.TrimLeft(j.wait, " \t\n")
		line, after, whole := strings.Cut(rest, "\n")
		line = strings.TrimSpace(line)
		if !whole {
			if slices.ContainsFunc(j.said, func(l string) bool { return strings.HasPrefix(l, line) }) {
				return ""
			}
			if line == "" || strings.HasPrefix(j.echo, line) || strings.HasPrefix(line, j.echo) || strings.HasPrefix("```", line) || strings.HasPrefix(line, "```") {
				return ""
			}
			return j.begin()
		}
		if !j.repeats(line) {
			return j.begin()
		}
		j.wait = after
	}
}

func (j *joiner) repeats(line string) bool {
	if slices.Contains(j.said, line) || strings.HasPrefix(line, j.echo) {
		return true
	}
	// Code that was cut off is still open; a model opens it once more.
	return len(line) > 3 && strings.HasPrefix(line, "```") && strings.Count("\n"+j.kept, "\n```")%2 == 1
}

// end returns what was held back when the model is done.
func (j *joiner) end() string {
	line := strings.TrimSpace(j.wait)
	if j.begun || line == "" || j.repeats(line) {
		return ""
	}
	return j.begin()
}

func (j *joiner) begin() string {
	j.begun = true
	s := strings.TrimLeft(j.wait, "\n")
	if j.glue == " " {
		s = strings.TrimLeft(s, " ")
	}
	if strings.HasPrefix(j.wait, "\n\n") {
		return "\n\n" + s
	}
	last := j.kept[strings.LastIndexByte(j.kept, '\n')+1:]
	if j.glue == "\n" && strings.HasPrefix(strings.TrimSpace(last), "|") && !strings.HasPrefix(strings.TrimSpace(s), "|") {
		return "\n\n" + s // or the words would become a row
	}
	return j.glue + s
}
