package report

import (
	"regexp"
	"strings"
)

// The Markdown of a text block: paragraphs, headings, lists, bold and italic. No links, no pictures, no HTML: what is not one of these
// is shown as the characters it is.
type mdBlock struct {
	Tag   string // p, h3, h4, ul, ol
	Spans []mdSpan
	Items [][]mdSpan
}

type mdSpan struct {
	Text                string
	Bold, Italic, Break bool
}

var (
	mdHeading = regexp.MustCompile(`^(#{1,6})\s+(.+)$`)
	mdBullet  = regexp.MustCompile(`^[-*•]\s+(.+)$`)
	mdNumber  = regexp.MustCompile(`^\d{1,3}[.)]\s+(.+)$`)
	mdMark    = regexp.MustCompile(`\*\*([^*\n]+)\*\*|__([^_\n]+)__|\*([^*\s][^*\n]*)\*`)
)

func marked(text string) []mdBlock {
	var out []mdBlock
	var open *mdBlock
	end := func() { open = nil }
	for l := range strings.SplitSeq(text, "\n") {
		l = strings.TrimSpace(l)
		list, item := "", ""
		if m := mdBullet.FindStringSubmatch(l); m != nil {
			list, item = "ul", m[1]
		} else if m := mdNumber.FindStringSubmatch(l); m != nil {
			list, item = "ol", m[1]
		}
		switch m := mdHeading.FindStringSubmatch(l); {
		case l == "":
			end()
		case m != nil:
			tag := "h4"
			if len(m[1]) <= 2 {
				tag = "h3"
			}
			out = append(out, mdBlock{Tag: tag, Spans: spans(m[2])})
			end()
		case list != "":
			if open == nil || open.Tag != list {
				out = append(out, mdBlock{Tag: list})
				open = &out[len(out)-1]
			}
			open.Items = append(open.Items, spans(item))
		case open != nil && open.Tag == "p":
			open.Spans = append(append(open.Spans, mdSpan{Break: true}), spans(l)...)
		default:
			out = append(out, mdBlock{Tag: "p", Spans: spans(l)})
			open = &out[len(out)-1]
		}
	}
	return out
}

func spans(s string) []mdSpan {
	var out []mdSpan
	for {
		m := mdMark.FindStringSubmatchIndex(s)
		if m == nil {
			break
		}
		if m[0] > 0 {
			out = append(out, mdSpan{Text: s[:m[0]]})
		}
		switch {
		case m[2] >= 0:
			out = append(out, mdSpan{Text: s[m[2]:m[3]], Bold: true})
		case m[4] >= 0:
			out = append(out, mdSpan{Text: s[m[4]:m[5]], Bold: true})
		default:
			out = append(out, mdSpan{Text: s[m[6]:m[7]], Italic: true})
		}
		s = s[m[1]:]
	}
	if s != "" {
		out = append(out, mdSpan{Text: s})
	}
	return out
}
