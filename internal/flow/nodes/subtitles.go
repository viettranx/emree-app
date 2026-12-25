package nodes

import (
	"cmp"
	"context"
	"math"
	"strings"
	"time"
	"unicode/utf8"

	"localai/internal/flow"
	"localai/internal/lang"
	"localai/internal/workflows/transcribe"
)

func subsMake() flow.Definition {
	return flow.Definition{
		Manifest: docNode(flow.Manifest{Type: "subs.make", Icon: "captions", Title: "Làm phụ đề", About: "Tệp phụ đề từ bản chép lời",
			Inputs:  []flow.Port{{ID: "t", Title: "Bản chép lời", Kinds: []flow.Kind{flow.Transcript}}, {ID: "s", Title: "Thứ tiếng thứ hai", Kinds: []flow.Kind{flow.Transcript}, Optional: true}},
			Outputs: []flow.Output{{ID: "f", Title: "Phụ đề", Kind: flow.File}},
			Settings: append([]flow.Setting{
				{ID: "format", Title: "Dạng phụ đề", Control: flow.CtlSegmented, Default: "srt", Options: options("srt", "SRT", "vtt", "VTT")},
				{ID: "width", Title: "Mỗi dòng tối đa", Control: flow.CtlSlider, Default: 42, Min: num(20), Max: num(60), Whole: true, Unit: "chữ"},
				{ID: "title", Title: "Tên tệp", Control: flow.CtlPrompt, Max: num(200)},
			}, advanced(
				flow.Setting{ID: "rows", Title: "Số dòng", Control: flow.CtlSegmented, Default: "2", Options: options("1", "1", "2", "2")},
				flow.Setting{ID: "shortest", Title: "Thời gian hiện tối thiểu", Control: flow.CtlNumber, Default: 1, Min: num(0), Max: num(10), Unit: "giây"},
			)...)}),
		Run: func(_ context.Context, c *flow.Call) (map[string]flow.Value, error) {
			s, ok := c.In["t"].Script()
			if !ok {
				return nil, flow.Fail("unexpected")
			}
			if len(s.Lines) == 0 {
				return nil, flow.Fail("text_empty")
			}
			second, _ := c.In["s"].Script()
			other := beside(s.Lines, second.Lines)
			width, most := int(c.Settings.Number("width")), 2
			if c.Settings.Text("rows") == "1" {
				most = 1
			}
			var cues []transcribe.Line
			for i, l := range s.Lines {
				cues = append(cues, cuesOf(l, other[i], width, most)...)
			}
			shortest := time.Duration(c.Settings.Number("shortest") * float64(time.Second))
			for i := range cues { // what follows cuts it short again when there is no time
				cues[i].End = max(cues[i].End, cues[i].Start+shortest)
			}
			vtt := c.Settings.Text("format") == "vtt"
			ext := ".srt"
			if vtt {
				ext = ".vtt"
			}
			return saved(c, "f", cmp.Or(oneLine(filled(c, "title")), lang.T("Phụ đề")), ext, []byte(transcribe.Subtitles(cues, vtt)))
		},
	}
}

// beside finds the words of the second language for each line: line by line when both have the same lines, otherwise by the time in the middle of each.
func beside(lines, second []flow.Said) []string {
	out := make([]string, len(lines))
	if len(lines) == len(second) {
		for i := range second {
			out[i] = second[i].Text
		}
		return out
	}
	at := 0
	for _, x := range second {
		middle := (x.Start + x.End) / 2
		for at+1 < len(lines) && lines[at+1].Start <= middle {
			at++
		}
		out[at] = strings.TrimSpace(out[at] + " " + x.Text)
	}
	return out
}

// cuesOf divides a line into subtitles of so many rows. Each gets a share of the time by the number of its letters.
func cuesOf(l flow.Said, other string, width, most int) []transcribe.Line {
	a, words := wrap(l.Text, width), strings.Fields(other)
	parts := max((len(a)+most-1)/most, 1)
	second := func(i int) []string { return wrap(strings.Join(share(words, i, parts), " "), width) }
	for i := 0; i < parts && parts < len(words); i++ { // until the second language has room too
		if len(second(i)) > most {
			parts, i = parts+1, -1
		}
	}
	total := max(utf8.RuneCountInString(l.Text), 1)
	var out []transcribe.Line
	at, length := l.Start, float64(l.End-l.Start)
	letters := 0
	for i := range parts {
		mine := share(a, i, parts)
		letters += utf8.RuneCountInString(strings.Join(mine, " ")) + 1
		end := l.Start + int64(math.Round(length*min(float64(letters)/float64(total), 1)))
		if i == parts-1 {
			end = l.End
		}
		out = append(out, transcribe.Line{Start: ms(at), End: ms(end), Text: strings.Join(append(mine, second(i)...), "\n")})
		at = end
	}
	return out
}

func ms(n int64) time.Duration { return time.Duration(n) * time.Millisecond }

func share(rows []string, i, parts int) []string {
	return append([]string{}, rows[len(rows)*i/parts:len(rows)*(i+1)/parts]...)
}

// wrap divides a text into rows between words. A word that is longer than a row stays whole.
func wrap(s string, width int) (rows []string) {
	for _, w := range strings.Fields(s) {
		if n := len(rows); n > 0 && utf8.RuneCountInString(rows[n-1])+1+utf8.RuneCountInString(w) <= width {
			rows[n-1] += " " + w
		} else {
			rows = append(rows, w)
		}
	}
	return rows
}
