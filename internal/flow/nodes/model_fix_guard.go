package nodes

import (
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"localai/internal/lang"
)

// swap is a stretch of words that a correction puts in the place of another. Either side may be empty.
type swap struct {
	before, after []string // as they are written
	name          bool     // the old words hold a name: a capital letter that does not start a sentence
}

// swaps lines up two versions of a line by the words that stay.
func swaps(before, after string) (out []swap) {
	a, b := strings.Fields(before), strings.Fields(after)
	if len(a)*len(b) > 1<<20 { // cannot happen with units; a table of that size is not worth it
		return []swap{{before: a, after: b}}
	}
	same := func(i, j int) bool { return bareWord(a[i]) == bareWord(b[j]) }
	most := make([][]int, len(a)+1)
	for i := range most {
		most[i] = make([]int, len(b)+1)
	}
	for i := len(a) - 1; i >= 0; i-- {
		for j := len(b) - 1; j >= 0; j-- {
			if same(i, j) {
				most[i][j] = most[i+1][j+1] + 1
			} else {
				most[i][j] = max(most[i+1][j], most[i][j+1])
			}
		}
	}
	var s swap
	end := func() {
		if len(s.before)+len(s.after) > 0 {
			out = append(out, s)
		}
		s = swap{}
	}
	for i, j := 0, 0; i < len(a) || j < len(b); {
		switch {
		case i < len(a) && j < len(b) && same(i, j):
			end()
			i, j = i+1, j+1
		case j == len(b) || i < len(a) && most[i+1][j] >= most[i][j+1]:
			first := i == 0 || strings.ContainsAny(a[i-1][len(a[i-1])-1:], ".?!:")
			s.name = s.name || !first && strings.IndexFunc(a[i], unicode.IsUpper) >= 0
			s.before = append(s.before, a[i])
			i++
		default:
			s.after = append(s.after, b[j])
			j++
		}
	}
	end()
	return out
}

