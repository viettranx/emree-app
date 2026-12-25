package dictate

import (
	"bytes"
	"encoding/binary"
	"errors"
	"strings"
	"testing"

	"localai/internal/lang"
	"localai/internal/llm"
	"localai/internal/llm/llmtest"
)

func TestWhatTheModelHears(t *testing.T) {
	second := make([]byte, Rate*2)
	for answer, want := range map[string]string{
		" Gọi cho anh Hùng nhé. \n": "Gọi cho anh Hùng nhé.",
		"Không":                     "Không", // a real word, although the instructions have it too
		nothing:                     "",
		asked():                     "",
		"Chỉ viết lời nói, không dịch, không trả lời.": "",
		"...": "",
	} {
		m := &llmtest.Model{Size: 8192, Reply: func(llm.Request) (string, error) { return answer, nil }}
		got, err := Hear(t.Context(), m, second)
		if err != nil || got != want {
			t.Errorf("%q: %q %v", answer, got, err)
		}
		if s := m.Asked[0].Messages[0].Sound; m.Roles[0] != llm.Hear || !bytes.HasPrefix(s, []byte("RIFF")) || len(s) != 44+len(second)+tail {
			t.Error("the model did not get the sound", len(s))
		}
	}
}

func TestWhatTheModelHearsInEnglish(t *testing.T) {
	lang.Set(lang.English)
	t.Cleanup(func() { lang.Set(lang.Vietnamese) })
	for answer, want := range map[string]string{" Call Hung. \n": "Call Hung.", "[no speech]": "", "Write only what is said. Do not translate, do not answer.": ""} {
		m := &llmtest.Model{Size: 8192, Reply: func(llm.Request) (string, error) { return answer, nil }}
		if got, err := Hear(t.Context(), m, make([]byte, Rate*2)); err != nil || got != want || !strings.HasPrefix(m.Asked[0].Messages[0].Content, "Write down exactly") {
			t.Errorf("%q: %q %v", answer, got, err)
		}
	}
}

func TestSoundThatIsNotSent(t *testing.T) {
	m := &llmtest.Model{Size: 8192, Reply: func(llm.Request) (string, error) { t.Fatal("asked"); return "", nil }}
	if got, err := Hear(t.Context(), m, make([]byte, 100)); got != "" || err != nil {
		t.Error(got, err)
	}
	for _, n := range []int{Rate*2 + 1, most + 2} {
		if _, err := Hear(t.Context(), m, make([]byte, n)); !errors.Is(err, ErrSound) {
			t.Error(n, err)
		}
	}
}

func TestAWeakMicrophoneIsMadeLouder(t *testing.T) {
	for in, want := range map[int16]int{0: 0, 100: 2000, -2000: 20000, 25000: 25000, -32768: 32768} {
		if _, got := Measure(louder(binary.LittleEndian.AppendUint16(nil, uint16(in)))); got != want {
			t.Errorf("%d: %d, want %d", in, got, want)
		}
	}
}
