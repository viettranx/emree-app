package transcribe

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"math"
	"strings"
	"testing"
	"time"

	"localai/internal/speech"
)

// recording makes sound from pairs: seconds and loudness. A small hum stands for the room.
func recording(parts ...float64) memory {
	var b []byte
	n := 0
	for i := 0; i < len(parts); i += 2 {
		for range int(parts[i] * rate) {
			v := (parts[i+1] + 20) * math.Sin(float64(n)/7)
			b = binary.LittleEndian.AppendUint16(b, uint16(int16(v)))
			n++
		}
	}
	return memory{bytes.NewReader(b)}
}

type memory struct{ *bytes.Reader }

func (m memory) Size() int64 { return m.Reader.Size() }

func pieces(t *testing.T, m memory) []piece {
	t.Helper()
	loud, err := loudness(m, m.Size())
	if err != nil {
		t.Fatal(err)
	}
	return cut(loud)
}

func TestCut(t *testing.T) {
	for name, c := range map[string]struct {
		sound memory
		want  int
	}{
		"nothing":            {recording(), 0},
		"silence":            {recording(20, 0), 0},
		"steady noise":       {recording(60, 250), 0},
		"a click":            {recording(5, 0, .05, 5000, 5, 0), 0},
		"one sentence":       {recording(3, 0, 4, 5000, 3, 0), 1},
		"two far apart":      {recording(1, 0, 4, 5000, 5, 0, 4, 5000, 1, 0), 2},
		"short pauses":       {recording(1, 0, 4, 5000, .6, 0, 4, 5000, .6, 0, 4, 5000, 1, 0), 1},
		"a weak voice":       {recording(3, 0, 4, 200, 3, 0), 1},
		"cut at good pauses": {recording(1, 0, 16, 5000, .6, 0, 16, 5000, .6, 0, 5, 5000, 1, 0), 3},
	} {
		t.Run(name, func(t *testing.T) {
			got := pieces(t, c.sound)
			if len(got) != c.want {
				t.Errorf("%v", got)
			}
		})
	}
}

func TestNoPieceIsTooLongAndNoSpeechIsLost(t *testing.T) {
	// A minute without a pause; only the voice gets lower for a moment now and then.
	parts := []float64{2, 0}
	for range 12 {
		parts = append(parts, 5, 5000, .06, 1500)
	}
	got := pieces(t, recording(append(parts, 3, 0)...))
	if len(got) < 3 {
		t.Fatal(got)
	}
	for i, p := range got {
		if p.end()-p.start() > 28500*time.Millisecond {
			t.Error("too long", p.start(), p.end())
		}
		if i > 0 && p.from != got[i-1].to {
			t.Error("a gap in the middle of speech", got[i-1], p)
		}
	}
	if got[0].start() > 2*time.Second || got[len(got)-1].end() < 62*time.Second {
		t.Error("an end is missing", got)
	}
}

type script struct {
	answers []speech.Heard
	calls   int
	fail    error
}

func (s *script) Hear(context.Context, []byte, speech.Options) (speech.Heard, error) {
	if s.fail != nil {
		return speech.Heard{}, s.fail
	}
	h := s.answers[min(s.calls, len(s.answers)-1)]
	s.calls++
	return h, nil
}

func say(words string) speech.Heard {
	return speech.Heard{Segments: []speech.Segment{{Start: time.Second, End: 2 * time.Second, Text: words}}}
}

func TestRun(t *testing.T) {
	sound := recording(1, 0, 4, 5000, 5, 0, 4, 5000, 5, 0, 4, 5000, 1, 0)
	unsure := say("nghe không rõ lắm")
	unsure.Sure, unsure.Known = -1.4, true
	broken := say("rồi sau đó")
	broken.Cut = true
	var got []Line
	var last Progress
	run := func(m Hearer, from time.Duration) error {
		got = nil
		return Run(t.Context(), m, sound, Options{From: from, OnProgress: func(p Progress) error { got, last = append(got, p.Lines...), p; return nil }})
	}
	if err := run(&script{answers: []speech.Heard{say(" Chốt thứ Sáu. "), unsure, broken}}, 0); err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 || got[0].Text != "Chốt thứ Sáu." || got[0].Doubt != "" || got[1].Doubt != Unsure || got[2].Doubt != Cut {
		t.Error(got)
	}
	if got[1].Start < 10*time.Second || got[1].Start > 11*time.Second {
		t.Error("times do not count from the beginning of the recording", got[1].Start)
	}
	if last.Done != last.Total || last.Total != 24*time.Second {
		t.Error(last)
	}
	m := &script{answers: []speech.Heard{say("phần còn lại")}}
	if err := run(m, 6*time.Second); err != nil || m.calls != 2 {
		t.Error("continuing heard", m.calls, err)
	}
	if err := run(&script{answers: []speech.Heard{say("dạ vâng")}}, 0); err != nil || got[1].Doubt != "" || got[2].Doubt != Repeated {
		t.Error(got, err)
	}
	lost := errors.New("lost")
	if err := run(&script{fail: lost}, 0); !errors.Is(err, lost) {
		t.Error(err)
	}
}

func TestDoubts(t *testing.T) {
	for s, want := range map[string]bool{"Hãy subscribe cho kênh để không bỏ lỡ những video hấp dẫn.": true, "Gửi lại bảng kiểm kho cho chị Lan.": false} {
		if phantom(plain(s)) != want {
			t.Error(s)
		}
	}
	for s, want := range map[string]bool{"được được được được": true, "thì là thì là thì là thì là": true, "một hai ba bốn năm": false, "dạ dạ vâng": false} {
		if loops(plain(s)) != want {
			t.Error(s)
		}
	}
}

func TestExports(t *testing.T) {
	lines := []Line{{0, 2 * time.Second, "Một", ""}, {1500 * time.Millisecond, 3 * time.Second, "Hai\n\nba", ""}, {3 * time.Second, 3 * time.Second, "Bốn", ""}, {3723 * time.Second, 3724 * time.Second, "Năm", ""}}
	srt := SRT(lines)
	for _, want := range []string{"1\n00:00:00,000 --> 00:00:01,500\nMột\n\n", "Hai ba\n", "00:00:03,000 --> 00:00:03,200", "01:02:03,000"} {
		if !strings.Contains(srt, want) {
			t.Errorf("no %q in\n%s", want, srt)
		}
	}
	if got := Text(lines[3:], true); got != "[01:02:03] Năm\n" {
		t.Error(got)
	}
}
