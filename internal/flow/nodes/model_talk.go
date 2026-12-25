package nodes

import (
	"context"
	"strings"
	"unicode/utf8"

	"localai/internal/flow"
	"localai/internal/lang"
	"localai/internal/llm"
)

// material is data for a question: a text, or the rows of a table with their head.
type material struct{ name, head, text string }

// question builds the message. Nothing of the material gets into the system message, and none of it can end its own frame.
func question(list []material, ask string) string {
	if len(list) == 0 {
		return ask
	}
	var b strings.Builder
	for _, m := range list {
		text := m.text
		if m.head != "" {
			text = m.head + "\n" + text
		}
		b.WriteString(llm.Frame(m.name, text) + "\n\n")
	}
	return b.String() + lang.T(llm.OnlyData) + "\n\n" + lang.T("Yêu cầu: %s", ask)
}

// talk asks one loaded model.
type talk struct {
	ctx context.Context
	m   llm.Model
	llm.Request
	system string
}

func (t *talk) request(user string) llm.Request {
	r := t.Request
	r.Messages = []llm.Message{{Role: "system", Content: t.system}, {Role: "user", Content: user}}
	return r
}

// room is how many tokens a question can have. A small share stays free for differences in counting.
func (t *talk) room() int { return t.m.Window() - t.MaxTokens - t.m.Window()*3/100 }

func (t *talk) fits(user string) (bool, error) {
	if t.room() < 1 {
		return false, nil
	}
	if len(user)/50 > t.room() { // no token has that many letters; counting a very long text takes long
		return false, nil
	}
	n, err := t.m.Count(t.ctx, t.request(user))
	return n <= t.room(), told(err)
}

func (t *talk) say(user string) (string, error) {
	if ok, err := t.fits(user); err != nil {
		return "", err
	} else if !ok {
		return "", flow.Fail("too_long")
	}
	a, err := t.m.Generate(t.ctx, t.request(user), nil)
	switch {
	case err != nil:
		return "", told(err)
	case a.Stop == llm.StopLength:
		return "", flow.Fail("answer_cut")
	case strings.TrimSpace(a.Text) == "":
		return "", &flow.Failure{Code: "answer_empty"}
	}
	return strings.TrimSpace(a.Text), nil
}

// bytesFor says how many bytes of a text make a number of tokens, a little less to be safe.
func (t *talk) bytesFor(text string, tokens int) (int, error) {
	sample := cut(text, 20_000)
	n, err := t.m.Count(t.ctx, llm.Request{Messages: []llm.Message{{Role: "user", Content: sample}}})
	if err != nil {
		return 0, told(err)
	}
	return max(200, int(float64(len(sample))/float64(max(n, 1))*float64(tokens)*0.9)), nil
}

// cut returns the start of a text, up to the end of a letter.
func cut(s string, most int) string {
	if len(s) <= most {
		return s
	}
	for most > 0 && !utf8.RuneStart(s[most]) {
		most--
	}
	return s[:most]
}

// chop divides a text at the ends of lines, or of words when a line is too long. overlap is the share of a part that comes again in the next one.
func chop(text string, size int, overlap float64) []string {
	var out []string
	for start := 0; ; {
		rest := text[start:]
		if len(rest) <= size {
			return append(out, rest)
		}
		part := cut(rest, size)
		for _, sign := range []string{"\n", ". ", " "} {
			if i := strings.LastIndex(part, sign); i > len(part)/2 {
				part = part[:i+len(sign)]
				break
			}
		}
		out = append(out, part)
		next := start + len(part)
		if back := int(float64(len(part)) * overlap); back > 0 { // begin at the start of a word
			if i := strings.IndexAny(text[next-back:next], " \n"); i >= 0 {
				next += i + 1 - back
			}
		}
		start = next
	}
}

const mostParts = 200

