package reports

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"localai/internal/lang"
	"localai/internal/llm"
	"localai/internal/report"
)

const (
	assistantEvent = "report.assistant"
	longestAsk     = 2000 // letters of a question
	mostRounds     = 12
	mostFailures   = 3
	mostSaid       = 1200 // letters of an answer; an event is small
)

// ErrAsk says that a question is empty or too long.
var ErrAsk = errors.New("the question is empty or too long")

const assistantRole = `Bạn giúp người dùng sửa một mẫu báo cáo. Chỉ sửa bằng công cụ, mỗi lần một thay đổi, đúng điều được yêu cầu và không thêm gì khác.
Phần của báo cáo gọi theo số thứ tự. Người dùng nói "phần này", "biểu đồ này" hoặc không nói phần nào thì hiểu là phần đang chọn; không có phần đang chọn thì là phần vừa được sửa. Chỉ dùng mã có trong danh sách. Công cụ báo lỗi thì đọc lỗi rồi gọi lại cho đúng.
Bạn không tính số và không viết số liệu: app tự tính. Sửa xong thì trả lời một câu ngắn bằng tiếng Việt nói đã đổi gì. Không làm được thì nói rõ là chưa làm được.
Dạng biểu đồ: auto (app tự chọn), column (cột), stack (cột chồng), line (đường), bar (thanh ngang), share (dải tỷ trọng), donut (hình tròn), tree (sơ đồ ô), calendar (lịch, mỗi ngày một ô), mirror (cột hai chiều, chỉ khi có đúng hai số liệu).
Chia theo thời gian: day (ngày), week (tuần), month (tháng), quarter (quý), year (năm).`

// Ask lets the assistant change a draft in the background. What it did waits for Accept.
// Block is the one the person has selected, or empty.
func (d *Desk) Ask(id, block, text string) error {
	x, err := d.draft(id)
	if err != nil {
		return err
	}
	if text = strings.TrimSpace(text); text == "" || utf8.RuneCountInString(text) > longestAsk {
		return ErrAsk
	}
	x.mu.Lock()
	defer x.mu.Unlock()
	if x.proposal != nil {
		return ErrWaiting
	}
	w := &helper{d: d, x: x, now: x.k.Template, touched: x.touched}
	w.book = d.book(x, w.now)
	if block != "" && !slices.ContainsFunc(w.now.Blocks, func(s report.Step) bool { return s.ID == block }) {
		return refuse("Báo cáo không có phần này.")
	}
	w.selected = block
	tell := func(state, text string, err error) {
		d.o.Emit(assistantEvent, AssistantEvent{x.id, state, text, codeOf(err)})
	}
	base := x.k.Template
	said := ""
	return d.begin(&x.job, func(ctx context.Context) (err error) {
		tell("working", "", nil)
		said, err = w.talk(ctx, text)
		return err
	}, func(err error) {
		if err != nil {
			tell("failed", "", err)
			return
		}
		if r := []rune(said); len(r) > mostSaid {
			said = string(r[:mostSaid]) + "…"
		}
		x.mu.Lock()
		if len(w.changes) > 0 && sameTemplate(base, x.k.Template) {
			x.proposal, x.proposed = &Proposal{Text: said, Changes: w.changes}, w.now
		}
		x.mu.Unlock()
		tell("done", said, nil)
	})
}

// sameTemplate says whether the person changed nothing while the assistant worked.
func sameTemplate(a, b report.Template) bool { return body(a) == body(b) }

// StopAsk ends the work of the assistant. Nothing of it is left.
func (d *Desk) StopAsk(id string) error {
	x, err := d.draft(id)
	if err == nil {
		x.job.end()
	}
	return err
}

func refuse(text string) error { return &report.Refused{Text: lang.T(text)} }

// helper makes one answer. It changes a copy of the template.
type helper struct {
	d        *Desk
	x        *draft
	book     *report.Book
	now      report.Template
	touched  string
	selected string // the block the person has selected
	changes  []string
}

