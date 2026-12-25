package translate

import (
	"regexp"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// Languages the app translates between, with the English names the models are asked with.
var Languages = map[string]string{
	"vi": "Vietnamese", "en": "English", "zh": "Chinese", "ja": "Japanese", "ko": "Korean",
}

var englishWords = regexp.MustCompile(`(?i)^(?:the|of|and|to|in|is|are|for|that|with|on|this|be|by|or|from|you|not|it|as|at|we|will|was|have|has|your|an|if|can)$`)

// Vietnamese words that are written without any sign, so that "Bên A thanh toán cho Bên B trong 30 ngày" is recognised too.
var plainViet = regexp.MustCompile(`^(?:cho|trong|theo|khi|sau|hay|thanh|kinh|doanh|hai|ba|mua|giao|nhau|xin|anh|em|sao|chi|nhanh|tin|thu|cung|chung|quy|tham|gia|qua|ra|sang|nay|tay|hoa|ghi|nghe|thi|thay|trao|bao|phi|linh|nhanh|ngay|khoa|minh|tung|riêng)$`)

// counts looks at letters, and at words of Latin letters. A word with a capital can be a name, which stays the same in every language,
// so the language of a sentence is judged by its other words.
type counts struct {
	han, kana, hangul, latin int
	words, viet, english     int // viet: with a letter that only Vietnamese has
	like                     int // Vietnamese by any of its signs, or one of the plain words above
	small                    tally
}

type tally struct{ words, like, english int }

func (c counts) letters() int { return c.latin + c.han + c.kana + c.hangul }

func measure(s string) counts {
	var c counts
	for _, r := range s {
		switch {
		case unicode.Is(unicode.Han, r):
			c.han++
		case unicode.In(r, unicode.Hiragana, unicode.Katakana):
			c.kana++
		case unicode.Is(unicode.Hangul, r):
			c.hangul++
		case unicode.IsLetter(r):
			c.latin++
		}
	}
	capitals := strings.ToUpper(s) == s // then they say nothing about names
	for _, w := range strings.FieldsFunc(norm.NFC.String(s), func(r rune) bool { return !unicode.IsLetter(r) }) {
		first := []rune(w)[0]
		if unicode.In(first, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul) {
			continue
		}
		lower := strings.ToLower(w)
		english := englishWords.MatchString(w)
		like := !english && (strings.ContainsFunc(lower, vietnamese) || strings.ContainsAny(lower, "àáâãèéêìíòóôõùúý") || plainViet.MatchString(lower))
		one := func(b bool) int {
			if b {
				return 1
			}
			return 0
		}
		c.words++
		c.viet += one(strings.ContainsFunc(w, vietnamese))
		c.english += one(english)
		c.like += one(like)
		if capitals || !unicode.IsUpper(first) {
			c.small.words++
			c.small.like += one(like)
			c.small.english += one(english)
		}
	}
	return c
}

// vietnamese is true for letters that other languages written in Latin letters do not have.
func vietnamese(r rune) bool {
	return strings.ContainsRune("ăĂđĐơƠưƯ", r) || r >= 0x1EA0 && r <= 0x1EF9
}

// Detect tells the language of a text, or returns "" when it is none of ours or not clear.
func Detect(s string) string {
	c := measure(s)
	switch n := c.letters(); {
	case n == 0:
		return ""
	case c.kana*10 > c.han+c.kana && (c.han+c.kana)*3 > n:
		return "ja"
	case c.hangul*3 > n:
		return "ko"
	case c.han*3 > n:
		return "zh"
	case c.viet*100 >= 15*c.words && c.small.like*2 >= c.small.words, c.like*100 >= 40*c.words && c.small.like > c.small.english:
		return "vi"
	case c.english*100 >= 12*c.words:
		return "en"
	}
	return ""
}

const enoughWords = 5 // shorter texts are often names, which look the same in every language

// enough says whether there is enough text to judge its language.
func (c counts) enough() bool { return c.small.words >= enoughWords || c.letters()-c.latin >= 12 }

// wrongLanguage is true when a text is clearly not in the language. Short texts and lists of names pass.
func wrongLanguage(s, lang string) bool {
	c := measure(s)
	if !c.enough() {
		return false
	}
	asian, w := c.letters()-c.latin, c.small
	switch lang {
	case "vi":
		return asian*4 > c.letters() || w.words >= enoughWords && (w.like == 0 || c.viet == 0 && w.like*4 < w.words)
	case "en":
		return asian*4 > c.letters() || w.words >= enoughWords && w.like*3 > w.words
	case "zh":
		return c.han*4 < c.letters() || c.kana*10 > c.han+c.kana
	case "ja": // titles and addresses can be without kana, a longer text cannot
		return c.kana == 0 && asian >= 25 || (c.han+c.kana)*4 < c.letters()
	case "ko":
		return c.hangul*4 < c.letters()
	}
	return false
}
