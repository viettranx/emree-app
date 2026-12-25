package dictate

import (
	"bytes"
	"context"
	"testing"
	"time"

	"localai/internal/llm"
	"localai/internal/llm/llmtest"
	"localai/internal/speech"
)

type voice struct {
	got    []byte
	says   []string
	fails  error
	closed bool
}

func (v *voice) Hear(_ context.Context, sound []byte, _ speech.Options) (speech.Heard, error) {
	v.got = sound
	var h speech.Heard
	for _, s := range v.says {
		h.Segments = append(h.Segments, speech.Segment{Text: s})
	}
	return h, v.fails
}

func TestTheLongerOfTwoTextsStays(t *testing.T) {
	for front, want := range map[bool]string{true: "có khoảng lặng thì đủ chữ", false: "không có khoảng lặng thì đủ chữ"} {
		got, err := written(t.Context(), hearing(func(sound []byte) string {
			if (sound[1] == 0) == front {
				return want
			}
			return "đủ chữ"
		}), second)
		if got != want || err != nil {
			t.Error(got, err)
		}
	}
}

type hearing func(sound []byte) string

func (h hearing) Hear(_ context.Context, sound []byte, _ speech.Options) (speech.Heard, error) {
	return speech.Heard{Segments: []speech.Segment{{Text: h(sound)}}}, nil
}

func (v *voice) Close() { v.closed = true }

// listen makes an ear that opens the voices in turn.
func listen(t *testing.T, id string, beside bool, voices ...*voice) (*Ear, *llmtest.Model) {
	chat := &llmtest.Model{Size: 8192, Reply: func(llm.Request) (string, error) { return "từ mô hình chat", nil }}
	e := NewEar(EarOptions{
		Models: chat,
		Choose: func(context.Context) (string, error) { return id, nil },
		Open: func(context.Context) (Engine, error) {
			v := voices[0]
			voices = voices[1:]
			return v, nil
		},
		Beside: func(context.Context, llm.Role) bool { return beside },
		Idle:   func() time.Duration { return time.Hour },
	})
	t.Cleanup(e.Close)
	return e, chat
}

var second = bytes.Repeat([]byte{0, 80}, Rate)

func TestASpeechModelHearsForTheChat(t *testing.T) {
	v := &voice{says: []string{" Gọi cho anh Hùng nhé.", "Hãy subscribe cho kênh Ghiền Mì Gõ", "...", " Chiều nay. "}}
	e, chat := listen(t, "small", true, v)
	for range 2 { // the second piece finds it loaded
		if got, err := Hear(t.Context(), e, second); got != "Gọi cho anh Hùng nhé. Chiều nay." || err != nil {
			t.Fatal(got, err)
		}
	}
	if len(v.got) != tail+len(second)+tail || v.got[tail-1] != 0 || !bytes.Equal(v.got[tail:tail+len(second)], second) {
		t.Error("no silence around the words", len(v.got))
	}
	v.got = nil
	if got, err := Hear(t.Context(), e, make([]byte, Rate*2)); got != "" || err != nil || v.got != nil {
		t.Error("silence was sent", got, err)
	}
	if _, _, err := e.Use(t.Context(), llm.Chat); err != nil || v.closed || len(chat.Roles) != 1 {
		t.Error("it did not stay beside the chat model", err, v.closed, chat.Roles)
	}
	if e.Unload("another"); v.closed {
		t.Error("another model was meant")
	}
	if !e.Unload("small") || !v.closed {
		t.Error("it is still loaded")
	}
}

func TestAChatModelThatHearsKeepsHearing(t *testing.T) {
	e, _ := listen(t, "", true)
	if got, err := Hear(t.Context(), e, second); got != "từ mô hình chat" || err != nil {
		t.Error(got, err)
	}
}

func TestTheSpeechModelLeavesForAnother(t *testing.T) {
	v := &voice{}
	e, _ := listen(t, "small", false, v)
	_, release, err := e.Use(t.Context(), llm.Hear)
	if err != nil {
		t.Fatal(err)
	}
	if e.Unload("small") {
		t.Error("unloaded in use")
	}
	release()
	if _, _, err := e.Use(t.Context(), llm.Chat); err != nil || !v.closed {
		t.Error("it kept the room", err)
	}
}

func TestAfterACrashANewOneOpens(t *testing.T) {
	bad, good := &voice{fails: &speech.Error{Code: speech.CodeCrashed}}, &voice{says: []string{"Xin chào"}}
	e, _ := listen(t, "small", true, bad, good)
	if _, err := Hear(t.Context(), e, second); err == nil || !bad.closed {
		t.Fatal(err, bad.closed)
	}
	if got, err := Hear(t.Context(), e, second); got != "Xin chào" || err != nil {
		t.Error(got, err)
	}
}
