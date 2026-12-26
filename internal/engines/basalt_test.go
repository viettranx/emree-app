package engines

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/netip"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"localai/internal/llm"
)

func TestTheUsualEngineTakesOverWhenBasaltDoesNotStart(t *testing.T) {
	b := newBench(t, "plain", "plain")
	usual := b.launch[llm.Chat]
	fast := fakeLaunch(filepath.Join(b.dir, "fast"))
	fast.Basalt = true
	b.launch[llm.Chat] = fast
	b.cfg.Resolve = func(context.Context, llm.Role) (Launch, error) {
		b.mu.Lock()
		defer b.mu.Unlock()
		if slices.ContainsFunc(b.states, func(s State) bool { return s.Model == "fast" && s.Phase == Failed }) {
			return usual, nil
		}
		return fast, nil
	}
	m, release, err := b.Use(t.Context(), llm.Chat)
	if err != nil || m.ID() != "plain" {
		t.Fatal(m, err)
	}
	defer release()
	for _, s := range b.states {
		if s.Model == "fast" && s.CPUOnly {
			t.Error("Basalt was tried without the card")
		}
	}
}

func TestSecretsStayOffTheCommandLineOfBasalt(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Basalt only exists for Linux, and the paths are written for it")
	}
	t.Setenv("PYTHONPATH", "/evil")
	t.Setenv("BASALT_X", "1")
	args := strings.Join(basaltArguments(Launch{File: "/m", Vision: "/m", Device: "CUDA1"}, step{8192, AllLayers, 0}, netip.MustParseAddrPort("127.0.0.1:9"), "name"), " ")
	env := strings.Join(basaltEnvironment("/x/bin/basalt", "secret"), "\n")
	if strings.Contains(args, "secret") || !strings.Contains(args, "--gpu 1") || !strings.Contains(args, "--mmap-experts") || !strings.Contains(args, "--host 127.0.0.1") {
		t.Error(args)
	}
	if strings.Contains(env, "/evil") || strings.Contains(env, "BASALT_X") || !strings.Contains(env, "LD_LIBRARY_PATH=/x/lib") || strings.Count(env, "\nHOME=") > 1 {
		t.Error(env)
	}
}

func TestBasaltIsReadyOnlyWhenTheModelIsLoaded(t *testing.T) {
	for answer, want := range map[string]bool{`{"status":"ok","loaded":false}`: false, `{"status":"ok","loaded":true}`: true, `{"status":"ok"}`: true, `{"status":"loading"}`: false} {
		c := fakeServer(t, func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(answer)) })
		if c.healthy(t.Context()) != want {
			t.Error(answer)
		}
	}
}

func TestDoctor(t *testing.T) {
	say := func(card string) string {
		return `warning
{"checks":[{"id":"driver","status":"ok"},{"id":"gpu","status":"` + card + `"},{"id":"cublas","status":"ok"},{"id":"python","status":"ok"},{"id":"port","status":"fail"}]}`
	}
	if err := readDoctor([]byte(say("ok"))); err != nil {
		t.Error(err)
	}
	for _, bad := range []string{say("fail"), "", `{"checks":[]}`, "{"} {
		if err := readDoctor([]byte(bad)); !errors.Is(err, ErrUnfit) {
			t.Error(bad, err)
		}
	}
}

func TestBasaltSpeaksAlmostTheSame(t *testing.T) {
	c := fakeServer(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/apply-template":
			_, _ = w.Write([]byte(`{"prompt":"a b c"}`))
		case "/tokenize":
			var q struct{ Content string }
			_ = json.NewDecoder(r.Body).Decode(&q)
			fmt.Fprintf(w, `{"tokens":[%d,2,3]}`, len(q.Content))
		case pathGenerate:
			for _, s := range []string{`{"choices":[{"delta":{"content":"xin "}}]}`, `{"choices":[{"delta":{"content":"chào"}}]}`, `{"choices":[{"finish_reason":"stop","delta":{}}]}`, `{"choices":[],"usage":{"prompt_tokens":3,"completion_tokens":21}}`, `[DONE]`} {
				fmt.Fprintf(w, "data: %s\n\n", s)
				w.(http.Flusher).Flush()
				time.Sleep(5 * time.Millisecond)
			}
		}
	})
	c.basalt, c.picture = true, basaltPicture("qwen4-35b-a3b-basalt")
	q := say("a")
	q.Messages[0].Pictures = [][]byte{{1}}
	if n, err := c.count(t.Context(), q); err != nil || n != 3+2500 {
		t.Error(n, err)
	}
	var told timings
	a, err := c.generate(t.Context(), q, time.Minute, nil, func(x timings) { told = x })
	if err != nil || a.Text != "xin chào" || a.Speed <= 0 || told.WriteTokens != 21 {
		t.Errorf("%+v %+v %v", a, told, err)
	}
	long := fakeServer(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":{"type":"invalid_request_error","message":"request exceeds the context window: prompt (9 tokens)"}}`))
	})
	if _, err := long.generate(t.Context(), q, time.Minute, nil, nil); !errors.Is(err, llm.ErrTooLong) {
		t.Error(err)
	}
}
