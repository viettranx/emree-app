package translate

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"

	"localai/internal/llm"
	"localai/internal/parsers"
)

const (
	longest       = 1200 // tokens of one segment
	promptRoom    = 700  // tokens for everything around the text
	backgroundMax = 600  // bytes
)

// segment is one question to the model: a paragraph, or a part of a very long one.
// Several paragraphs are never sent together, because code could not prove that each answer belongs to its paragraph.
type segment struct {
	block      int
	pieces     []parsers.Piece
	background string // part of what is asked, so also part of the key
}

// session is one loaded model with everything that stays the same between segments.
type session struct {
	*Translator
	model          llm.Model
	template       template
	source, target string
	terms          []Term
}

func (t *Translator) session(ctx context.Context, m llm.Model, source, target string) (*session, error) {
	terms, err := glossary(ctx, t.db, source, target)
	return &session{t, m, templateFor(m.ID()), source, target, terms}, err
}

// segments decides what is sent. kept counts paragraphs that are in the target language already.
func (s *session) segments(ctx context.Context, blocks []parsers.Block) (out []segment, kept int, err error) {
	room := min(longest, (s.model.Window()-promptRoom)/4) // the answer can need twice the tokens of the text
	if room < 50 {
		return nil, 0, llm.ErrTooLong
	}
	before, table := "", ""
	for i, b := range blocks {
		text := b.Text()
		if b.Kind != parsers.Cell {
			table = ""
		} else if table == "" {
			table = tableText(blocks[i:])
		}
		if !strings.ContainsFunc(text, unicode.IsLetter) {
			continue
		}
		if Detect(text) == s.target && measure(text).enough() {
			kept++
			before = text
			continue
		}
		parts := [][]parsers.Piece{b.Pieces}
		if len(text) > room { // a token is at least one byte, so short text needs no counting
			n, err := s.model.Count(ctx, llm.Request{Messages: []llm.Message{{Role: "user", Content: text}}})
			if err != nil {
				return nil, 0, err
			}
			if n > room {
				parts = split(b.Pieces, len(text)*room/n*9/10)
			}
		}
		for _, p := range parts {
			g := segment{i, p, tail(before)}
			if b.Kind == parsers.Cell { // two words alone are easily misread. All cells of a table get the same background, so equal cells are asked only once.
				g.background = table
			}
			out = append(out, g)
			before = parsers.Plain(p)
		}
	}
	return out, kept, nil
}

// tableText is the start of the table that the blocks begin with.
func tableText(blocks []parsers.Block) string {
	var b strings.Builder
	for i, c := range blocks {
		text := strings.Join(strings.Fields(c.Text()), " ")
		if c.Kind != parsers.Cell || b.Len()+len(text) > backgroundMax {
			break
		}
		if i > 0 {
			b.WriteString(" | ")
		}
		b.WriteString(text)
	}
	return b.String()
}

// tail returns the end of a text, from the start of a word.
func tail(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if len(s) <= backgroundMax {
		return s
	}
	s = s[len(s)-backgroundMax:]
	for !utf8.RuneStart(s[0]) {
		s = s[1:]
	}
	if i := strings.IndexByte(s, ' '); i >= 0 && i < 100 {
		s = s[i+1:]
	}
	return s
}

// checkVersion is part of the key: change it when check accepts other answers than before.
const checkVersion = "check/2"

// key names a translation in the store. It covers everything the model gets to see. If the paragraph before were left out, one document
// could plant a wrong translation there for the next one.
func (s *session) key(g segment) (string, error) {
	b, err := json.Marshal([]any{g.pieces, g.background, s.source, s.target, found(parsers.Plain(g.pieces), s.terms), s.model.ID(), s.template.version, checkVersion})
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:]), err
}

// outcome is what became of a segment. Codes says why there is no translation, or why the first answers were refused.
type outcome struct {
	Pieces   []parsers.Piece
	Plain    bool // the formatting inside the paragraph was lost
	Failed   bool
	Codes    []string
	attempts int
}

// translate asks up to three times: as it is, again with a note on what was wrong, and last without formatting and background.
// Links keep their marks also then, because their address would be lost.
func (s *session) translate(ctx context.Context, g segment, fresh func(), onPiece func(string)) (outcome, error) {
	base := ask{target: s.target, background: g.background, terms: found(parsers.Plain(g.pieces), s.terms)}
	marked := hasMarks(g.pieces)
	plain := plainText(g.pieces, true)
	first := base
	first.text = plain
	if marked {
		if b, ok := pickBrackets(g.pieces); ok {
			first.marks, first.text = &b, encode(g.pieces, b)
		}
	}
	tries := []ask{first, first}
	simple := onlyLinks(g.pieces)
	if linked := hasLink(g.pieces); linked && first.marks != nil && (len(simple) < len(g.pieces) || first.background != "") {
		last := base
		last.background, last.marks, last.text = "", first.marks, encode(simple, *first.marks)
		tries = append(tries, last)
	} else if !linked && (first.marks != nil || first.background != "") {
		last := base
		last.text, last.background = plain, ""
		tries = append(tries, last)
	} else if linked && first.marks == nil { // no way to mark the link
		return outcome{Failed: true, Codes: []string{ProblemMarks}}, nil
	}
	var out outcome
	var wrong problems
	for i, a := range tries {
		if i > 0 {
			a.hints = hintsFor(wrong)
			if a.marks == nil {
				a.hints = hintsFor(without(wrong, ProblemMarks))
			}
		}
		out.attempts++
		fresh()
		answer, err := s.generate(ctx, a, onPiece)
		if errors.Is(err, llm.ErrTooLong) {
			wrong = problems{codes: []string{ProblemTooLong}}
			continue
		}
		if err != nil {
			return outcome{}, err
		}
		original := g.pieces
		if i == 2 && a.marks != nil {
			original = simple
		}
		var pieces []parsers.Piece
		if pieces, wrong = check(answer, original, a, s.source); len(wrong.codes) == 0 {
			out.Pieces, out.Plain = trim(pieces), marked && a.marks == nil || len(original) < len(g.pieces)
			return out, nil
		}
		out.Codes = wrong.codes
	}
	out.Codes, out.Failed = wrong.codes, true
	return out, nil
}

func without(p problems, code string) problems {
	out := problems{missing: p.missing}
	for _, c := range p.codes {
		if c != code {
			out.codes = append(out.codes, c)
		}
	}
	return out
}

// generate makes sure that question and answer fit in the window. The background goes first when they do not.
func (s *session) generate(ctx context.Context, a ask, onPiece func(string)) (llm.Answer, error) {
	for {
		messages := s.template.build(a)
		n, err := s.model.Count(ctx, llm.Request{Messages: messages})
		if err != nil {
			return llm.Answer{}, err
		}
		room := s.model.Window() - n
		if room < n && a.background != "" {
			a.background = ""
			continue
		}
		if room < n/2 {
			return llm.Answer{}, llm.ErrTooLong
		}
		return s.model.Generate(ctx, llm.Request{Messages: messages, MaxTokens: min(3*n+64, room)}, func(p llm.Piece) {
			if p.Text != "" && onPiece != nil {
				onPiece(p.Text)
			}
		})
	}
}

// join puts the parts of a long paragraph together again.
func join(parts [][]parsers.Piece, target string) []parsers.Piece {
	var out []parsers.Piece
	for i, p := range parts {
		if i > 0 && target != "zh" && target != "ja" {
			out = append(out, parsers.Piece{Text: " "})
		}
		out = append(out, p...)
	}
	return out
}
