package files

import (
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

const maxName = 200 // bytes; leaves room for a number or a time stamp under the usual limit of 255

var reserved = regexp.MustCompile(`(?i)^(con|prn|aux|nul|com[0-9¹²³]|lpt[0-9¹²³]|conin\$|conout\$)$`)

// CleanName makes a name from a model, a tool or another app safe on every system. A name with nothing left is refused.
func CleanName(name string) (string, error) {
	name = norm.NFC.String(strings.ToValidUTF8(name, ""))
	name = strings.Map(func(r rune) rune {
		// Format characters can reverse the shown order and hide the real extension.
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return -1
		}
		if strings.ContainsRune(`<>:"/\|?*`, r) {
			return '_'
		}
		return r
	}, name)
	name = strings.TrimLeft(name, " .")
	ext := path.Ext(name)
	if len(ext) > 20 {
		ext = ""
	}
	stem := strings.TrimSuffix(name, ext)
	for len(stem)+len(ext) > maxName {
		_, n := utf8.DecodeLastRuneInString(stem)
		stem = stem[:len(stem)-n]
	}
	name = strings.TrimRight(stem+ext, " .")
	if name == "" {
		return "", ErrBadName
	}
	if first, _, _ := strings.Cut(name, "."); reserved.MatchString(strings.TrimSpace(first)) {
		name = "_" + name
	}
	return name, nil
}

// cleanPath checks a path inside a grant. Folders are taken as they are; os.Root refuses the ones that lead outside.
func cleanPath(rel string) (string, error) {
	rel = filepath.FromSlash(rel)
	if !filepath.IsLocal(rel) {
		return "", ErrBadName
	}
	return filepath.Clean(rel), nil
}

// ShortName makes a file name of the first words, or gives other when there are none.
func ShortName(words, other string) string {
	const most = 40 // letters
	words = strings.ReplaceAll(words, "/", "-")
	out := ""
	for _, w := range strings.Fields(words) {
		if len([]rune(out+w)) > most {
			break
		}
		out = strings.TrimSpace(out + " " + w)
	}
	if out = strings.Trim(out, " .,;:!?"); out == "" {
		return other
	}
	return out
}
