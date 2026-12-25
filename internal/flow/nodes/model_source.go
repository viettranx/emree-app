package nodes

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"localai/internal/clock"
	"localai/internal/flow"
	"localai/internal/grounding"
	"localai/internal/lang"
)

const shortText = 80 // letters; anything longer is a summary, of which only the numbers are checked

// stands is true when what a model put into a field is found in the document.
func stands(s *grounding.Source, f flow.Field, v any) bool {
	switch f.Kind {
	case "number", "money":
		return s.Amount(v.(float64))
	case "date":
		d, _ := dayOf(v)
		return s.Day(d)
	case "text":
		text := v.(string)
		for _, w := range grounding.Words(text) {
			if (utf8.RuneCountInString(text) <= shortText || strings.ContainsFunc(w, unicode.IsDigit)) && !s.Word(w) {
				return false
			}
		}
	}
	return true
}

const mostDoubts = 8 // figures that a note names

// checkFigures compares an answer with everything the model was given. It adds a line about figures that stand nowhere in it, or lets the model try once more first.
func checkFigures(t *talk, way string, list []material, ask, end, answer string) string {
	if way == "off" || len(list) == 0 { // without material there is nothing to compare with
		return answer
	}
	given := []string{ask, lang.Day(clock.Now())}
	for _, m := range list {
		given = append(given, m.name, m.head, m.text)
	}
	source := grounding.New(given...)
	doubts := source.Missing(answer)
	if len(doubts) > 0 && way == "fix" {
		again := question(list, ask+end+"\n"+lang.T("Các số sau không có trong dữ liệu, đừng dùng: %s.", some(doubts)))
		if ok, err := t.fits(again); err == nil && ok { // only what fits into one question: a long text would take all its parts again
			if second, err := t.say(again); err == nil {
				if left := source.Missing(second); len(left) < len(doubts) {
					answer, doubts = second, left
				}
			}
		}
	}
	if len(doubts) == 0 {
		return answer
	}
	return answer + "\n\n" + lang.T("Cần xem lại: %s. Các số này không thấy trong tài liệu được đưa.", some(doubts))
}

func some(list []string) string {
	if len(list) > mostDoubts {
		return strings.Join(list[:mostDoubts], "; ") + "…"
	}
	return strings.Join(list, "; ")
}
