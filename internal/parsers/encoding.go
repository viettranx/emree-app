package parsers

import (
	"bytes"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/encoding/charmap"
	xunicode "golang.org/x/text/encoding/unicode"
	"golang.org/x/text/unicode/norm"
)

var bom = []byte{0xEF, 0xBB, 0xBF}

// Decode returns the text of a plain text file and its encoding. It needs no worker, since nothing is unpacked.
func Decode(b []byte) (text, encoding string, err error) { return decode(b) }

// decode finds the encoding of a text file. golang.org/x/text knows Windows-1258 but not TCVN3 or VNI,
// so those two are recognised and refused: read as Windows-1258 they would give nonsense without any error.
func decode(b []byte) (text, encoding string, err error) {
	switch {
	case bytes.HasPrefix(b, bom):
		b = b[3:]
		if !utf8.Valid(b) {
			return "", "", &Error{Code: CodeEncoding}
		}
		return string(b), "utf-8-bom", nil
	case bytes.HasPrefix(b, []byte{0xFF, 0xFE}), bytes.HasPrefix(b, []byte{0xFE, 0xFF}):
		return utf16(b, xunicode.LittleEndian, xunicode.ExpectBOM)
	}
	if n := bytes.Count(b, []byte{0}); n > 0 {
		// Text has no zero bytes. In UTF-16 without a mark they are the high halves of plain letters.
		even := 0
		for i := 0; i < len(b); i += 2 {
			if b[i] == 0 {
				even++
			}
		}
		if n < len(b)/10 {
			return "", "", &Error{Code: CodeEncoding}
		}
		order := xunicode.LittleEndian
		if even > n/2 {
			order = xunicode.BigEndian
		}
		return utf16(b, order, xunicode.IgnoreBOM)
	}
	if utf8.Valid(b) {
		return string(b), "utf-8", nil
	}
	out, err := charmap.Windows1258.NewDecoder().Bytes(b)
	if err != nil {
		return "", "", &Error{Code: CodeEncoding}
	}
	text = norm.NFC.String(string(out))
	if eastAsian(b) {
		return "", "", &Error{Code: CodeEncoding}
	}
	if code := doubt(text); code != "" {
		return "", "", &Error{Code: code}
	}
	return text, "windows-1258", nil
}

func utf16(b []byte, order xunicode.Endianness, mark xunicode.BOMPolicy) (string, string, error) {
	out, err := xunicode.UTF16(order, mark).NewDecoder().Bytes(b)
	if err != nil || bytes.ContainsRune(out, 0) {
		return "", "", &Error{Code: CodeEncoding}
	}
	return string(out), "utf-16", nil
}

// eastAsian is true for bytes that look like an old Chinese, Japanese or Korean encoding. Those write each sign with two bytes, most of them
// high, so high bytes come in long rows. In Vietnamese and other Latin text they stand alone or in twos between plain letters.
func eastAsian(b []byte) bool {
	high, inRows, row := 0, 0, 0
	for _, c := range append(b[:len(b):len(b)], 0) {
		if c >= 0x80 {
			high++
			row++
			continue
		}
		if row >= 4 {
			inRows += row
		}
		row = 0
	}
	return inRows*3 > high
}

// doubt looks at text read as Windows-1258. TCVN3 puts signs such as "µ" and "¸" where letters belong. VNI writes a second letter after each vowel, such as "aø" and "eä".
func doubt(s string) string {
	letters, signs, pairs := 0, 0, 0
	prev := ' '
	for _, r := range s {
		if r >= 0x80 {
			switch {
			case unicode.IsLetter(r) && r != 'µ' && r != 'ª' && r != 'º':
				letters++
				if strings.ContainsRune("äöïøûåëÄÖÏØÛÅË", r) && strings.ContainsRune("aeiouyAEIOUY", prev) {
					pairs++
				}
			case !strings.ContainsRune("“”‘’–—…•«»°€£©®™§·\u00a0×", r):
				signs++
			}
		}
		prev = r
	}
	if signs*10 > letters+signs || pairs*100 > 15*letters {
		return CodeOldViet
	}
	return ""
}
