package translate

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

// Term is a word the person wants translated in one way.
type Term struct {
	ID         int64  `json:"id"`
	SourceLang string `json:"source_lang"` // empty: any language
	TargetLang string `json:"target_lang"`
	Source     string `json:"source"`
	Target     string `json:"target"`
	Keep       bool   `json:"do_not_translate"`
}

// ErrBadTerm means a term is empty, too long, or has an unknown language.
var ErrBadTerm = errors.New("glossary term cannot be used")

const maxTerm = 200 // bytes

// Terms lists the glossary.
func (t *Translator) Terms(ctx context.Context) ([]Term, error) {
	rows, err := t.db.QueryContext(ctx, `SELECT id, source_lang, target_lang, source, target, do_not_translate FROM glossary_term ORDER BY source, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Term{}
	for rows.Next() {
		var x Term
		if err := rows.Scan(&x.ID, &x.SourceLang, &x.TargetLang, &x.Source, &x.Target, &x.Keep); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

// SaveTerm adds a term, or changes the one with the same words and languages.
func (t *Translator) SaveTerm(ctx context.Context, x Term) (Term, error) {
	clean := func(s string) string { return strings.Join(strings.Fields(norm.NFC.String(s)), " ") }
	x.Source, x.Target = clean(x.Source), clean(x.Target)
	if x.Keep {
		x.Target = x.Source
	}
	_, target := Languages[x.TargetLang]
	_, source := Languages[x.SourceLang]
	if x.Source == "" || x.Target == "" || len(x.Source) > maxTerm || len(x.Target) > maxTerm || !target || !source && x.SourceLang != "" {
		return Term{}, ErrBadTerm
	}
	err := t.db.QueryRowContext(ctx, `INSERT INTO glossary_term (source_lang, target_lang, source, target, do_not_translate, updated_at) VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT (source_lang, target_lang, source) DO UPDATE SET target = excluded.target, do_not_translate = excluded.do_not_translate, updated_at = excluded.updated_at
		RETURNING id`, x.SourceLang, x.TargetLang, x.Source, x.Target, x.Keep, time.Now().Unix()).Scan(&x.ID)
	return x, err
}

// DeleteTerm removes a term. Removing one that is gone is fine.
func (t *Translator) DeleteTerm(ctx context.Context, id int64) error {
	_, err := t.db.ExecContext(ctx, `DELETE FROM glossary_term WHERE id = ?`, id)
	return err
}

// glossary returns the terms for a pair of languages, longest first. A term made for the exact pair wins over one for any language.
func glossary(ctx context.Context, db *sql.DB, source, target string) ([]Term, error) {
	rows, err := db.QueryContext(ctx, `SELECT source, target FROM glossary_term WHERE target_lang = ? AND source_lang IN ('', ?) ORDER BY source_lang = ''`, target, source)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Term
	for rows.Next() {
		var x Term
		if err := rows.Scan(&x.Source, &x.Target); err != nil {
			return nil, err
		}
		if !slices.ContainsFunc(out, func(y Term) bool { return fold(y.Source) == fold(x.Source) }) {
			out = append(out, x)
		}
	}
	slices.SortStableFunc(out, func(a, b Term) int { return len(b.Source) - len(a.Source) })
	return out, rows.Err()
}

const maxTerms = 40 // in one question, so that the glossary never fills the window

// found returns the terms that occur in a text. A short term inside a longer one that was found does not count.
func found(text string, terms []Term) []Term {
	rest := fold(text)
	var out []Term
	for _, t := range terms {
		word, hit := fold(t.Source), false
		for from := 0; ; {
			i := strings.Index(rest[from:], word)
			if i < 0 {
				break
			}
			i += from
			from = i + len(word)
			before, _ := utf8.DecodeLastRuneInString(rest[:i])
			after, _ := utf8.DecodeRuneInString(rest[from:])
			first, _ := utf8.DecodeRuneInString(word)
			last, _ := utf8.DecodeLastRuneInString(word)
			if joined(before, first) || joined(last, after) {
				continue
			}
			hit = true
			rest = rest[:i] + strings.Repeat("\x00", len(word)) + rest[from:]
		}
		if hit && len(out) < maxTerms {
			out = append(out, t)
		}
	}
	return out
}

// joined is true when two letters belong to one word. Chinese, Japanese and Korean have no such border.
func joined(a, b rune) bool {
	letter := func(r rune) bool {
		return (unicode.IsLetter(r) || unicode.IsDigit(r)) && !unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul)
	}
	return letter(a) && letter(b)
}
