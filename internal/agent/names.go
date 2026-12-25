package agent

import (
	"path"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

const shortName = 6 // letters and digits; shorter names are too often common words

var copyNumber = regexp.MustCompile(` ?\(\d+\)$`)

// nameOf is a name as it is looked for in the words of a search: without the ending of a file, the number of a copy, case, accents and separators.
func nameOf(name string, folder bool) string {
	if !folder {
		name = strings.TrimSuffix(name, path.Ext(name))
	}
	if r := []rune(name); len(r) > 80 { // the model only sees the beginning, see label
		name = string(r[:80])
	}
	return squeezed(copyNumber.ReplaceAllString(name, ""))
}

func squeezed(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return r
		}
		return -1
	}, fold(s))
}

// namesAFile says whether the words of a search hold the name of a file or folder, however it is written.
func namesAFile(query string, names []string) bool {
	query = squeezed(query)
	return slices.ContainsFunc(names, func(n string) bool { return utf8.RuneCountInString(n) >= shortName && strings.Contains(query, n) })
}
