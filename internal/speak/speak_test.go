package speak

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"localai/internal/llm"
	"localai/internal/media"
	"localai/internal/speech"
	"localai/internal/storage"
	"localai/internal/workflows/transcribe"
)

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func TestSplit(t *testing.T) {
	got := split("# Thông báo\nTP. Hồ Chí Minh mưa to. Giá 1.250.000 đồng! Ông nói: “Về đi.” Rồi thôi…\n\n1. Ăn cơm. [cười] <|x|>Xong\n---\nPGS. TS. Lan")
	want := []string{"+Thông báo", "+TP. Hồ Chí Minh mưa to.", "Giá 1.250.000 đồng!", "Ông nói: “Về đi.”", "Rồi thôi…", "+1. Ăn cơm.", "Xong", "+PGS. TS. Lan"}
	var have []string
	for _, s := range got {
		if s.opens {
			s.text = "+" + s.text
		}
		have = append(have, s.text)
	}
	if strings.Join(have, "|") != strings.Join(want, "|") {
		t.Errorf("got  %q\nwant %q", have, want)
	}
	long := strings.Repeat("một câu dài, ", 100)
	joined := ""
	for _, s := range split(long) {
		if n := len([]rune(s.text)); n > longest+1 {
			t.Error("a piece has", n, "letters")
		}
		joined += s.text + " "
	}
	if joined != long {
		t.Error("words were lost")
	}
}

func TestDiffers(t *testing.T) {
	for name, c := range map[string]struct {
		written, heard string
		want           bool
	}{
		"same":              {"Cửa hàng mở cửa từ 8 giờ sáng.", "cửa hàng mở cửa từ tám giờ sáng", false},
		"numbers as digits": {"Giá là 1.250.000 đồng", "Giá là 1,250,000 đồng.", false},
		"another number":    {"Phòng 215 ở tầng hai", "Phòng 250 ở tầng hai", true},
		"other words":       {"Mời quý khách vào quầy thanh toán", "Mồi quý phách bao quay tan toàn", true},
		"nothing":           {"Mời quý khách vào quầy", "", true},
		"one short word":    {"Vâng ạ", "Vâng", false},
	} {
		if differs(c.written, c.heard) != c.want {
			t.Error(name)
		}
	}
}

func tone(seconds, hz float64) []int16 {
	out := make([]int16, int(seconds*rate))
	for i := range out {
		out[i] = int16(8000 * math.Sin(2*math.Pi*hz*float64(i)/rate))
	}
	return out
}

func TestBabbles(t *testing.T) {
	still := make([]int16, rate*4/10)
	said := func(parts ...float64) (out []int16) {
		for i, p := range parts {
			if i > 0 {
				out = append(out, still...)
			}
			out = append(out, tone(p, 200)...)
		}
		return append(out, still...)
	}
	for name, c := range map[string]struct {
		text  string
		sound []int16
		want  bool
	}{
		"right":                  {"Vui lòng gửi hóa đơn trước thứ Sáu.", said(3), false},
		"a syllable more":        {"Vui lòng gửi hóa đơn trước thứ Sáu.", said(3, 0.4), true},
		"a pause at a comma":     {"Em gửi báo cáo rồi, anh ạ.", said(1.2, 0.3), false},
		"a comma and a syllable": {"Em gửi báo cáo rồi, anh ạ.", said(1.2, 0.3, 0.4), true},
		"no pause at the comma":  {"Vâng, em gửi hóa đơn trước thứ Sáu.", said(3, 0.4), true},
		"nothing":                {"Vâng ạ.", nil, false},
	} {
		if babbles(c.text, c.sound) != c.want {
			t.Error(name)
		}
	}
}

func TestStretch(t *testing.T) {
	in := tone(2, 200)
	for _, speed := range Speeds {
		out := stretch(in, speed)
		if got := float64(len(in)) / float64(len(out)); math.Abs(got-speed) > 0.03 {
			t.Errorf("speed %v gave %v", speed, got)
		}
		ups := 0
		for i := 1; i < len(out); i++ {
			if out[i-1] < 0 && out[i] >= 0 {
				ups++
			}
		}
		if hz := float64(ups) / float64(len(out)) * rate; math.Abs(hz-200) > 6 {
			t.Errorf("speed %v changed the pitch to %v", speed, hz)
		}
	}
}

