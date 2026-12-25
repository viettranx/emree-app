package reports

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"localai/internal/lang"
	"localai/internal/llm"
	"localai/internal/report"
)

const (
	guessSamples = 4
	mostColumns  = 40 // of a table, in one question
	otherNames   = 5  // of a role, to say what it is
	none         = "-"

	guessTask = "Đây là các cột của một bảng, mỗi cột có vài giá trị mẫu. Với từng mục dưới đây, chọn cột có đúng ý nghĩa đó, dựa vào tên cột và giá trị mẫu. Mỗi cột chỉ dùng một lần. Không có cột nào hợp hoặc không chắc thì ghi \"-\"."
)

// Guess lets the model say what columns with unusual names could be. It decides nothing: the code keeps only what the cells can be, and the person says yes with Assign.
// The answer is kept for the same question. It is short work, so nothing but the end of the app or of the call stops it.
func (d *Desk) Guess(ctx context.Context, id, of string) ([]Guessed, error) {
	s, err := d.session(id)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	if s.found == nil {
		s.assign()
	}
	i := max(0, slices.IndexFunc(s.tpl.Tables, func(t report.TableSpec) bool { return t.ID == of }))
	spec := s.spec(i)
	n, ok := s.at[spec.ID]
	if !ok {
		s.mu.Unlock()
		return nil, ErrTable
	}
	table, roles, said := s.sheets[n].Table, s.found[spec.ID].Roles, s.said[spec.ID]
	open := slices.DeleteFunc(slices.Clone(spec.Roles), func(role string) bool {
		_, decided := said[role]
		return decided || roles[role] != ""
	})
	slices.SortStableFunc(open, func(a, b string) int { return rank(spec, a) - rank(spec, b) })
	free := unused(spec, table, roles)
	b, _ := json.Marshal([]any{spec.ID, open, free})
	key := string(b)
	known, done := s.guesses[key]
	s.mu.Unlock()
	if done || len(open) == 0 || len(free) == 0 {
		return list(known), nil
	}

	d.mu.Lock()
	if d.closed {
		d.mu.Unlock()
		return nil, ErrClosed
	}
	d.work.Add(1)
	d.mu.Unlock()
	defer d.work.Done()
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	defer context.AfterFunc(d.all, stop)()
	got, err := d.guess(ctx, table, open, free)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.guesses == nil {
		s.guesses = map[string][]Guessed{}
	}
	s.guesses[key] = got
	return got, nil
}

// rank puts what the report cannot do without first: a small model gives the best column to what it is asked first.
func rank(spec report.TableSpec, role string) int {
	if spec.Asks(role) {
		return 0
	}
	return 1
}

// unused are the columns that the template does not use yet and that hold something.
func unused(spec report.TableSpec, table report.Table, roles map[string]string) (out []string) {
	for i, c := range table.Columns {
		used := slices.ContainsFunc(spec.Roles, func(role string) bool { return roles[role] == c })
		if !used && len(report.Samples(table, i, 1)) > 0 && len(out) < mostColumns {
			out = append(out, c)
		}
	}
	return out
}

func (d *Desk) guess(ctx context.Context, table report.Table, open, free []string) ([]Guessed, error) {
	m, release, err := d.o.Chat.Use(ctx, llm.Chat)
	if err != nil {
		return nil, err
	}
	defer release()
	samples := map[string][]string{}
	ids, words := []string{none}, []string{}
	for i, c := range free {
		samples[c] = report.Samples(table, slices.Index(table.Columns, c), guessSamples)
		ids = append(ids, fmt.Sprintf("c%d", i+1))
		words = append(words, lang.T("c%d: «%s», mẫu: %s", i+1, c, strings.Join(samples[c], " | ")))
	}
	values, _ := json.Marshal(ids)
	ask, props := lang.T(guessTask), []string{}
	for _, id := range open {
		role, _ := report.RoleOf(id)
		names := role.Names
		if lang.IsEnglish() {
			names = slices.Concat(role.En, role.Names)
		}
		ask += "\n- " + id + ": " + role.Name
		if more := append([]string{role.About}, names[:min(len(names), otherNames)]...); len(more) > 1 || more[0] != "" {
			ask += " (" + strings.Join(slices.DeleteFunc(more, func(s string) bool { return s == "" }), ", ") + ")"
		}
		props = append(props, fmt.Sprintf(`%q:{"enum":%s}`, id, values))
	}
	required, _ := json.Marshal(open)
	// Written by hand, because the model answers in the order of the properties and a map would lose it.
	schema := fmt.Sprintf(`{"type":"object","properties":{%s},"required":%s,"additionalProperties":false}`, strings.Join(props, ","), required)
	longest, room := llm.Share(m.Window())
	r := llm.Request{MaxTokens: min(longest, 40+20*len(open)), Schema: json.RawMessage(schema)}
	if r.Messages, err = fitting(ctx, m, r, strings.Join(words, "\n"), ask, room); err != nil {
		return nil, err
	}
	a, err := m.Generate(ctx, r, nil)
	if err != nil {
		return nil, err
	}
	said := map[string]string{}
	if json.Unmarshal([]byte(a.Text), &said) != nil {
		return nil, ErrNoWords
	}
	out, taken := []Guessed{}, map[string]bool{}
	for _, id := range open {
		at := slices.Index(ids, said[id]) - 1
		if at < 0 || taken[free[at]] || !report.CanBe(table, free[at], id) {
			continue
		}
		c := free[at]
		taken[c] = true
		out = append(out, Guessed{Role: id, Name: report.NameOf(id), Column: c, Samples: samples[c]})
	}
	return out, nil
}
