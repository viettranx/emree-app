package nodes

import (
	"context"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"

	"localai/internal/flow"
	"localai/internal/grounding"
	"localai/internal/lang"
)

const (
	mostCells = 4_000_000 // of the table that finds the sentences both texts have
	mostPairs = 40_000    // of the one that finds the new wording of a sentence
	alike     = 0.5       // from here on two sentences are the same one, worded differently
)

func textChanges() flow.Definition {
	return flow.Definition{
		Manifest: flow.Manifest{Type: "text.changes", Version: 1, Group: "doc", Icon: "columns-3", Title: "So từng câu", About: "Tìm mọi câu đã đổi, thêm hoặc bỏ giữa hai bản", Words: []string{"so sánh", "khác nhau", "hợp đồng"},
			Inputs:   []flow.Port{{ID: "a", Title: "Bản cũ", Kinds: []flow.Kind{flow.Text}}, {ID: "b", Title: "Bản mới", Kinds: []flow.Kind{flow.Text}}},
			Outputs:  []flow.Output{{ID: "t", Title: "Chỗ đã đổi", Kind: flow.Text}},
			Settings: []flow.Setting{{ID: "most", Title: "Nhiều nhất bao nhiêu chỗ", Advanced: true, Control: flow.CtlNumber, Default: 300, Min: num(1), Max: num(2000), Whole: true}},
		},
		Run: func(_ context.Context, c *flow.Call) (map[string]flow.Value, error) {
			a, b := c.In["a"].Text(), c.In["b"].Text()
			if strings.TrimSpace(a) == "" || strings.TrimSpace(b) == "" { // a scan that could not be read is not a text without sentences
				return nil, flow.Fail("text_empty")
			}
			return out("t", flow.TextValue(changesTable(changes(statements(a), statements(b)), int(c.Settings.Number("most"))))), nil
		},
	}
}

func changesTable(list []change, most int) string {
	if len(list) == 0 {
		return lang.T("Hai bản giống nhau từng câu.")
	}
	cell := func(s string) string {
		if s == "" {
			return lang.T("(không có)")
		}
		return strings.ReplaceAll(s, "|", cellBar)
	}
	lines := []string{lang.T("| Bản cũ | Bản mới |"), "| --- | --- |"}
	for _, x := range list[:min(most, len(list))] {
		lines = append(lines, "| "+cell(x.old)+" | "+cell(x.new)+" |")
	}
	if left := len(list) - most; left > 0 {
		lines = append(lines, "", lang.T("Còn %d chỗ khác chưa ghi ra ở đây.", left))
	}
	return strings.Join(lines, "\n")
}

var listMark = regexp.MustCompile(`^(?:#{1,6}|[-*•+])\s+`)

// statements divides a text into its sentences. Lines that only a page has cut are joined first, so that a PDF compares with a Word file.
func statements(text string) (out []string) {
	var lines []string
	joins := false
	for l := range strings.Lines(pageMark.ReplaceAllString(norm.NFC.String(text), "")) {
		l = oneLine(l)
		marked := listMark.MatchString(l)
		l = listMark.ReplaceAllString(l, "")
		first, _ := utf8.DecodeRuneInString(l)
		if n := len(lines) - 1; joins && !marked && unicode.IsLower(first) {
			lines[n] += " " + l
		} else if l != "" {
			lines = append(lines, l)
		} else {
			continue // also a blank line may only be the end of a page
		}
		joins = !strings.HasPrefix(l, "|") && !strings.ContainsAny(l[len(l)-1:], ".;:!?|")
	}
	for _, l := range lines {
		if strings.HasPrefix(l, "|") { // a row of a table stays whole
			if strings.Trim(l, "|-: ") != "" {
				out = append(out, l)
			}
			continue
		}
		from := 0
		for i := 0; i+2 < len(l); i++ {
			next, _ := utf8.DecodeRuneInString(l[i+2:])
			if strings.IndexByte(".;!?", l[i]) >= 0 && l[i+1] == ' ' && unicode.IsUpper(next) && longWord(l[from:i]) {
				out = append(out, l[from:i+1])
				from = i + 2
			}
		}
		out = append(out, l[from:])
	}
	return out
}

