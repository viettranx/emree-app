package assist

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"localai/internal/flow"
	"localai/internal/lang"
	"localai/internal/llm"
)

const (
	maxQuestion = 4000 // letters
	maxTurn     = 1500 // letters of an earlier message
	maxTurns    = 12   // earlier questions with their answers
	maxAbout    = 5    // chosen nodes that are shown in full
	maxErrors   = 10   // different errors of a run
)

const rules = `Bạn là trợ lý quy trình trong app. Người dùng không rành kỹ thuật. Bạn giải thích, sửa hoặc dựng quy trình trên một bản nháp. Họ xem bản nháp rồi mới quyết định dùng hay không.

Quy trình gồm các ô nối nhau bằng dây. Dây viết id.cổng>id.cổng, ví dụ read.t>sum.t.
- Người dùng chỉ hỏi thì trả lời ngay, không sửa gì.
- Muốn sửa hay dựng thì gọi công cụ luôn, mỗi lần một việc. Không viết quy trình ra bằng chữ, không nói là đã sửa khi chưa gọi công cụ.
- Chưa rõ một loại ô có cổng hay mục gì thì gọi find_nodes. Không tự bịa loại ô, cổng hay mục.
- Chỉ đổi đúng điều được nhờ, giữ nguyên mọi ô khác.
- Quy trình cần ô đưa dữ liệu vào và ô out.show để hiện kết quả.
- Trong lời dặn và mẫu, {{v_ten}} là chỗ trống nhận dây ở cổng v_ten.
- Không loại ô nào làm được thì nói thật là app chưa có, rồi gợi ý cách gần nhất.
- Thiếu điều quan trọng mới dùng ask_person, và hỏi trước khi sửa.
- Chọn tệp, thư mục và mô hình là việc của người dùng. Bạn không lưu và không chạy quy trình được.
- Công cụ báo lỗi thì làm theo lời báo.
- Xong thì trả lời bằng tiếng Việt dễ hiểu, 1 đến 4 câu: đã đổi gì, còn gì họ phải làm. Gọi ô theo tên, không nhắc id, cổng hay tên công cụ.

Các loại ô:
`

const templates = `
Quy trình đang trống. Trước tiên xem các mẫu dưới đây. Có mẫu làm gần đúng việc cần làm thì gọi start_from trước, rồi sửa mẫu cho hợp. Không mẫu nào gần thì mới dựng từng ô.
Các mẫu cho start_from:
`

// system holds only what comes from the app. Everything of a workflow is data and goes into the message of the person, inside a frame.
func (c *catalogue) system(fresh bool) string {
	var b strings.Builder
	b.WriteString(lang.T(rules))
	for _, m := range c.list {
		b.WriteString(m.Type + " " + m.Title + "\n")
	}
	if fresh {
		b.WriteString(lang.T(templates))
		for _, w := range c.ready {
			fmt.Fprintf(&b, "%s: %s. %s\n", w.ID, w.Name, w.About)
		}
	}
	return b.String()
}

// talk is what one answer sends to the model.
type talk struct {
	*draft
	q     Question
	fresh bool
	run   string        // what went wrong in the run that is shown
	pairs [][2]string   // earlier questions with their answers
	note  string        // what the app adds to the question, after the draft was sent back
	head  []llm.Message // rules, earlier messages, and the question with the draft as it was then
	work  []llm.Message // calls with their results since then
	// called are the calls in work. Doing one again on the same draft helps nobody.
	called map[string]bool
}

func newTalk(d *draft, q Question, run string) *talk {
	t := &talk{draft: d, q: q, run: run, fresh: len(q.Graph.Nodes) == 0}
	// The templates of some models refuse two messages of one side in a row, so a question without an answer is left out.
	for i := 0; i+1 < len(q.Turns); i++ {
		if a, b := q.Turns[i], q.Turns[i+1]; a.Person && !b.Person && strings.TrimSpace(a.Text) != "" && strings.TrimSpace(b.Text) != "" {
			t.pairs = append(t.pairs, [2]string{shorten(a.Text, maxTurn, "…"), shorten(b.Text, maxTurn, "…")})
		}
	}
	t.pairs = t.pairs[max(0, len(t.pairs)-maxTurns):]
	return t
}

