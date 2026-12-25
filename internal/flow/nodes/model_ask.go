package nodes

import (
	"context"
	"math"
	"strings"

	"localai/internal/flow"
	"localai/internal/lang"
	"localai/internal/llm"
)

func aiNode(m flow.Manifest) flow.Manifest {
	m.Version, m.Group, m.Can = 1, "ai", flow.Can{Role: string(llm.Chat), Heavy: true}
	return m
}

// answerLength is what a model is told about the length, and the tokens it gets for it.
type answerLength struct {
	words  string
	tokens int
}

var (
	personas = map[string]string{
		"general":    "Bạn là trợ lý chung, viết rõ ràng và dễ hiểu.",
		"accountant": "Bạn là kế toán cẩn thận: chỉ dùng con số có trong dữ liệu, không ước chừng, thấy số không khớp thì nói ra.",
		"seller":     "Bạn là người viết bài bán hàng: câu ngắn, gần gũi, nói đúng ích lợi cho khách, không nói quá.",
	}
	lengths = map[string]answerLength{
		"short": {"Viết ngắn, khoảng 100 chữ.", 600}, "medium": {"Viết vừa đủ, khoảng 300 chữ.", 1600}, "long": {"Viết đầy đủ, khoảng 800 chữ.", 4000}, // twice the length that is asked for, so that few answers are cut off
	}
	looks = map[string]string{
		"markdown": "Trình bày bằng Markdown khi cần tiêu đề, danh sách hoặc bảng. Viết ký hiệu bình thường như → và ×, không dùng mã LaTeX.",
		"plain":    "Viết thành câu bình thường, viết hoa đúng chính tả, không dùng ký hiệu định dạng nào.", // "chữ thường" makes models leave out all capitals
		"list":     "Trả lời bằng một danh sách, mỗi ý một dòng bắt đầu bằng \"- \".",
	}
	tongues = map[string]string{"vi": "Trả lời bằng tiếng Việt.", "en": "Trả lời bằng tiếng Anh.", "prompt": ""}
)

// lengthFor grows with the material, but slower: a page keeps about a third of its words, twenty pages a sixth. most is how many tokens the model can give for an answer.
func lengthFor(list []material, most int) answerLength {
	n := 0
	for _, m := range list {
		n += len(strings.Fields(m.text))
	}
	words := min(max(int(1.4*math.Pow(float64(n), 0.75))/10*10, 50), 1500)
	words = max(min(words, (most-600)/8), 50)
	return answerLength{lang.T("Viết khoảng %d chữ, đủ ý quan trọng hơn là ngắn.", words), 600 + 8*words} // tables and headings take many tokens, and a cut answer is lost
}

const onlyAsked = "Chỉ viết đúng phần được yêu cầu, không mở đầu, không giải thích cách làm. Không bịa số liệu, ngày tháng hay tên người."

const mergeWords = "Gộp các phần thành một bài liền mạch, bỏ ý trùng."

const thinking = 4096 // tokens a model may think before it answers

// longText are the settings for a text that does not fit in the window.
func longText(choices ...string) flow.Setting {
	return flow.Setting{ID: "too_long", Title: "Khi văn bản quá dài với mô hình", Advanced: true, Control: flow.CtlSelect, Default: "split", Options: options(choices...)}
}

