package speech

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

// The test program plays the engine's process. "real" is the true one; the others play a model.
func TestMain(m *testing.M) {
	if len(os.Args) == 3 && os.Args[1] == "worker" {
		if os.Args[2] == "real" {
			if RunChild(os.Stdin, os.Stdout) != nil {
				os.Exit(1)
			}
			return
		}
		play(os.Args[2])
		return
	}
	os.Exit(m.Run())
}

func play(how string) {
	in, out := bufio.NewReader(os.Stdin), json.NewEncoder(os.Stdout)
	for {
		line, err := readLine(in, maxHead)
		if err != nil {
			return
		}
		var q question
		_ = json.Unmarshal(line, &q)
		_, _ = io.CopyN(io.Discard, in, int64(q.Sound))
		switch {
		case q.Load != nil && how == "nogpu" && !q.Load.CPU:
			_ = out.Encode(reply{Error: CodeDevice})
		case q.Load != nil:
			_ = out.Encode(reply{Device: map[bool]string{true: "CPU", false: "Metal"}[q.Load.CPU]})
		case how == "crash":
			os.Exit(2)
		case how == "hang":
			time.Sleep(time.Minute)
		default:
			_ = out.Encode(reply{Heard: &Heard{Language: q.Options.Language, Segments: []Segment{{End: time.Duration(q.Sound/2) * time.Second / Rate, Text: "xin chào"}}}})
		}
	}
}

func start(t *testing.T, how string) (*Engine, error) {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, libraryName()), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	e, err := Open(t.Context(), Program{Path: os.Args[0], Args: []string{"worker", how}}, Launch{Library: dir, Model: filepath.Join(dir, "model.gguf")})
	if e != nil {
		t.Cleanup(e.Close)
	}
	return e, err
}

func code(err error) string {
	var e *Error
	if errors.As(err, &e) {
		return e.Code
	}
	return ""
}

func TestAnswers(t *testing.T) {
	e, err := start(t, "good")
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		h, err := e.Hear(t.Context(), make([]byte, 2*Rate*2), Options{Language: "vi"})
		if err != nil || len(h.Segments) != 1 || h.Segments[0].End != 2*time.Second || h.Language != "vi" {
			t.Fatal(h, err)
		}
	}
	if _, err := e.Hear(t.Context(), make([]byte, 3), Options{}); code(err) != CodeSound {
		t.Error("half a sample gave", err)
	}
	if _, err := e.Hear(t.Context(), make([]byte, maxSound+2), Options{}); code(err) != CodeSound {
		t.Error("too much sound gave", err)
	}
	e.Close()
	if _, err := e.Hear(t.Context(), nil, Options{}); !errors.Is(err, ErrClosed) {
		t.Error("a closed engine gave", err)
	}
}

func TestFallsBackToTheProcessor(t *testing.T) {
	e, err := start(t, "nogpu")
	if err != nil || e.Device != "cpu" {
		t.Fatal(e, err)
	}
}

func TestACrashIsOnlyAnError(t *testing.T) {
	e, err := start(t, "crash")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.Hear(t.Context(), make([]byte, 2), Options{}); code(err) != CodeCrashed {
		t.Error("got", err)
	}
	if _, err := e.Hear(t.Context(), nil, Options{}); !errors.Is(err, ErrClosed) {
		t.Error("afterwards", err)
	}
}

func TestStopping(t *testing.T) {
	e, err := start(t, "hang")
	if err != nil {
		t.Fatal(err)
	}
	ctx, stop := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer stop()
	begun := time.Now()
	if _, err := e.Hear(ctx, make([]byte, 2), Options{}); !errors.Is(err, context.DeadlineExceeded) || time.Since(begun) > 5*time.Second {
		t.Error(err, time.Since(begun))
	}
}

func TestMissing(t *testing.T) {
	dir := t.TempDir()
	if _, err := Open(t.Context(), Program{}, Launch{Library: dir, Model: filepath.Join(dir, "m")}); code(err) != CodeMissing {
		t.Error(err)
	}
	// A file with the right name that is no library.
	if _, err := start(t, "real"); code(err) != CodeMissing {
		t.Error(err)
	}
}