// reader says a tone. Sentences with "hỏng" fail.
type reader struct {
	mu     sync.Mutex
	said   []string
	wait   chan struct{} // when there, every sentence waits for it
	closed int
}

func (r *reader) Say(ctx context.Context, text, voice, to string) error {
	if r.wait != nil {
		select {
		case <-r.wait:
		case <-ctx.Done():
			return context.Cause(ctx)
		}
	}
	r.mu.Lock()
	r.said = append(r.said, voice+": "+text)
	r.mu.Unlock()
	if strings.Contains(text, "hỏng") {
		return errLine
	}
	b, err := wavOf(tone(1, 200))
	return errors.Join(err, os.WriteFile(to, b, 0o600))
}

func (r *reader) Close() { r.closed++ }

type hearer struct{ says string }

func (h hearer) Hear(context.Context, []byte, speech.Options) (speech.Heard, error) {
	return speech.Heard{Segments: []speech.Segment{{Text: h.says}}}, nil
}

func newDesk(t *testing.T, r *reader, says string) *Desk {
	t.Helper()
	store, err := storage.Open(t.Context(), t.TempDir())
	must(t, err)
	d, err := NewDesk(t.Context(), Options{
		Store: store, Emit: func(string, any) {}, FFmpeg: func() string { return "" },
		Open: func(context.Context) (Engine, error) { return r, nil },
		Listen: func(ctx context.Context, use func(context.Context, transcribe.Hearer) error) error {
			if says == "" {
				return llm.ErrNoModel
			}
			return use(ctx, hearer{says})
		},
	})
	must(t, err)
	t.Cleanup(func() { d.Close(); _ = store.Close() })
	return d
}

