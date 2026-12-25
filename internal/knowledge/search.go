package knowledge

import (
	"context"
	"slices"
	"strings"
	"unicode"

	"localai/internal/parsers"
)

// Hit is a piece of a document that fits a question.
type Hit struct {
	Piece  int64  `json:"piece"`
	Source string `json:"source"`
	Name   string `json:"name"`
	Place  string `json:"place"`
	Text   string `json:"text"`
}

const mostWords = 40 // of a question; the rest is left out

// common words say nothing about what is looked for. They are written as Fold leaves them.
var common = strings.Fields("la va cua co cho cac nhung mot nay do thi ma o tai voi ve tu den duoc bi se da dang khong gi nao ai bao nhieu the sao nhu hay hoac toi ban em anh chi minh cua hoi xin hay the of and is are what how who when a an to in on for")

// question makes the search for the words of a person. A pair of neighbours counts by itself, because one syllable of Vietnamese says little.
func question(text string) string {
	words := strings.FieldsFunc(parsers.Fold(text), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	words = words[:min(len(words), mostWords)]
	var out []string
	add := func(s string) {
		if s = `"` + s + `"`; !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	for i, w := range words {
		plain := slices.Contains(common, w)
		if !plain {
			add(w)
		}
		if i > 0 && !(plain && slices.Contains(common, words[i-1])) {
			add(words[i-1] + " " + w)
		}
	}
	return strings.Join(out, " OR ")
}

// Search returns the pieces of a set that fit best, the best first. Accents do not have to be typed.
func (l *Library) Search(ctx context.Context, set, text string, most int) ([]Hit, error) {
	q := question(text)
	out := []Hit{}
	if q == "" {
		return out, nil
	}
	rows, err := l.db.QueryContext(ctx, `SELECT p.id, s.id, s.name, p.place, p.text
		FROM knowledge_words w JOIN knowledge_piece p ON p.id = w.rowid JOIN knowledge_source s ON s.id = p.source_id
		WHERE knowledge_words MATCH ? AND s.set_id = ? ORDER BY bm25(knowledge_words), p.id LIMIT ?`, q, set, most)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var h Hit
		if err := rows.Scan(&h.Piece, &h.Source, &h.Name, &h.Place, &h.Text); err != nil {
			return nil, err
		}
		out = append(out, h)
	}
	return out, rows.Err()
}
