package chat

import (
	"regexp"
	"slices"
	"strings"
	"time"

	"localai/internal/grounding"
	"localai/internal/lang"
	"localai/internal/llm"
)

// stepsFor says how often a model may use tools for one answer. Each result takes room that the answer is written from,
// so a small window gets lost where a large one still knows what it read.
func stepsFor(window int) int {
	switch {
	case window < 16_000:
		return 4
	case window < 32_000:
		return 6
	case window < 64_000:
		return 10
	}
	return 12
}

// pastShare is how many tokens of the room earlier messages may take while tools are on: the results need the rest.
func pastShare(room int) int {
	switch {
	case room < 12_000:
		return room / 5
	case room < 25_000:
		return room * 3 / 10
	}
	return room * 35 / 100
}

const (
	mostKept = 1500 // bytes of one result that stay when it is taken out
	longLine = 200  // letters
	keptWord = "Các dòng giữ lại"
	readMore = "(Phần khác đã lược bớt. Cần thêm thì đọc lại đúng dòng.)"
)

var (
	lineNumber = regexp.MustCompile(`^(?:\s*\d+: )`)
	sourceName = regexp.MustCompile(`(?m)^<tai_lieu ten="((?:Nguồn|Source) \[\d+\][^"]*)">$`)
)

// keepLines leaves of a result the lines that speak about the question or hold a figure, word for word. It returns nothing when there are none.
func keepLines(result, question string, most int) string {
	kept := grounding.Pick(strings.Split(result, "\n"), question, most, longLine, func(l string) string {
		text := strings.TrimSpace(lineNumber.ReplaceAllString(l, ""))
		if strings.HasPrefix(text, "<tai_lieu") || strings.HasPrefix(text, "</tai_lieu") {
			return ""
		}
		return text
	})
	if len(kept) == 0 {
		return ""
	}
	out := make([]string, len(kept))
	for i, l := range kept {
		out[i] = l.Text
	}
	name, more := lang.T(keptWord), lang.T(readMore)
	if m := sourceName.FindStringSubmatch(result); m != nil { // the answer refers to a web page by its number
		name, more = m[1], lang.T("(Phần khác của trang đã lược bớt.)")
	}
	return llm.Frame(name, strings.Join(out, "\n")) + "\n" + more
}

// doubts names the figures of an answer that stand in nothing the model was given: the messages it saw, the files, and all results,
// also those that no longer fitted. Without a file or a result there is nothing to compare with, and nothing is said.
func doubts(text string, seen []llm.Message, results []string, withFile bool, now time.Time) []string {
	if len(results) == 0 && !withFile {
		return nil
	}
	given := append([]string{lang.Day(now)}, results...)
	for _, m := range seen {
		given = append(given, m.Content)
	}
	return grounding.New(given...).Missing(text)
}

func (m Message) hasText() bool {
	return slices.ContainsFunc(m.Files, func(f File) bool { return !f.IsPicture })
}
