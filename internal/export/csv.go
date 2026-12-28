package export

import (
	"bytes"
	"encoding/csv"
	"errors"

	"localai/internal/parsers"
)

var errNoTable = errors.New("the answer has no table")

// CSV returns the tables of a page. An empty line stands between two of them.
func CSV(page string) ([]byte, error) {
	root, err := body(page)
	if err != nil {
		return nil, err
	}
	var b bytes.Buffer
	b.WriteString("\uFEFF") // Excel only reads Vietnamese letters right with this in front
	w := csv.NewWriter(&b)
	found := false
	for n := range root.Descendants() {
		if !is(n, "table") {
			continue
		}
		if found {
			w.Flush()
			b.WriteByte('\n')
		}
		found = true
		for _, line := range rows(n) {
			record := make([]string, len(line))
			for i, c := range line {
				record[i] = parsers.Harmless(words(c))
			}
			if err := w.Write(record); err != nil {
				return nil, err
			}
		}
	}
	if !found {
		return nil, errNoTable
	}
	w.Flush()
	return b.Bytes(), w.Error()
}
