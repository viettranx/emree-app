package translate

import (
	"context"
	"encoding/json"
	"errors"
	"slices"

	"localai/internal/lang"
	"localai/internal/llm"
	"localai/internal/parsers"
)

// Piece is a text or a file that another part of the app wants translated. It gets no run of its own, and nothing of it is written to the disk here.
type Piece struct {
	Text   string         // when there is no File
	File   []byte         // with its Format
	Format parsers.Format // one that can be written
	Mode   parsers.Mode   // Translated or Bilingual
	Source string         // empty: found out from the text
	Target string
	Terms  []Term // go before the glossary
	// Keep gets every finished paragraph with a key for all that the model saw. It may be nil. Known holds what it got before: those are not asked again.
	Keep  func(key string, done json.RawMessage) error
	Known map[string]json.RawMessage
}

// PieceResult is a translated Piece. Failed paragraphs are there in the original language, with the mark.
type PieceResult struct {
	Text   string
	File   []byte
	Simple bool // the layout of the original could not be kept
	Total  int  // how many paragraphs there were to translate
	Failed int
}

// TranslatePiece translates with the same prompt, glossary and checks as Run. The length is limited by the worker only. on may be nil and gets numbers from 0 to 1.
func (t *Translator) TranslatePiece(ctx context.Context, p Piece, on func(float64)) (PieceResult, error) {
	o := Options{Source: p.Source, Target: p.Target, Outputs: []parsers.Mode{p.Mode}}
	if err := o.check(); err != nil {
		return PieceResult{}, err
	}
	doc := parsers.Text(p.Text)
	if p.File != nil {
		var err error
		if doc, err = t.worker.Read(ctx, p.Format, p.File); err != nil {
			return PieceResult{}, err
		}
	}
	if !hasText(doc.Blocks) {
		return PieceResult{}, ErrEmpty
	}
	if o.Source == "" {
		if o.Source = detect(doc.Blocks); o.Source == o.Target {
			return PieceResult{}, ErrSameLanguage
		}
	}
	changes, r, err := t.translatePiece(ctx, doc, o, p, on)
	if err != nil {
		return PieceResult{}, err
	}
	if p.File == nil {
		r.Text, err = parsers.WriteText(p.Text, p.Mode, changes, lang.T(t.mark))
		return r, err
	}
	r.File, err = t.worker.Write(ctx, p.Format, p.File, p.Mode, changes, lang.T(t.mark))
	if bad := (*parsers.Error)(nil); p.Format == parsers.DOCX && errors.As(err, &bad) {
		r.Simple = true
		r.File, err = parsers.SimpleDOCX(doc, changes, lang.T(t.mark))
	}
	return r, err
}

func (t *Translator) translatePiece(ctx context.Context, doc parsers.Document, o Options, p Piece, on func(float64)) ([]parsers.Change, PieceResult, error) {
	var r PieceResult
	m, release, err := t.models.Use(ctx, llm.Translate)
	if err != nil {
		return nil, r, err
	}
	defer release()
	s, err := t.session(ctx, m, o.Source, o.Target)
	if err != nil {
		return nil, r, err
	}
	terms := p.Terms
	s.terms = slices.DeleteFunc(s.terms, func(x Term) bool {
		return slices.ContainsFunc(terms, func(y Term) bool { return fold(x.Source) == fold(y.Source) })
	})
	s.terms = append(slices.Clone(terms), s.terms...)
	slices.SortStableFunc(s.terms, func(a, b Term) int { return len(b.Source) - len(a.Source) })
	list, _, err := s.segments(ctx, doc.Blocks)
	if err != nil {
		return nil, r, err
	}
	known := map[string]outcome{} // the same cell can be there many times
	var changes []parsers.Change
	var parts [][]parsers.Piece
	failed := false
	for i, g := range list {
		if ctx.Err() != nil {
			return nil, r, context.Cause(ctx)
		}
		hash, err := s.key(g)
		if err != nil {
			return nil, r, err
		}
		out, hit := known[hash]
		if !hit && json.Unmarshal(p.Known[hash], &out) == nil {
			hit = len(out.Pieces) > 0 && !out.Failed
		}
		if !hit {
			if out, hit, err = t.cached(ctx, hash); err != nil {
				return nil, r, err
			}
		}
		if !hit {
			if out, err = s.translate(ctx, g, func() {}, nil); err != nil {
				return nil, r, err
			}
			if p.Keep != nil && !out.Failed { // what failed may go better next time
				raw, err := json.Marshal(out)
				if err == nil {
					err = p.Keep(hash, raw)
				}
				if err != nil {
					return nil, r, err
				}
			}
		}
		known[hash] = out
		parts, failed = append(parts, out.Pieces), failed || out.Failed
		if i+1 == len(list) || list[i+1].block != g.block {
			c := parsers.Change{Block: g.block, Failed: failed}
			if r.Total++; failed {
				r.Failed++
			} else {
				c.Pieces = join(parts, o.Target)
			}
			changes, parts, failed = append(changes, c), nil, false
		}
		if on != nil {
			on(float64(i+1) / float64(len(list)))
		}
	}
	return changes, r, nil
}