// TestRealEngine runs where a developer has the engine: LOCALAI_SPEECH_ENGINE is its folder. LOCALAI_SPEECH_MODEL may add a model and LOCALAI_SPEECH_SOUND plain samples.
func TestRealEngine(t *testing.T) {
	dir, model := os.Getenv("LOCALAI_SPEECH_ENGINE"), os.Getenv("LOCALAI_SPEECH_MODEL")
	if dir == "" {
		t.Skip("no engine")
	}
	p, err := For(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Args) > 0 {
		p.Args = []string{"worker", "real"}
	}
	bad := filepath.Join(t.TempDir(), "bad.gguf")
	_ = os.WriteFile(bad, []byte("GGUF nothing here"), 0o600)
	if _, err := Open(t.Context(), p, Launch{Library: dir, Model: bad}); code(err) != CodeModel {
		t.Error("a broken model gave", err)
	}
	if model == "" {
		return
	}
	e, err := Open(t.Context(), p, Launch{Library: dir, Model: model})
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	sound, err := os.ReadFile(os.Getenv("LOCALAI_SPEECH_SOUND"))
	if err != nil {
		t.Fatal(err)
	}
	begun := time.Now()
	h, err := e.Hear(t.Context(), sound[:min(len(sound), maxSound)], Options{Language: "vi", Words: []string{"kiểm kho"}})
	t.Logf("%s %v %+v %v", e.Device, time.Since(begun), h, err)
	if err != nil || len(h.Segments) == 0 {
		t.Error("nothing heard")
	}
}

func TestLinesOfTheSmallEngine(t *testing.T) {
	var words []tinyWord
	in := `[["Chào",0.1,0.3,0],["anh",0.4,0.6,0],[".",0.6,0.6,1],["Em",0.7,0.9,0],["nghe",1,1.2,0],["Rồi",3,3.2,0]]`
	if err := json.Unmarshal([]byte(in), &words); err != nil {
		t.Fatal(err)
	}
	want := []Segment{{100 * time.Millisecond, 600 * time.Millisecond, "Chào anh."}, {700 * time.Millisecond, 1200 * time.Millisecond, "Em nghe"}, {3 * time.Second, 3200 * time.Millisecond, "Rồi"}}
	if got := tinyLines(words); !slices.Equal(got, want) {
		t.Error(got)
	}
	var long []tinyWord
	for i := range 60 {
		long = append(long, tinyWord{text: "a", start: time.Duration(i) * time.Second / 2, end: time.Duration(i+1) * time.Second / 2})
	}
	if got := tinyLines(long); len(got) != 2 || got[0].End > lineLongest {
		t.Error("speech without a pause:", got)
	}
}

func TestOnlyAVeryQuietRecordingIsRaised(t *testing.T) {
	for in, want := range map[float32]float32{0: 0, 0.01: 0.6, 0.001: 0.2, 0.2: 0.2} {
		got := []float32{-in}
		if audible(got); got[0] < -want-0.001 || got[0] > -want+0.001 {
			t.Error(in, got)
		}
	}
}

// The true engine and model, when LOCALAI_SPEECH_ENGINE and LOCALAI_TINY_MODEL name them.
func TestSmallEngine(t *testing.T) {
	library, model := os.Getenv("LOCALAI_SPEECH_ENGINE"), os.Getenv("LOCALAI_TINY_MODEL")
	if library == "" || model == "" {
		t.Skip("no engine and model")
	}
	e, err := Open(t.Context(), Program{Path: os.Args[0], Args: []string{"worker", "real"}}, Launch{Library: library, Model: model})
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	silence := make([]byte, 2*Rate*2)
	if got, err := e.Hear(t.Context(), silence, Options{}); err != nil || len(got.Segments) > 0 {
		t.Error("silence:", got, err)
	}
	if _, err := e.Hear(t.Context(), silence, Options{Language: "ja"}); code(err) != CodeLanguage {
		t.Error("a language it does not know:", err)
	}
	if _, err := e.Hear(t.Context(), silence, Options{Language: "vi", Words: []string{"Emree"}}); err != nil {
		t.Error("after an error:", err)
	}
}

func TestWorkerBesideTheEngineGoesFirst(t *testing.T) {
	dir := t.TempDir()
	if p, err := For(dir); err != nil || len(p.Args) != 2 {
		t.Error("not the app itself:", p, err)
	}
	beside := filepath.Join(dir, worker)
	if err := os.WriteFile(beside, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if p, err := For(dir); err != nil || p.Path != beside || len(p.Args) != 0 {
		t.Error("the worker was not taken:", p, err)
	}
}
