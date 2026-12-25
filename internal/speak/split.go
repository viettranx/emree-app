package speak

import (
	"regexp"
	"strings"
	"unicode"
)

// longest is where a sentence without a full stop is cut, in letters.
const longest = 400

// sentence is what is read in one go.
type sentence struct {
	text  string
	opens bool // the first of a paragraph
}

// cue is something in brackets that the model would act out, such as a laugh.
var cue = regexp.MustCompile(`(?i)\[\s*(chuckle|sigh|clear throat|cười|cuoi|thở dài|tho dai|hắng giọng|hang giong)\s*\]|<\|[^|<>]*\|>`)

// notEnd are words whose full stop does not end a sentence.
var notEnd = regexp.MustCompile(`(?i)(^|[\s(])(tp|tx|tt|ths|ts|pgs|gs|bs|ks|cn|mr|mrs|ms|dr|st|p|q|đ|đc|vd|v\.v|\p{L})\.$`)

// split cuts a text into sentences, so that each can be heard and read again alone.
func split(text string) (out []sentence) {
	text = cue.ReplaceAllString(text, " ")
	for line := range strings.Lines(text) {
		line = strings.TrimLeft(strings.Join(strings.Fields(line), " "), "#*-•–>| ")
		opens := true
		for _, s := range cut([]rune(line)) {
			if strings.ContainsFunc(s, func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }) {
				out = append(out, sentence{s, opens})
				opens = false
			}
		}
	}
	return out
}

func cut(line []rune) (out []string) {
	from := 0
	take := func(to int) {
		if s := strings.TrimSpace(string(line[from:to])); s != "" {
			out = append(out, s)
		}
		from = to
	}
	comma := 0 // the last good place for a cut
	for i, r := range line {
		next := i+1 == len(line) || line[i+1] == ' '
		switch {
		case next && strings.ContainsRune(".!?…", r) && worded(line[from:i]) && (r != '.' || !notEnd.MatchString(string(line[from:i+1]))),
			next && strings.ContainsRune(`"”’)`, r) && i > from && strings.ContainsRune(".!?…", line[i-1]):
			take(i + 1)
		case next && strings.ContainsRune(",;:", r):
			comma = i + 1
		}
		if i-from >= longest {
			switch {
			case comma > from:
				take(comma)
			case r == ' ':
				take(i)
			}
		}
	}
	take(len(line))
	return out
}

// worded is false for the "1" of a list, which stays with what follows.
func worded(s []rune) bool { return strings.ContainsFunc(string(s), unicode.IsLetter) }