// bareWord is a word without the signs around it, in small letters.
func bareWord(s string) string {
	return strings.TrimFunc(folded(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
}

// denials are the words that turn a sentence around, some also as people type them. The second one is how they are compared.
var denials = map[string]string{"không": "không", "ko": "không", "hông": "không", "khong": "không", "chưa": "chưa", "chua": "chưa", "chẳng": "chẳng", "chả": "chẳng", "đừng": "đừng"}

// denialsIn returns them in their order. One that was said twice in a row counts once.
func denialsIn(s string) []string {
	var out []string
	last := ""
	for _, w := range strings.Fields(s) {
		w = bareWord(w)
		n := denials[w]
		if n == "" && lang.IsEnglish() && (w == "not" || w == "no" || w == "never" || w == "cannot" || w == "without" || strings.HasSuffix(strings.ReplaceAll(w, "’", "'"), "n't")) {
			n = "not"
		}
		if n != "" && w != last {
			out = append(out, n)
		}
		last = w
	}
	return out
}

// likeSounds writes Vietnamese sounds that are often mixed up in one way. Longer ones come first.
var likeSounds = strings.NewReplacer("ngh", "n", "ng", "n", "nh", "n", "gh", "g", "gi", "z", "tr", "c", "ch", "c", "ph", "f", "th", "t", "kh", "k", "qu", "kw",
	"d", "z", "r", "z", "x", "s", "k", "c", "q", "c", "y", "i", "l", "n", "v", "z", "w", "u")

func heardAs(words []string) []rune {
	var b strings.Builder
	for _, w := range words {
		b.WriteString(likeSounds.Replace(string(letters(w))))
	}
	return []rune(b.String())
}

// soundsLike tells whether a listener may have taken one for the other: at most so many percent of the sounds differ.
func soundsLike(a, b []string, most int) bool {
	x, y := heardAs(a), heardAs(b)
	return distance(x, y) <= max(1, max(len(x), len(y))*most/100)
}

// saidElsewhere tells whether the new words stand in the recording at least twice together with a neighbour that they have in the corrected line.
func (f *fixer) saidElsewhere(line string, fresh []string) bool {
	words := strings.Trim(plainWords(strings.Join(fresh, " ")), " ")
	i := strings.Index(line, " "+words+" ")
	if i < 0 || words == "" {
		return false
	}
	before, after := strings.Fields(line[:i]), strings.Fields(line[i+len(words)+1:])
	return len(before) > 0 && strings.Count(f.said, " "+before[len(before)-1]+" "+words+" ") > 1 ||
		len(after) > 0 && strings.Count(f.said, " "+words+" "+after[0]+" ") > 1
}

func foreign(words []string) bool {
	return strings.ContainsFunc(strings.Join(words, ""), func(r rune) bool { return unicode.IsLetter(r) && !unicode.Is(unicode.Latin, r) })
}

var lineNumber = regexp.MustCompile(`^\s*\d+\|\s*`)

// unnumbered takes away the number of the line that a model copied too.
func unnumbered(s string) string { return oneLine(lineNumber.ReplaceAllString(s, "")) }

// replaced puts other words in the place of some words of a line, wherever they stand in it. Signs around them stay unless the new words bring their own.
func replaced(line, wrong, right string) (string, bool) {
	old, words := strings.Fields(wrong), strings.Fields(line)
	if len(old) == 0 || len(old) > len(words) {
		return line, false
	}
	var out []string
	found := false
	for i := 0; i < len(words); {
		if i+len(old) > len(words) || !slices.EqualFunc(words[i:i+len(old)], old, func(a, b string) bool { return bareWord(a) == bareWord(b) }) {
			out = append(out, words[i])
			i++
			continue
		}
		first, last, fresh := words[i], words[i+len(old)-1], right
		if end := strings.TrimLeftFunc(last, isLetterOrDigit); fresh != "" && strings.IndexFunc(fresh[len(fresh)-1:], unicode.IsPunct) < 0 && strings.IndexFunc(end, isLetterOrDigit) < 0 {
			fresh += end
		}
		if r, n := utf8.DecodeRuneInString(fresh); i == 0 && n > 0 && unicode.IsUpper([]rune(first)[0]) {
			fresh = string(unicode.ToUpper(r)) + fresh[n:]
		}
		if fresh != "" {
			out = append(out, fresh)
		}
		found = true
		i += len(old)
	}
	return strings.Join(out, " "), found
}

func isLetterOrDigit(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r)
}

// plainWords is a text for looking up whole words in it.
func plainWords(s string) string {
	var b strings.Builder
	b.WriteString(" ")
	for _, w := range strings.Fields(s) {
		b.WriteString(bareWord(w) + " ")
	}
	return b.String()
}

// refuseHeard says why a correction of what a machine heard is not taken: new words must sound like the old ones, and names stay unless the person gave the right one.
// A word that is less alike is taken when it was said with the same neighbour elsewhere, as in "thơm hàng" for "đơn hàng". Only a repeated word may go.
func (f *fixer) refuseHeard(before, after string) string {
	now := plainWords(after)
	for _, s := range swaps(before, after) {
		switch {
		case len(s.after) == 0:
			for _, w := range s.before {
				if !strings.Contains(now, " "+bareWord(w)+" ") {
					return lang.T("bỏ chữ")
				}
			}
		case len(s.before) == 0:
			return lang.T("thêm chữ")
		case s.name && !f.given(s.after):
			return lang.T("đổi tên riêng")
		case foreign(s.before) && !foreign(s.after): // signs of another writing never were what was said
		case !soundsLike(s.before, s.after, 40) && !(soundsLike(s.before, s.after, 70) && f.saidElsewhere(now, s.after)):
			return lang.T("âm khác hẳn")
		}
	}
	return ""
}

// given tells whether all the words are among the names and terms of the person.
func (f *fixer) given(words []string) bool {
	for _, w := range words {
		if !f.own[bareWord(w)] {
			return false
		}
	}
	return true
}