func until(t *testing.T, d *Desk, state string) *Reading {
	t.Helper()
	for range 400 {
		r, err := d.Current(t.Context())
		must(t, err)
		if r != nil && r.State == state && (state == "running" || !d.Busy()) {
			return r
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("never", state)
	return nil
}

func sounds(t *testing.T, d *Desk) int {
	t.Helper()
	list, err := os.ReadDir(filepath.Join(d.o.Store.Dir, "speak"))
	must(t, err)
	return len(list)
}

func TestReading(t *testing.T) {
	p := &reader{}
	d := newDesk(t, p, "Xin chào các bạn")
	ctx := t.Context()
	good := Order{Text: "Xin chào các bạn. Câu này hỏng.\nMột đoạn khác hẳn ở đây.", Voice: "Hải Đăng", Speed: 1, Gap: 700}
	for name, o := range map[string]Order{"no words": {Text: " … ", Voice: good.Voice, Speed: 1}, "no voice": {Text: "a", Voice: "Ai", Speed: 1}, "no speed": {Text: "a", Voice: good.Voice, Speed: 3}} {
		if err := d.Start(ctx, o); !errors.Is(err, ErrText) && !errors.Is(err, ErrChoice) {
			t.Error(name, err)
		}
	}
	must(t, d.Start(ctx, good))
	r := until(t, d, "done")
	l := r.Lines
	if len(l) != 3 || l[0].State != "heard" || l[0].Doubt || l[1].State != "failed" || !l[2].Doubt || l[0].MS != 1000 || l[1].Pause != breath || l[2].Pause != 700 || r.Title != "Xin chào các bạn" {
		t.Fatalf("%+v", r)
	}
	must(t, d.Redo(ctx, 1, "Câu này tốt."))
	r = until(t, d, "done")
	if r.Lines[1].State != "heard" || r.Lines[1].Say != "Câu này tốt." || r.Lines[1].Take != 1 || p.said[len(p.said)-1] != "Hải Đăng: Câu này tốt." {
		t.Fatalf("%+v %q", r.Lines[1], p.said)
	}
	must(t, d.Pace(ctx, 1.2, 0))
	b, err := d.Sound(ctx, 0)
	must(t, err)
	if fast, err := samples(b); err != nil || math.Abs(float64(lengthOf(len(fast)))-833) > 25 {
		t.Error("not faster:", lengthOf(len(fast)), err)
	}
	must(t, d.Pace(ctx, 1, 700))

	var file bytes.Buffer
	name := ""
	must(t, d.Export(ctx, "wav", func(n string, from io.Reader) error { name = n; _, err := io.Copy(&file, from); return err }))
	b = file.Bytes()
	at := bytes.Index(b, []byte("data"))
	if size := int(binary.LittleEndian.Uint32(b[at+4:])); name != "Xin chào các bạn.wav" || size != len(b)-at-8 || lengthOf(size/2) != 3000+breath+700 || !bytes.Contains(b, []byte(noteAI)) {
		t.Errorf("%q has %d ms", name, lengthOf(size/2))
	}
	if err := d.Export(ctx, "m4a", nil); !errors.Is(err, media.ErrNoDecoder) {
		t.Error(err)
	}
	if r := until(t, d, "done"); !r.Saved {
		t.Error("not noted as saved")
	}
	must(t, d.Voice(ctx, "Mai Anh"))
	if r := until(t, d, "done"); r.Saved || p.said[len(p.said)-2] != "Mai Anh: Câu này tốt." || sounds(t, d) != 3 {
		t.Errorf("%q, %d files", p.said, sounds(t, d))
	}
	must(t, d.Clear(ctx))
	if r, err := d.Current(ctx); r != nil || err != nil || sounds(t, d) != 0 {
		t.Error("something stayed", err)
	}
}

func TestStop(t *testing.T) {
	p := &reader{wait: make(chan struct{})}
	d := newDesk(t, p, "")
	ctx := t.Context()
	must(t, d.Start(ctx, Order{Text: "Một câu. Hai câu.", Voice: "Hải Đăng", Speed: 1}))
	p.wait <- struct{}{}
	for range 400 {
		if r := until(t, d, "running"); r.Lines[0].State == "read" {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if err := d.Redo(ctx, 0, ""); !errors.Is(err, ErrState) {
		t.Error("read again while in work:", err)
	}
	d.Stop()
	if r := until(t, d, "stopped"); r.Lines[0].State != "read" || r.Lines[1].State != "waiting" || p.closed != 1 {
		t.Fatalf("%+v", r)
	}
	close(p.wait)
	must(t, d.Go(ctx))
	if r := until(t, d, "done"); r.Lines[1].State != "read" || len(p.said) != 2 {
		t.Fatalf("%+v %q", r, p.said)
	}
}

// TestEngine talks to a small program in place of the real one.
func TestEngine(t *testing.T) {
	name := "python3"
	if runtime.GOOS == "windows" { // where python3 may only be a link to the shop
		name = "python"
	}
	python, err := exec.LookPath(name)
	if err != nil {
		t.Skip("no Python")
	}
	real := program
	defer func() { program = real }()
	program = "import json,sys\nprint('{\"ready\":true}',flush=True)\nfor l in sys.stdin:\n a=json.loads(l)\n if a['text']=='die': break\n open(a['out'],'w').write(a['voice'])\n print(json.dumps({'ok':a['text']!='bad'}),flush=True)"
	e, err := Open(t.Context(), python, "x")
	must(t, err)
	defer e.Close()
	to := filepath.Join(t.TempDir(), "a")
	must(t, e.Say(t.Context(), "a", "Hải Đăng", to))
	if b, _ := os.ReadFile(to); string(b) != "Hải Đăng" {
		t.Errorf("%q", b)
	}
	if err := e.Say(t.Context(), "bad", "", to); !errors.Is(err, errLine) {
		t.Error(err)
	}
	if err := e.Say(t.Context(), "die", "", to); !errors.Is(err, ErrEngine) {
		t.Error(err)
	}
	if _, err := Open(t.Context(), filepath.Join(t.TempDir(), "none"), "x"); !errors.Is(err, ErrEngine) {
		t.Error(err)
	}
}