// longWord is false behind "TP", "Mr" and "1", whose point does not end a sentence.
func longWord(s string) bool {
	word := s[strings.LastIndexByte(s, ' ')+1:]
	return strings.Contains(s, " ") && (utf8.RuneCountInString(word) > 2 || strings.ContainsFunc(word, unicode.IsDigit))
}

// change is one place where two texts differ. An empty side means that only the other text has the sentence.
type change struct{ old, new string }

// changes names every sentence that is not in both texts at the same place. Nothing is left out: what cannot be matched is named on both sides.
func changes(a, b []string) (out []change) {
	for len(a) > 0 && len(b) > 0 && a[0] == b[0] {
		a, b = a[1:], b[1:]
	}
	for len(a) > 0 && len(b) > 0 && a[len(a)-1] == b[len(b)-1] {
		a, b = a[:len(a)-1], b[:len(b)-1]
	}
	if len(a) == 0 || len(b) == 0 {
		return reworded(a, b)
	}
	if len(a)*len(b) > mostCells {
		// A sentence that stands once in each text divides both; without one all of it counts as changed.
		if i, j, ok := anchor(a, b); ok {
			return append(changes(a[:i], b[:j]), changes(a[i+1:], b[j+1:])...)
		}
		return reworded(a, b)
	}
	i, j := 0, 0
	for _, p := range best(len(a), len(b), func(i, j int) float64 {
		if a[i] == b[j] {
			return 1
		}
		return 0
	}) {
		out = append(out, reworded(a[i:p[0]], b[j:p[1]])...)
		i, j = p[0]+1, p[1]+1
	}
	return append(out, reworded(a[i:], b[j:])...)
}

// anchor finds the sentence nearest to the middle that stands exactly once in each text.
func anchor(a, b []string) (i, j int, ok bool) {
	count := func(list []string) map[string]int {
		m := map[string]int{}
		for _, s := range list {
			m[s]++
		}
		return m
	}
	inA, inB := count(a), count(b)
	for step := range len(a) {
		at := len(a)/2 + (step+1)/2*(1-step%2*2)
		if at >= 0 && at < len(a) && inA[a[at]] == 1 && inB[a[at]] == 1 {
			return at, slices.Index(b, a[at]), true
		}
	}
	return 0, 0, false
}

// reworded puts the old and the new wording of a sentence side by side.
func reworded(a, b []string) (out []change) {
	var pairs [][2]int
	if len(a) > 0 && len(b) > 0 && len(a)*len(b) <= mostPairs {
		words := func(list []string) (out []map[string]int) {
			for _, s := range list {
				m := map[string]int{}
				for _, w := range grounding.Words(s) {
					m[w]++
				}
				out = append(out, m)
			}
			return out
		}
		x, y := words(a), words(b)
		pairs = best(len(a), len(b), func(i, j int) float64 {
			both, all := 0, 0
			for w, n := range x[i] {
				both += min(n, y[j][w])
				all += n
			}
			for _, n := range y[j] {
				all += n
			}
			if share := 2 * float64(both) / float64(max(all, 1)); share >= alike {
				return share
			}
			return 0
		})
	}
	i, j := 0, 0
	single := func(toA, toB int) {
		for ; i < toA; i++ {
			out = append(out, change{old: a[i]})
		}
		for ; j < toB; j++ {
			out = append(out, change{new: b[j]})
		}
	}
	for _, p := range pairs {
		single(p[0], p[1])
		out = append(out, change{a[i], b[j]})
		i, j = i+1, j+1
	}
	single(len(a), len(b))
	return out
}

// best picks pairs in the order of both lists, with the highest sum of likeness.
func best(n, m int, like func(i, j int) float64) (out [][2]int) {
	sum := make([]float32, (n+1)*(m+1)) // of what is left from i and j on
	at := func(i, j int) *float32 { return &sum[i*(m+1)+j] }
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			v := max(*at(i+1, j), *at(i, j+1))
			if l := like(i, j); l > 0 {
				v = max(v, *at(i+1, j+1)+float32(l))
			}
			*at(i, j) = v
		}
	}
	for i, j := 0, 0; i < n && j < m; {
		switch *at(i, j) {
		case *at(i+1, j):
			i++
		case *at(i, j+1):
			j++
		default:
			out = append(out, [2]int{i, j})
			i, j = i+1, j+1
		}
	}
	return out
}
