package knowledge

import (
	"regexp"
	"strings"
	"unicode/utf8"

	"localai/internal/lang"
)

const (
	pieceSize = 900 // letters, about 300 tokens: small enough that eight of them fit in a small window
	overlap   = 150 // letters of the end that the next piece begins with, so that a thought cut in two is found
)

// piece is a stretch of a document with the place where it stands.
type piece struct{ place, text string }

var pageLine = regexp.MustCompile(`^\[(?:Trang|Page) (\d+)/\d+\]$`)

// cut divides a document at its lines. A new page or heading begins a new piece, and each piece of a table begins with the names of its columns.
func cut(text string) []piece {
	var out []piece
	var lines []string
	page, heading, columns := "", "", ""
	size := 0
	flush := func(more bool) {
		body := strings.TrimSpace(strings.Join(lines, "\n"))
		if body != "" && body != columns {
			place := page
			if heading != "" {
				place = strings.TrimPrefix(place+", "+heading, ", ")
			}
			out = append(out, piece{place, body})
		}
		last := ""
		if len(lines) > 0 {
			last = lines[len(lines)-1]
		}
		lines, size = nil, 0
		switch {
		case !more:
		case columns != "":
			lines, size = []string{columns}, utf8.RuneCountInString(columns)
		case utf8.RuneCountInString(last) <= overlap:
			lines, size = []string{last}, utf8.RuneCountInString(last)
		}
	}
	for raw := range strings.Lines(text) {
		line := strings.TrimSpace(raw)
		if m := pageLine.FindStringSubmatch(line); m != nil {
			flush(false)
			page, columns = lang.T("trang %s", m[1]), ""
			continue
		}
		if title := strings.TrimLeft(line, "#"); title != line && strings.HasPrefix(title, " ") {
			flush(false)
			heading, columns = short(strings.TrimSpace(title), 100), ""
		}
		isRow := strings.HasPrefix(line, "|")
		if isRow && columns == "" && utf8.RuneCountInString(line) < pieceSize/3 {
			columns = line
		} else if !isRow {
			columns = ""
		}
		for _, part := range parts(line) {
			n := utf8.RuneCountInString(part)
			if size > 0 && size+n > pieceSize {
				flush(true)
			}
			lines, size = append(lines, part), size+n
		}
	}
	flush(false)
	return out
}

// parts divides a line that is longer than a piece, at the end of a sentence or at least between two words.
func parts(line string) (out []string) {
	for utf8.RuneCountInString(line) > pieceSize {
		end := len(string([]rune(line)[:pieceSize]))
		at := strings.LastIndex(line[:end], ". ") + 1
		if at < end/2 {
			at = strings.LastIndex(line[:end], " ")
		}
		if at <= 0 {
			at = end
		}
		out = append(out, strings.TrimSpace(line[:at]))
		line = strings.TrimSpace(line[at:])
	}
	return append(out, line)
}

func short(s string, most int) string {
	if r := []rune(s); len(r) > most {
		return string(r[:most]) + "…"
	}
	return s
}