func aiAsk(source llm.Source) flow.Definition {
	return flow.Definition{
		Manifest: aiNode(flow.Manifest{Type: "ai.ask", Icon: "message-square", Title: "Hỏi mô hình", About: "Viết, tóm tắt, trả lời theo lời dặn", Words: []string{"tóm tắt", "viết", "soạn thư", "trả lời", "bài đăng"},
			Inputs:  []flow.Port{{ID: "t", Title: "Chữ", Kinds: []flow.Kind{flow.Text, flow.Transcript}, Optional: true}, {ID: "b", Title: "Bảng", Kinds: []flow.Kind{flow.Table}, Optional: true}},
			Outputs: []flow.Output{{ID: "o", Title: "Trả lời", Kind: flow.Text}},
			Settings: append([]flow.Setting{
				modelSetting(),
				{ID: "prompt", Title: "Lời dặn", Control: flow.CtlPrompt, Required: true, Portable: true, Max: num(20_000)},
				{ID: "role", Title: "Vai trò", Control: flow.CtlSelect, Default: "general", Options: options("general", "Trợ lý chung", "accountant", "Kế toán cẩn thận", "seller", "Người viết bài bán hàng")},
				{ID: "length", Title: "Độ dài câu trả lời", Control: flow.CtlSegmented, Default: "medium", Options: options("short", "Ngắn", "medium", "Vừa", "long", "Dài", "auto", "Theo tài liệu")},
			}, advanced(
				flow.Setting{ID: "temperature", Title: "Độ sáng tạo", Hint: "Thấp thì bám sát dữ liệu, cao thì phóng khoáng hơn", Control: flow.CtlSlider, Default: 0.3, Min: num(0), Max: num(1.5), Portable: true},
				toggle("think", "Suy nghĩ kỹ trước khi trả lời", false),
				flow.Setting{ID: "format", Title: "Định dạng câu trả lời", Control: flow.CtlSegmented, Default: "markdown", Options: options("markdown", "Có định dạng", "plain", "Không định dạng", "list", "Danh sách")},
				flow.Setting{ID: "language", Title: "Ngôn ngữ trả lời", Control: flow.CtlSegmented, Default: "vi", English: "en", Options: options("vi", "Tiếng Việt", "en", "Tiếng Anh", "prompt", "Theo lời dặn")},
				flow.Setting{ID: "figures", Title: "Con số không có trong tài liệu", Hint: "App tự đối chiếu số và ngày trong câu trả lời với tài liệu", Control: flow.CtlSelect, Default: "note", Options: options("note", "Ghi chú ở cuối", "fix", "Cho mô hình sửa một lần rồi mới ghi chú", "off", "Không đối chiếu")},
				longText("split", "Chia phần, làm từng phần rồi gộp", "summarise", "Tóm từng phần rồi mới hỏi", "head", "Chỉ lấy phần đầu, có ghi chú", "fail", "Dừng và báo lỗi"),
				flow.Setting{ID: "part", Title: "Mỗi phần chiếm", Hint: "Phần bộ nhớ của mô hình dành cho mỗi đoạn", Control: flow.CtlSlider, Default: 50, Min: num(30), Max: num(70), Unit: "%"},
				flow.Setting{ID: "overlap", Title: "Phần lặp lại giữa hai đoạn", Control: flow.CtlSlider, Default: 10, Min: num(0), Max: num(20), Unit: "%"},
				flow.Setting{ID: "merge", Title: "Lời dặn khi gộp", Control: flow.CtlTextarea, Default: mergeWords, Max: num(5000), ShowIf: map[string]string{"too_long": "split"}},
			)...)}),
		Run: func(ctx context.Context, c *flow.Call) (map[string]flow.Value, error) {
			ask, list, err := instruction(c, "prompt")
			if err != nil {
				return nil, err
			}
			if s := c.In["t"].Text(); strings.TrimSpace(s) != "" {
				list = append(list, material{name: lang.T("Chữ"), text: s})
			}
			if g, ok := c.In["b"].Grid(); ok {
				list = append(list, asMaterial(g))
			}
			s, length := c.Settings, lengths[c.Settings.Text("length")]
			length.words = lang.T(length.words)
			system := lang.T(personas[s.Text("role")]) + "\n" + lang.T(onlyAsked) + "\n" + lang.T(looks[s.Text("format")])
			t, release, err := open(ctx, source, c, system, length.tokens)
			if err != nil {
				return nil, err
			}
			defer release()
			if s.Text("length") == "auto" {
				length = lengthFor(list, t.m.Window()/3)
				t.MaxTokens = min(length.tokens, t.m.Window()/3)
			}
			t.Temperature = s.Number("temperature")
			if s.On("think") {
				t.Think, t.MaxTokens = true, min(length.tokens+thinking, t.m.Window()/2)
			}
			end := "\n" + strings.TrimSpace(length.words+" "+lang.T(tongues[s.Text("language")]))
			answer, err := longAnswer(t, c, list, ask, end)
			if err != nil {
				return nil, err
			}
			return out("o", flow.TextValue(checkFigures(t, s.Text("figures"), list, ask, end, answer))), nil
		},
	}
}

// longAnswer answers a question about material of any length. end goes only to the questions whose answers are shown.
func longAnswer(t *talk, c *flow.Call, list []material, ask, end string) (string, error) {
	fits, err := t.fits(question(list, ask+end))
	if err != nil {
		return "", err
	}
	way := c.Settings.Text("too_long")
	if fits {
		return t.say(question(list, ask+end))
	}
	if len(list) == 0 || way == "fail" {
		return "", flow.Fail("too_long")
	}
	if way == "head" {
		return firstPart(t, list, ask+end)
	}
	part := "Đây là phần %d trên %d của một nội dung dài. Chỉ làm với phần này, bản đầy đủ sẽ được gộp sau. Việc cần làm: %s"
	last := ask
	if way == "summarise" {
		part = "Đây là phần %d trên %d của một nội dung dài. Tóm tắt phần này thật đủ ý, giữ nguyên mọi con số, ngày tháng và tên riêng. Bản tóm tắt sẽ được dùng để trả lời: %s"
	} else {
		last = c.Settings.Text("merge") + "\n" + lang.T("Các phần trên được viết theo lời dặn này: %s", ask)
	}
	for round := range 4 {
		parts, err := t.divide(list, t.m.Window()*int(c.Settings.Number("part"))/100, c.Settings.Number("overlap")/100)
		if err != nil {
			return "", err
		}
		var next []material
		size := 0
		for i, p := range parts {
			answer, err := t.say(question(p, lang.T(part, i+1, len(parts), ask)))
			if err != nil {
				return "", err
			}
			next = append(next, material{name: lang.T("Phần %d", i+1), text: answer})
			size += len(answer)
			if round == 0 && c.Progress != nil {
				c.Progress(float64(i+1) / float64(len(parts)+1))
			}
		}
		if fits, err := t.fits(question(next, last+end)); err != nil {
			return "", err
		} else if fits {
			return t.say(question(next, last+end))
		}
		before := 0
		for _, m := range list {
			before += len(m.text)
		}
		if size >= before*9/10 { // it would never end
			break
		}
		list = next
	}
	return "", flow.Fail("too_long")
}

func firstPart(t *talk, list []material, ask string) (string, error) {
	for share := 80; share >= 20; share -= 20 {
		parts, err := t.divide(list, t.room()*share/100, 0)
		if err != nil {
			return "", err
		}
		if ok, err := t.fits(question(parts[0], ask)); err != nil {
			return "", err
		} else if ok {
			answer, err := t.say(question(parts[0], ask))
			return answer + "\n\n" + lang.T("(Ghi chú: nội dung quá dài với mô hình nên phần trả lời này chỉ dựa trên đoạn đầu.)"), err
		}
	}
	return "", flow.Fail("too_long")
}
