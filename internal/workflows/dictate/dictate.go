// Package dictate turns what the person says into text. The sound is only in memory and is gone afterwards.
package dictate

import (
	"context"
	"encoding/binary"
	"errors"
	"strings"
	"time"
	"unicode"

	"localai/internal/lang"
	"localai/internal/llm"
	"localai/internal/speech"
	"localai/internal/workflows/transcribe"
)

// Rate is the number of samples in a second. They are 16 bits, one channel, the lowest byte first.
const Rate = 16000

const (
	least    = Rate / 4 * 2  // bytes; a quarter of a second holds no word
	most     = 40 * Rate * 2 // bytes; the page cuts long speech after 28 seconds at the latest
	tail     = Rate / 2 * 2  // bytes of silence at the end, without which the model loses the last word
	nothing  = "[không có tiếng nói]"
	question = "Chép lại đúng từng lời nói trong đoạn ghi âm, bằng đúng ngôn ngữ người nói đang dùng. Chỉ viết lời nói, không dịch, không trả lời, không thêm gì khác. Nếu không nghe thấy lời nói nào thì chỉ viết: %s"
)

// ErrSound means the sound is not in the form this package needs.
var ErrSound = errors.New("the sound cannot be used")

// Prepare loads the model while the person begins to speak, and tells early when there is none.
func Prepare(ctx context.Context, source llm.Source) error {
	_, release, err := source.Use(ctx, llm.Hear)
	if err == nil {
		release()
	}
	return err
}

// Hear returns the words of a piece of sound, or nothing when nobody speaks in it.
func Hear(ctx context.Context, source llm.Source, sound []byte) (string, error) {
	if len(sound)%2 != 0 || len(sound) > most {
		return "", ErrSound
	}
	if len(sound) < least {
		return "", nil
	}
	m, release, err := source.Use(ctx, llm.Hear)
	if err != nil {
		return "", err
	}
	defer release()
	if ear, ok := m.(transcribe.Hearer); ok {
		return written(ctx, ear, louder(sound))
	}
	got, err := m.Generate(ctx, llm.Request{
		Messages: []llm.Message{{Role: "user", Content: asked(), Sound: wav(louder(sound))}},
		// Nobody speaks faster than this. It also ends a model that repeats itself.
		MaxTokens: 48 + len(sound)/2/Rate*14,
	}, nil)
	if err != nil {
		return "", err
	}
	return words(got.Text), nil
}

// written asks a speech model. The language is left to the model, which only gets a hint, because the person may speak another one.
// It listens twice, once with silence in front, and keeps the longer text: now and then such a model skips the first words, or takes all of them for the end of a video, and it seldom does so both times.
func written(ctx context.Context, ear transcribe.Hearer, sound []byte) (string, error) {
	if _, loudest := Measure(sound); loudest == 0 {
		return "", nil // it would make words up
	}
	padded := make([]byte, tail+len(sound)+tail)
	copy(padded[tail:], sound)
	best := ""
	for _, from := range []int{tail, 0} {
		got, err := ear.Hear(ctx, padded[from:], speech.Options{Likely: transcribe.Likely()})
		if err != nil {
			return "", err
		}
		var said []string
		for _, s := range got.Segments {
			if text := strings.TrimSpace(s.Text); letters(text) != "" && !transcribe.Invented(text) {
				said = append(said, text)
			}
		}
		if text := strings.Join(said, " "); len(strings.Fields(text)) > len(strings.Fields(best)) {
			best = text
		}
	}
	return best, nil
}

// Measure returns the length of the sound and its loudest sample, of 32767 at most.
func Measure(sound []byte) (time.Duration, int) {
	loudest := 0
	for i := 0; i+1 < len(sound); i += 2 {
		loudest = max(loudest, abs(sample(sound[i:])))
	}
	return time.Duration(len(sound)/2) * time.Second / Rate, loudest
}

// louder brings a weak microphone up to the loudness the model hears well.
func louder(sound []byte) []byte {
	const wanted, most = 20000, 20
	_, loudest := Measure(sound)
	if loudest == 0 || loudest >= wanted {
		return sound
	}
	gain := min(float64(wanted)/float64(loudest), most)
	out := make([]byte, len(sound))
	for i := 0; i+1 < len(sound); i += 2 {
		binary.LittleEndian.PutUint16(out[i:], uint16(int16(float64(sample(sound[i:]))*gain)))
	}
	return out
}

func sample(b []byte) int { return int(int16(binary.LittleEndian.Uint16(b))) }

func abs(n int) int { return max(n, -n) }

func asked() string { return lang.T(question, lang.T(nothing)) }

// words drops what the model writes when it heard nothing: the sign for that, or its own instructions.
func words(answer string) string {
	text := strings.TrimSpace(answer)
	if said := letters(text); said == "" || strings.Contains(letters(asked()), said) && len(strings.Fields(text)) > 2 || said == letters(lang.T(nothing)) {
		return ""
	}
	return text
}

func letters(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, s)
}

func wav(sound []byte) []byte {
	size := uint32(len(sound) + tail)
	b := make([]byte, 0, 44+int(size))
	b = append(b, "RIFF"...)
	b = binary.LittleEndian.AppendUint32(b, 36+size)
	b = append(b, "WAVEfmt "...)
	b = binary.LittleEndian.AppendUint32(b, 16)
	b = binary.LittleEndian.AppendUint16(b, 1) // plain samples
	b = binary.LittleEndian.AppendUint16(b, 1) // channels
	b = binary.LittleEndian.AppendUint32(b, Rate)
	b = binary.LittleEndian.AppendUint32(b, Rate*2)
	b = binary.LittleEndian.AppendUint16(b, 2)
	b = binary.LittleEndian.AppendUint16(b, 16)
	b = append(b, "data"...)
	b = binary.LittleEndian.AppendUint32(b, size)
	b = append(b, sound...)
	return append(b, make([]byte, tail)...)
}