func (t *talk) build(from, most int) []llm.Message {
	out := []llm.Message{{Role: "system", Content: t.system(t.fresh)}}
	for _, p := range t.pairs[from:] {
		out = append(out, llm.Message{Role: "user", Content: p[0]}, llm.Message{Role: "assistant", Content: p[1]})
	}
	parts := []string{llm.Frame(lang.T("Bản nháp quy trình"), t.describe(t.now, most))}
	var chosen []string
	for _, id := range t.q.About {
		if n := node(t.now, id); n != nil && len(chosen) < maxAbout {
			chosen = append(chosen, t.line(n, max(4*most, 100)))
		}
	}
	if len(chosen) > 0 {
		parts = append(parts, llm.Frame(lang.T("Ô người dùng đang chọn"), strings.Join(chosen, "\n")))
	}
	if t.run != "" {
		parts = append(parts, llm.Frame(lang.T("Lỗi của lần chạy đang xem"), t.run))
	}
	_, list := t.reg.Check(t.now)
	list = slices.DeleteFunc(list, func(p flow.Problem) bool { return p.Warning || p.Code == "empty" })
	if len(list) > 0 {
		parts = append(parts, llm.Frame(lang.T("Chỗ khiến bản nháp chưa chạy được"), t.bullets(list)))
	}
	if t.note != "" {
		if done := t.done(); done != "" {
			parts = append(parts, llm.Frame(lang.T("Bạn đã làm trên bản nháp"), done))
		}
	}
	ask := lang.T(llm.OnlyData) + "\n\n" + lang.T("Yêu cầu: %s", t.q.Text)
	if t.note != "" {
		ask += "\n\n" + t.note
	}
	return append(out, llm.Message{Role: "user", Content: strings.Join(append(parts, ask), "\n\n")})
}

// done says in short what is different by now.
func (t *talk) done() string {
	var b strings.Builder
	for _, c := range t.changes() {
		what := map[string]string{"add": "- đã thêm %s", "change": "- đã đổi %s", "remove": "- đã bỏ %s", "rename": "- đã đổi tên quy trình %s"}[c.Kind]
		b.WriteString(lang.T(what, label(c.Node)) + "\n")
	}
	return b.String()
}

// fits counts with the tokenizer of the model.
func (t *talk) fits(ctx context.Context, m llm.Model, ask llm.Request, room int) (bool, error) {
	size := 0
	for _, x := range ask.Messages {
		size += len(x.Content)
	}
	if size/50 > room { // no token has that many letters; counting a very long text takes long
		return false, nil
	}
	n, err := m.Count(ctx, ask)
	return n <= room, err
}

// begin writes the prompt with the draft as it is now. Old messages go first, then the long values of settings. A quarter of the room stays free for the work when that is possible.
func (t *talk) begin(ctx context.Context, m llm.Model, ask llm.Request, room int) error {
	t.work, t.called = nil, map[string]bool{}
	for _, most := range []int{200, 60, 0} {
		for from := 0; ; from++ {
			ask.Messages = t.build(from, most)
			wanted := room * 3 / 4
			if most == 0 && from == len(t.pairs) {
				wanted = room
			}
			ok, err := t.fits(ctx, m, ask, wanted)
			if err != nil {
				return err
			}
			if ok {
				t.pairs, t.head = t.pairs[from:], ask.Messages // what was left out stays out
				return nil
			}
			if from == len(t.pairs) {
				t.pairs = nil
				break
			}
		}
	}
	return llm.ErrTooLong
}

const goOn = "(App: bạn đang sửa dở. Bản nháp ở trên đã có những gì bạn làm. Hãy làm nốt phần còn thiếu bằng công cụ, xong thì trả lời người dùng.)"

// room makes sure that the next question to the model fits. When the work got too long, it begins again from the draft, with only the last result.
func (t *talk) room(ctx context.Context, m llm.Model, ask llm.Request, room int) ([]llm.Message, error) {
	ask.Messages = slices.Concat(t.head, t.work)
	if ok, err := t.fits(ctx, m, ask, room); ok || err != nil {
		return ask.Messages, err
	}
	last := t.work[max(0, len(t.work)-2):]
	if t.note == "" {
		t.note = lang.T(goOn)
	}
	if err := t.begin(ctx, m, ask, room); err != nil {
		return nil, err
	}
	for _, work := range [][]llm.Message{last, nil} {
		t.work = work
		ask.Messages = slices.Concat(t.head, t.work)
		if ok, err := t.fits(ctx, m, ask, room); ok || err != nil {
			return ask.Messages, err
		}
	}
	return nil, llm.ErrTooLong
}

// errorsOf lists the errors of a run, each once.
func (d *draft) errorsOf(v flow.RunView) string {
	var list []string
	for _, e := range v.Errors {
		if l := "- " + label(e.Node) + ": " + shorten(strings.Join(strings.Fields(e.Message), " "), 300, "…"); !slices.Contains(list, l) && len(list) < maxErrors {
			list = append(list, l)
		}
	}
	if len(list) == 0 && v.Message != "" {
		list = append(list, "- "+shorten(v.Message, 300, "…"))
	}
	return strings.Join(list, "\n")
}