// divide shares material out over several questions, with about the given number of tokens in each.
func (t *talk) divide(list []material, tokens int, overlap float64) ([][]material, error) {
	var all strings.Builder
	for _, m := range list {
		if all.WriteString(m.text); all.Len() > 20_000 {
			break
		}
	}
	size, err := t.bytesFor(all.String(), tokens)
	if err != nil {
		return nil, err
	}
	var out [][]material
	left := 0
	for _, m := range list {
		for _, s := range chop(m.text, max(size-len(m.head), 200), overlap) {
			if len(out) == 0 || left < len(s)+len(m.head) {
				out, left = append(out, nil), size
			}
			left -= len(s) + len(m.head)
			out[len(out)-1] = append(out[len(out)-1], material{m.name, m.head, s})
		}
	}
	if len(out) > mostParts {
		return nil, flow.Fail("too_long")
	}
	return out, nil
}

// open loads the model that the node names.
func open(ctx context.Context, source llm.Source, c *flow.Call, system string, answer int) (*talk, func(), error) {
	m, release, err := source.Use(llm.Prefer(ctx, c.Settings.Text("model")), llm.Chat)
	if err != nil {
		return nil, nil, told(err)
	}
	return &talk{ctx, m, llm.Request{MaxTokens: min(answer, m.Window()/3)}, system}, release, nil
}

const mostInline = 200 // letters

// instruction writes out a prompt. A value that is short and on one line stands in the sentence. Anything longer becomes material of its own, and the sentence names it.
func instruction(c *flow.Call, setting string) (string, []material, error) {
	var b strings.Builder
	var list []material
	known := map[string]bool{}
	for _, g := range c.Settings.Segments(setting) {
		if g.Var == "" && g.Field == "" {
			b.WriteString(g.Text)
			continue
		}
		s := lookup(c, g, "")
		if s == "" {
			s = g.Empty
		}
		name := g.Label
		if name == "" {
			if name = g.Field; name == "" {
				name = strings.TrimPrefix(g.Var, "v_")
			}
		}
		if s == "" {
			return "", nil, flow.Fail("variable_empty", "name", name)
		}
		if strings.Contains(s, "\n") || utf8.RuneCountInString(s) > mostInline {
			if !known[g.Var+"."+g.Field] {
				known[g.Var+"."+g.Field] = true
				m := material{name: name, text: s}
				if t, ok := c.In[g.Var].Grid(); ok {
					m = asMaterial(t)
					m.name = name
				}
				list = append(list, m)
			}
			s = "“" + name + "”"
		}
		b.WriteString(s)
	}
	return strings.TrimSpace(b.String()), list, nil
}

// asMaterial is a table for a model, with the sums that small models get wrong.
func asMaterial(g flow.Grid) material {
	head, rows := markdown(g, "/")
	var sums []string
	for i, name := range g.Columns {
		t := total{}
		texts := 0
		for _, r := range g.Rows {
			if !t.add(r[i]) {
				texts++
			}
		}
		if t.numbers >= 3 && texts == 0 && !counting(g.Rows, i) {
			sums = append(sums, lang.T("cột “%s” tổng %s, nhỏ nhất %s, lớn nhất %s", name, lang.Number(tidy(t.sum)), lang.Number(t.min), lang.Number(t.max)))
		}
	}
	if len(sums) > 0 {
		head = lang.T("Máy đã tính đúng cho cả %d dòng: %s.", len(g.Rows), strings.Join(sums, "; ")) + "\n" + head
	}
	return material{lang.T("Bảng"), head, strings.Join(rows, "\n")}
}

// counting is true for 1, 2, 3 and so on, also for years: a sum of them says nothing.
func counting(rows [][]any, column int) bool {
	for i := 1; i < len(rows); i++ {
		a, ok1 := rows[i-1][column].(float64)
		b, ok2 := rows[i][column].(float64)
		if !ok1 || !ok2 || b != a+1 {
			return false
		}
	}
	return true
}
