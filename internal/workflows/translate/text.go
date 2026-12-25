package translate

import (
	"context"

	"localai/internal/lang"
	"localai/internal/parsers"
)

const maxText = 60_000 // bytes of a pasted text; longer ones belong in a file, where the work can be paused

// TextEvent is a part of a translation as it is written. Reset empties the paragraph first: its last answer was refused and a new one follows.
type TextEvent struct {
	Paragraph int    `json:"paragraph"`
	Text      string `json:"text"`
	Reset     bool   `json:"reset"`
}

// TextResult is the checked translation. Only this one may be shown as finished.
type TextResult struct {
	Text   string  `json:"text"`
	Source string  `json:"source"`
	Failed []Issue `json:"failed"`
}

// TranslateText translates a short text with the same prompt, glossary and checks as a document. on may be nil.
// It writes nothing to the disk: a pasted text has no entry that the person could delete later.
func (t *Translator) TranslateText(ctx context.Context, text string, o Options, on func(TextEvent)) (TextResult, error) {
	if err := o.check(); err != nil {
		return TextResult{}, err
	}
	if len(text) > maxText {
		return TextResult{}, ErrTooBig
	}
	doc := parsers.Text(text)
	if !hasText(doc.Blocks) {
		return TextResult{}, ErrEmpty
	}
	r := TextResult{Source: o.Source, Failed: []Issue{}}
	if r.Source == "" {
		if r.Source = detect(doc.Blocks); r.Source == o.Target {
			return TextResult{}, ErrSameLanguage
		}
	}
	m, release, err := t.models.Use(ctx, o.Role)
	if err != nil {
		return TextResult{}, err
	}
	defer release()
	s, err := t.session(ctx, m, r.Source, o.Target)
	if err != nil {
		return TextResult{}, err
	}
	list, _, err := s.segments(ctx, doc.Blocks)
	if err != nil {
		return TextResult{}, err
	}
	send := func(e TextEvent) {
		if on != nil {
			on(e)
		}
	}
	parts := map[int][][]parsers.Piece{}
	failed := map[int]bool{}
	for _, g := range list {
		if ctx.Err() != nil {
			return TextResult{}, context.Cause(ctx)
		}
		hash, err := s.key(g)
		if err != nil {
			return TextResult{}, err
		}
		out, hit, err := t.cached(ctx, hash)
		if err != nil {
			return TextResult{}, err
		}
		sofar := parsers.Plain(join(parts[g.block], o.Target)) // parts of a long paragraph that are done
		if sofar != "" {
			sofar += " "
		}
		if hit {
			send(TextEvent{Paragraph: g.block, Text: sofar + parsers.Plain(out.Pieces), Reset: true})
		} else {
			fresh := func() { send(TextEvent{Paragraph: g.block, Text: sofar, Reset: true}) }
			if out, err = s.translate(ctx, g, fresh, func(piece string) { send(TextEvent{Paragraph: g.block, Text: piece}) }); err != nil {
				return TextResult{}, err
			}
		}
		if out.Failed {
			if !failed[g.block] {
				r.Failed = append(r.Failed, Issue{Block: g.block, Excerpt: excerpt(doc.Blocks[g.block].Text()), Codes: out.Codes})
			}
			failed[g.block] = true
		}
		parts[g.block] = append(parts[g.block], out.Pieces)
	}
	var changes []parsers.Change
	for block, p := range parts {
		changes = append(changes, parsers.Change{Block: block, Pieces: join(p, o.Target), Failed: failed[block]})
	}
	r.Text, err = parsers.WriteText(text, parsers.Translated, changes, lang.T(t.mark))
	return r, err
}
