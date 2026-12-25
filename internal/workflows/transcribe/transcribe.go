package transcribe

import (
	"context"
	"errors"
	"io"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"localai/internal/speech"
)

// Doubt says why a line should be listened to again.
type Doubt string

const (
	Unsure   Doubt = "unsure"   // the model itself was not sure
	Cut      Doubt = "cut"      // the model stopped in the middle
	Repeated Doubt = "repeated" // the same words again and again
	Phantom  Doubt = "phantom"  // words that models write when nobody speaks
)

// Line is something that was said. The words are exactly those of the model.
type Line struct {
	Start time.Duration `json:"start"`
	End   time.Duration `json:"end"`
	Text  string        `json:"text"`
	Doubt Doubt         `json:"doubt,omitempty"`
}

// Hearer is a loaded speech model.
type Hearer interface {
	Hear(ctx context.Context, sound []byte, o speech.Options) (speech.Heard, error)
}

// Sound is a recording: 16-bit samples, 16000 a second, one channel.
type Sound interface {
	io.ReaderAt
	Size() int64
}

// Options of a run.
type Options struct {
	speech.Options
	// From continues a run that was stopped: the Done of its last Progress.
	From time.Duration
	// OnProgress gets every new line once, in order. It may store them; an error from it stops the run.
	OnProgress func(Progress) error
}

// Progress says how far the run is.
type Progress struct {
	Done  time.Duration
	Total time.Duration
	Lines []Line
}

// Run goes through the recording. When it returns nil, all lines have been given to OnProgress.
func Run(ctx context.Context, model Hearer, sound Sound, o Options) error {
	loud, err := loudness(sound, sound.Size())
	if err != nil {
		return err
	}
	total := time.Duration(sound.Size()/2) * time.Second / rate
	tell := func(done time.Duration, lines []Line) error {
		if o.OnProgress == nil {
			return nil
		}
		return o.OnProgress(Progress{Done: min(done, total), Total: total, Lines: lines})
	}
	before := "" // the last line, to notice repetition across pieces
	times := 0
	for _, p := range cut(loud) {
		if p.end() <= o.From {
			continue
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		at := int64(p.from) * 2 * frame
		buf := make([]byte, min(int64(p.to)*2*frame, sound.Size())-at)
		if _, err := sound.ReadAt(buf, at); err != nil && !errors.Is(err, io.EOF) {
			return err
		}
		heard, err := model.Hear(ctx, buf, o.Options)
		if err != nil {
			return err
		}
		var lines []Line
		for _, s := range heard.Segments {
			l := Line{Start: min(p.start()+max(s.Start, 0), p.end()), End: min(p.start()+max(s.End, s.Start, 0), p.end()), Text: strings.TrimSpace(s.Text)}
			if l.Text == "" {
				continue
			}
			key := plain(l.Text)
			if key == before {
				times++
			} else {
				before, times = key, 1
			}
			switch {
			case phantom(key):
				l.Doubt = Phantom
			case times >= 3 || loops(key):
				l.Doubt = Repeated
			case heard.Known && heard.Sure < -1:
				l.Doubt = Unsure
			}
			lines = append(lines, l)
		}
		if n := len(lines); heard.Cut && n > 0 && lines[n-1].Doubt == "" {
			lines[n-1].Doubt = Cut
		}
		if err := tell(p.end(), lines); err != nil {
			return err
		}
	}
	return tell(total, nil)
}

// Words cleans the names and terms that may come up, and refuses too many of them.
func Words(words []string) ([]string, error) {
	list := []string{}
	for _, w := range words {
		if w = strings.Join(strings.Fields(strings.ToValidUTF8(w, "")), " "); w == "" || slices.Contains(list, w) {
			continue
		}
		if list = append(list, w); utf8.RuneCountInString(w) > maxWord || len(list) > maxWords {
			return nil, ErrOption
		}
	}
	return list, nil
}

// phantoms are endings of videos that speech models learned and write over music and silence.
var phantoms = []string{
	"subscribe cho kênh", "đăng ký kênh", "đăng kí kênh", "bỏ lỡ những video", "cảm ơn các bạn đã theo dõi", "hẹn gặp lại các bạn trong những video",
	"thanks for watching", "thank you for watching", "subtitles by",
}

// Invented reports whether a model writes such words when nobody speaks, or repeats itself.
func Invented(text string) bool {
	key := plain(text)
	return phantom(key) || loops(key)
}

func phantom(key string) bool {
	return len(strings.Fields(key)) <= 25 && slices.ContainsFunc(phantoms, func(p string) bool { return strings.Contains(key, p) })
}

// loops reports whether the end of a line says the same few words at least four times.
func loops(key string) bool {
	w := strings.Fields(key)
	for n := 1; n <= 8 && 4*n <= len(w); n++ {
		last, same := w[len(w)-n:], 1
		for i := len(w) - 2*n; i >= 0 && slices.Equal(w[i:i+n], last); i -= n {
			same++
		}
		if same >= 4 {
			return true
		}
	}
	return false
}

func plain(s string) string {
	return strings.Join(strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return strings.ContainsRune(" \t\n.,!?;:…\"'“”", r) }), " ")
}
