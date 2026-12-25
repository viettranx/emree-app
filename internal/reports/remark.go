package reports

import (
	"context"
	"encoding/json"
	"slices"
	"strings"

	"localai/internal/grounding"
	"localai/internal/lang"
	"localai/internal/llm"
	"localai/internal/report"
)

const (
	remarkEvent = "report.remark"
	steady      = 0.3
	mostWords   = 600 // letters of one point
	mostPoints  = 6

	task = "Đây là số liệu máy đã tính đúng. Viết ngắn bằng tiếng Việt, chỉ nói điều thấy được trong số liệu, chép đúng từng con số. Không tự tính thêm, không đoán lý do. Mục nào không có gì đáng nói thì để trống."
)

// WriteRemark lets the model write the texts of a report in the background. The next View of the same numbers has them.
func (d *Desk) WriteRemark(id string, q Query) error {
	s, err := d.session(id)
	if err != nil {
		return err
	}
	if err := q.check(); err != nil {
		return err
	}
	s.mu.Lock()
	l := s.look(s.tpl.Template, q, d.today())
	fields := l.asked()
	empty := l.book.Look(l.Template, l.in).Empty
	l.in.Fields, l.in.NoDetail = nil, true
	words := ""
	if !empty {
		words = report.Words(l.book.Build(l.Template, l.in))
	}
	s.mu.Unlock()
	switch {
	case empty:
		return ErrNothing
	case len(fields) == 0:
		return ErrNoRemark
	}
	tell := func(state string, err error) { d.o.Emit(remarkEvent, RemarkEvent{id, state, codeOf(err)}) }
	var got map[string]any
	return d.begin(&s.job, func(ctx context.Context) (err error) {
		tell("writing", nil)
		got, err = d.write(ctx, words, fields, l.Listed)
		return err
	}, func(err error) {
		if err != nil {
			tell("failed", err)
			return
		}
		s.mu.Lock()
		if s.remarks == nil {
			s.remarks = map[string]map[string]any{}
		}
		s.remarks[q.key()] = got
		s.mu.Unlock()
		tell("done", nil)
	})
}

// StopRemark ends the writing. It is no error when there is none.
func (d *Desk) StopRemark(id string) error {
	s, err := d.session(id)
	if err == nil {
		s.job.end()
	}
	return err
}

// asked are the texts that stand somewhere in the report. Minutes of a meeting are made of what was said there, which a table does not hold.
func (l look) asked() (out []report.Field) {
	if len(l.Head) > 0 {
		return nil
	}
	for _, f := range l.Fields {
		if slices.ContainsFunc(l.Blocks, func(s report.Step) bool { return s.Field == f.ID && !s.Hidden }) {
			out = append(out, f)
		}
	}
	return out
}

func (d *Desk) write(ctx context.Context, words string, fields []report.Field, listed func(field string) bool) (map[string]any, error) {
	m, release, err := d.o.Chat.Use(ctx, llm.Chat)
	if err != nil {
		return nil, err
	}
	defer release()
	source := grounding.New(words)
	longest, room := llm.Share(m.Window())
	r := llm.Request{MaxTokens: min(longest, 1500), Temperature: steady, Schema: schemaOf(fields, listed)}
	doubts := []string{}
	var got map[string]any
	for range 2 { // once more when a number stands nowhere in the figures
		ask := lang.T(task)
		for _, f := range fields {
			ask += "\n- " + f.ID + " (" + f.Title + "): " + f.About
		}
		if len(doubts) > 0 {
			ask += "\n" + lang.T("Các số sau không có trong số liệu, đừng dùng: %s.", strings.Join(doubts[:min(len(doubts), 8)], "; "))
		}
		if r.Messages, err = fitting(ctx, m, r, words, ask, room); err != nil {
			return nil, err
		}
		a, err := m.Generate(ctx, r, nil)
		if err != nil {
			return nil, err
		}
		texts := map[string]any{}
		if json.Unmarshal([]byte(a.Text), &texts) != nil {
			continue
		}
		var left []string
		if got, left = grounded(source, texts, fields); len(left) == 0 && len(got) > 0 {
			return got, nil
		}
		doubts = left
	}
	if len(got) == 0 {
		return nil, ErrNoWords
	}
	return got, nil
}

// fitting puts the figures into the question, and fewer of them when the window is small: the most important ones come first.
func fitting(ctx context.Context, m llm.Model, r llm.Request, words, ask string, room int) ([]llm.Message, error) {
	for {
		list := []llm.Message{{Role: "user", Content: llm.Frame(lang.T("Số liệu báo cáo"), words) + "\n\n" + lang.T(llm.OnlyData) + "\n\n" + ask}}
		r.Messages = list
		n, err := m.Count(ctx, r)
		if err != nil {
			return nil, err
		}
		if n <= room {
			return list, nil
		}
		lines := strings.Split(words, "\n")
		if len(lines) < 4 {
			return nil, llm.ErrTooLong
		}
		words = strings.Join(lines[:len(lines)*2/3], "\n")
	}
}

func schemaOf(fields []report.Field, listed func(field string) bool) json.RawMessage {
	props, ids := map[string]any{}, []string{}
	for _, f := range fields {
		props[f.ID], ids = map[string]any{"type": "string"}, append(ids, f.ID)
		if listed(f.ID) {
			props[f.ID] = map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "maxItems": mostPoints}
		}
	}
	b, _ := json.Marshal(map[string]any{"type": "object", "properties": props, "required": ids, "additionalProperties": false})
	return b
}

// grounded keeps the sentences whose every number stands in the figures, and names the numbers of the others.
func grounded(source *grounding.Source, texts map[string]any, fields []report.Field) (map[string]any, []string) {
	got, doubts := map[string]any{}, []string{}
	for _, f := range fields {
		points, many := texts[f.ID].([]any)
		if !many {
			points = []any{texts[f.ID]}
		}
		var kept []string
		for _, p := range points {
			s, _ := p.(string)
			text, wrong := source.Keep(s, mostWords)
			if doubts = append(doubts, wrong...); text != "" {
				kept = append(kept, text)
			}
		}
		if many && len(kept) > 0 {
			got[f.ID] = kept
		} else if len(kept) > 0 {
			got[f.ID] = kept[0]
		}
	}
	return got, doubts
}