func (w *helper) talk(ctx context.Context, text string) (string, error) {
	m, release, err := w.d.o.Chat.Use(ctx, llm.Chat)
	if err != nil {
		return "", err
	}
	defer release()
	longest, room := llm.Share(m.Window())
	r := llm.Request{MaxTokens: longest, Temperature: steady, Think: true, Tools: helperTools()}
	r.Messages = []llm.Message{{Role: "system", Content: lang.T(assistantRole)}, {Role: "user", Content: llm.Frame(lang.T("Mẫu báo cáo"), w.list()) + "\n\n" + lang.T(llm.OnlyData) + "\n\n" + text}}
	start, failures := len(r.Messages), 0
	for round := 0; ; round++ {
		for { // old steps go first when the window is small; what the template is like now can be listed again
			n, err := m.Count(ctx, r)
			if err != nil {
				return "", err
			}
			if n <= room {
				break
			}
			if len(r.Messages) < start+2 {
				return "", llm.ErrTooLong
			}
			r.Messages = append(r.Messages[:start:start], r.Messages[start+2:]...)
		}
		a, err := m.Generate(ctx, r, nil)
		if err != nil {
			return "", err
		}
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		if len(a.Calls) == 0 || r.NoCall {
			return w.answer(strings.TrimSpace(a.Text)), nil
		}
		c := a.Calls[0]
		result, err := w.use(c)
		if err != nil {
			no := (*report.Refused)(nil)
			if !errors.As(err, &no) {
				return "", err
			}
			result = lang.T("Chưa làm được: %s", no.Text)
			failures++
		} else {
			failures = 0
		}
		r.Messages = append(r.Messages, llm.Message{Role: "assistant", Content: a.Text, Thinking: a.Thinking, Calls: []llm.Call{c}}, llm.Message{Role: "tool", CallID: c.ID, Content: result})
		r.NoCall = round+2 >= mostRounds || failures >= mostFailures
	}
}

// answer never lets a claim stand that nothing happened for.
func (w *helper) answer(text string) string {
	switch {
	case len(w.changes) > 0 && text == "":
		return lang.T("Đã sửa xong. Bạn xem thử rồi quyết định nhé.")
	case len(w.changes) == 0 && text == "":
		return lang.T("Tôi chưa sửa được theo ý này. Bạn cho biết rõ hơn muốn sửa phần nào và đổi thành gì nhé.")
	case len(w.changes) == 0 && claims(text):
		return lang.T("Tôi chưa đổi gì cả. Bạn cho biết rõ hơn muốn sửa phần nào và đổi thành gì nhé.")
	}
	return text
}

// claimed is how a model says in English that it did something. "I haven't changed" and "I couldn't" are no claims, "part 2 is hidden" neither.
var claimed = regexp.MustCompile(`(?i)\b(?:i|i've|i have|it's|it is|has been|have been|was|were)(?: now| just| already| successfully)? (?:changed|updated|renamed|added|hidden|moved|replaced|removed|set|switched|done)\b|^(?:done|changed|updated|renamed|added|hid|moved|replaced|removed|switched)\b`)

func claims(text string) bool {
	if lang.IsEnglish() && claimed.MatchString(strings.ReplaceAll(text, "’", "'")) {
		return true
	}
	text = strings.ToLower(text)
	for _, w := range []string{"đã đổi", "đã sửa", "đã thêm", "đã ẩn", "đã chuyển", "đã thay", "đã bỏ", "đã xong"} {
		if strings.Contains(text, w) {
			return true
		}
	}
	return false
}

// list writes the template down for the model.
func (w *helper) list() string {
	var b strings.Builder
	b.WriteString(lang.T("Các phần:\n"))
	for i, o := range w.book.Outline(w.now) {
		fmt.Fprintf(&b, "%d. %s", i+1, o.Title)
		for _, p := range [][2]string{{"dạng", o.Form}, {"số liệu", o.Metric}, {"chia theo", o.By}, {"chia màu theo", o.Split}, {"thời gian", o.Grain}, {"dạng khác", strings.Join(o.Forms, "/")}} {
			if p[1] != "" {
				b.WriteString("; " + lang.As("list", p[0]) + ": " + p[1])
			}
		}
		if o.Hidden {
			b.WriteString("; " + lang.T("đang ẩn"))
		}
		if o.Missing != "" {
			b.WriteString("; " + lang.T("không hiện vì thiếu cột %s", o.Missing))
		}
		if o.ID == w.selected {
			b.WriteString("; " + lang.T("người dùng đang chọn phần này"))
		}
		if o.ID == w.touched {
			b.WriteString("; " + lang.T("vừa được sửa"))
		}
		b.WriteString("\n")
	}
	b.WriteString(lang.T("Số liệu dùng được:"))
	for _, m := range w.book.Metrics(w.now) {
		b.WriteString(" " + m.ID + " (" + m.Name + ");")
	}
	b.WriteString("\n" + lang.T("Chia theo được:"))
	for _, g := range w.book.Groups(w.now, "") {
		b.WriteString(" " + g.Role + " (" + g.Name + ");")
	}
	return b.String()
}
