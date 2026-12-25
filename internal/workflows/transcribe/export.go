package transcribe

import (
	"fmt"
	"slices"
	"strings"
	"time"
)

// Text writes the lines one below the other. With times, each begins with its place in the recording.
func Text(lines []Line, times bool) string {
	var b strings.Builder
	for _, l := range lines {
		if times {
			s := int(l.Start / time.Second)
			fmt.Fprintf(&b, "[%02d:%02d:%02d] ", s/3600, s/60%60, s%60)
		}
		b.WriteString(l.Text + "\n")
	}
	return b.String()
}

// SRT writes subtitles, each line of the recording on one row.
func SRT(lines []Line) string {
	flat := slices.Clone(lines)
	for i := range flat {
		flat[i].Text = strings.Join(strings.Fields(flat[i].Text), " ")
	}
	return Subtitles(flat, false)
}

// Subtitles writes SRT, or VTT for web pages, and keeps the rows in each text. Players need subtitles that follow each other in time and never overlap.
func Subtitles(lines []Line, web bool) string {
	var b strings.Builder
	if web {
		b.WriteString("WEBVTT\n\n")
	}
	last := time.Duration(0)
	for i, l := range lines {
		from := max(l.Start, last)
		to := max(l.End, from+200*time.Millisecond)
		if i+1 < len(lines) && lines[i+1].Start > from {
			to = min(to, lines[i+1].Start)
		}
		last = to
		// An empty line would end the subtitle.
		var text []string
		for row := range strings.Lines(l.Text) {
			if row = strings.Join(strings.Fields(row), " "); row != "" {
				text = append(text, strings.ReplaceAll(row, "-->", "->"))
			}
		}
		times := stamp(from) + " --> " + stamp(to)
		words := strings.Join(text, "\n")
		if web {
			times = strings.ReplaceAll(times, ",", ".")
			words = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace(words)
		}
		fmt.Fprintf(&b, "%d\n%s\n%s\n\n", i+1, times, words)
	}
	return b.String()
}

func stamp(d time.Duration) string {
	ms := d.Milliseconds()
	return fmt.Sprintf("%02d:%02d:%02d,%03d", ms/3_600_000, ms/60_000%60, ms/1000%60, ms%1000)
}
