package assist

import (
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"

	"localai/internal/flow"
	"localai/internal/lang"
)

// find turns what the model wrote into a node: its id, or a title that only one node has.
func (d *draft) find(w *flow.Workflow, ref string) (*flow.Node, error) {
	ref = strings.Trim(ref, " \t\r\n\"'`“”«»[]")
	if ref == "" {
		return nil, no("Thiếu id của ô. %s", d.ids(w))
	}
	if n := node(w, ref); n != nil {
		return n, nil
	}
	for _, by := range []func(n *flow.Node) string{
		func(n *flow.Node) string { return n.ID },
		d.title,
		func(n *flow.Node) string { t, _, _ := strings.Cut(n.Type, "@"); return t },
	} {
		var found []*flow.Node
		for i := range w.Nodes {
			if plain(by(&w.Nodes[i])) == plain(ref) {
				found = append(found, &w.Nodes[i])
			}
		}
		if len(found) == 1 {
			return found[0], nil
		}
		if len(found) > 1 {
			var ids []string
			for _, n := range found {
				ids = append(ids, label(n.ID))
			}
			return nil, no("Có nhiều ô như vậy: %s. Hãy ghi đúng id.", strings.Join(ids, ", "))
		}
	}
	return nil, no("Không có ô «%s» trong bản nháp. %s", label(ref), d.ids(w))
}

func (d *draft) ids(w *flow.Workflow) string {
	if len(w.Nodes) == 0 {
		return lang.T("Bản nháp chưa có ô nào.")
	}
	var ids []string
	for _, n := range w.Nodes[:min(len(w.Nodes), 40)] {
		ids = append(ids, label(n.ID))
	}
	return lang.T("Các id đang có: %s.", strings.Join(ids, ", "))
}

// freeID makes an id in the way of the editor. It is also not one of a node that was removed, which would look like the same node.
func (d *draft) freeID(kind string) string {
	stem := kind[strings.LastIndex(kind, ".")+1:]
	for n := 1; ; n++ {
		if id := stem + "_" + itoa(n); node(d.now, id) == nil && node(d.was, id) == nil {
			return id
		}
	}
}

// plain is a text without accents, capitals and signs around it, for comparing what a model wrote.
func plain(s string) string {
	s = strings.Map(func(r rune) rune {
		switch {
		case unicode.Is(unicode.Mn, r):
			return -1
		case r == 'đ' || r == 'Đ':
			return 'd'
		case strings.ContainsRune("“”«»\"'`…", r):
			return -1
		}
		return unicode.ToLower(r)
	}, norm.NFD.String(s))
	return strings.Join(strings.Fields(s), " ")
}

const maxLabel = 60 // letters of a name that the model sees or wrote

// label shortens a name and keeps it on its line.
func label(s string) string {
	s = strings.Join(strings.Fields(strings.NewReplacer("«", "'", "»", "'", "|", "/", "<", "(", ">", ")").Replace(s)), " ")
	return shorten(s, maxLabel, "…")
}

// shorten cuts a text to a number of letters and marks the place.
func shorten(s string, most int, mark string) string {
	if len(s) <= most {
		return s
	}
	if r := []rune(s); len(r) > most {
		return string(r[:most]) + mark
	}
	return s
}
