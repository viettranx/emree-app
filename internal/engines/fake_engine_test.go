package engines

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"localai/internal/llm"
)

// The test binary plays three parts besides the tests: the supervisor, the engine, and an app that gets killed.
func TestMain(m *testing.M) {
	Supervise()
	if slices.Contains(os.Args, "--list-devices") {
		fmt.Println("Available devices:\n  CUDA0: NVIDIA GeForce RTX 4090 (24563 MiB, 22994 MiB free)")
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "serve" { // Basalt that cannot start
		os.Exit(1)
	}
	if len(os.Args) > 1 && os.Args[1] == "--model" {
		time.AfterFunc(30*time.Second, func() { os.Exit(9) }) // whatever a test does wrong, nothing stays behind
		fakeEngine()
		return
	}
	if file := os.Getenv("ENGINES_TEST_APP"); file != "" {
		time.AfterFunc(30*time.Second, func() { os.Exit(9) })
		mg := New(Config{Resolve: func(context.Context, llm.Role) (Launch, error) { return fakeLaunch(file), nil }, Log: openLog(filepath.Dir(file))})
		if _, _, err := mg.Use(context.Background(), llm.Chat); err != nil {
			os.Exit(1)
		}
		fmt.Println("ready")
		select {}
	}
	os.Exit(m.Run())
}

func arg(name string) string {
	if i := slices.Index(os.Args, name); i >= 0 {
		return os.Args[i+1]
	}
	return ""
}

// start is what one fake engine wrote about itself.
type start struct {
	Addr       string
	Supervisor int
	Args       []string
	Leaked     bool // a setting of the machine reached the engine
}

func starts(t *testing.T, file string) []start {
	t.Helper()
	b, _ := os.ReadFile(file + ".starts")
	var out []start
	for line := range strings.Lines(string(b)) {
		var s start
		if json.Unmarshal([]byte(line), &s) != nil {
			t.Fatal("bad record", line)
		}
		out = append(out, s)
	}
	return out
}

func fakeEngine() {
	file, window := arg("--model"), arg("--ctx-size")
	mode, _, _ := strings.Cut(filepath.Base(file), "-")
	addr := arg("--host") + ":" + arg("--port")
	line, _ := json.Marshal(start{addr, os.Getppid(), os.Args[1:], os.Getenv("LLAMA_ARG_HOST") != ""})
	f, _ := os.OpenFile(file+".starts", os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	_, _ = f.Write(append(line, '\n'))
	_ = f.Close()

	n, _ := strconv.Atoi(window)
	loaded := time.Now()
	switch {
	case mode == "memory" && n > 8192:
		fmt.Fprintln(os.Stderr, "ggml_gallocr_reserve_n_impl: failed to allocate Fake0 buffer of size 1")
		os.Exit(1)
	case mode == "driver" && arg("--device") != "none", mode == "never":
		os.Exit(1)
	case mode == "slow":
		loaded = loaded.Add(400 * time.Millisecond)
	case mode == "small":
		n = 4096
	}

	words := func(q question) int {
		c := 0
		for _, m := range q.Messages {
			c += len(strings.Fields(fmt.Sprint(m.Content)))
		}
		return c
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /props", func(w http.ResponseWriter, _ *http.Request) {
		name := os.Getenv("LLAMA_ARG_ALIAS")
		if mode == "stranger" {
			name = "gpt"
		}
		fmt.Fprintf(w, `{"model_alias":%q,"default_generation_settings":{"n_ctx":%d}}`, name, n)
	})
	mux.HandleFunc("POST "+pathCount, func(w http.ResponseWriter, r *http.Request) {
		var q question
		_ = json.NewDecoder(r.Body).Decode(&q)
		fmt.Fprintf(w, `{"input_tokens":%d}`, words(q))
	})
	mux.HandleFunc("POST "+pathGenerate, func(w http.ResponseWriter, r *http.Request) {
		var q question
		_ = json.NewDecoder(r.Body).Decode(&q)
		say := func(s string) {
			fmt.Fprintf(w, "data: %s\n\n", s)
			w.(http.Flusher).Flush()
		}
		text := func(s string) { say(fmt.Sprintf(`{"choices":[{"finish_reason":null,"delta":{"content":%q}}]}`, s)) }
		say(`{"choices":[{"finish_reason":null,"delta":{"role":"assistant","content":null}}],"prompt_progress":{"total":1}}`)
		switch q.Messages[len(q.Messages)-1].Content {
		case "crash":
			text("half")
			fmt.Fprintln(os.Stderr, "srv error: SECRET-PROMPT")
			os.Exit(2)
		case "garbage":
			say(`{"choices":"SECRET-PROMPT`)
		case "tool":
			if len(q.Tools) != 1 || q.Tools[0].Function.Name != "look" || q.Parallel == nil || *q.Parallel || q.Choice != "none" ||
				q.Messages[0].Calls[0].Function.Args != "{}" || q.Messages[1].CallID != "a" {
				os.Exit(2)
			}
			say(`{"choices":[{"finish_reason":null,"delta":{"tool_calls":[{"index":0,"id":"b","type":"function","function":{"name":"look","arguments":"{\"path\""}}]}}]}`)
			say(`{"choices":[{"finish_reason":null,"delta":{"tool_calls":[{"index":0,"function":{"arguments":":1}"}}]}}]}`)
			say(`{"choices":[{"finish_reason":"tool_calls","delta":{}}]}`)
			say("[DONE]")
		case "cut":
			text("half")
		case "refuse":
			say(`{"error":{"code":400,"message":"SECRET-PROMPT","type":"exceed_context_size_error"}}`)
		case "forever":
			for r.Context().Err() == nil {
				text("on ")
				time.Sleep(5 * time.Millisecond)
			}
			_ = os.WriteFile(file+".cancelled", nil, 0o600)
		case "stuck":
			for r.Context().Err() == nil {
				fmt.Fprint(w, ":\n\n")
				w.(http.Flusher).Flush()
				time.Sleep(20 * time.Millisecond)
			}
		default:
			if q.Template["enable_thinking"] {
				say(`{"choices":[{"finish_reason":null,"delta":{"reasoning_content":"hm"}}]}`)
			}
			text("xin ")
			text("chào")
			say(`{"choices":[{"finish_reason":"stop","delta":{}}]}`)
			say(fmt.Sprintf(`{"choices":[],"usage":{"prompt_tokens":%d,"completion_tokens":2},"timings":{"prompt_n":%d,"prompt_per_second":800.5,"predicted_n":2,"predicted_per_second":40}}`, words(q), words(q)))
			say("[DONE]")
		}
	})
	_ = http.ListenAndServe(addr, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case time.Now().Before(loaded):
			w.WriteHeader(http.StatusServiceUnavailable)
		case r.URL.Path == "/health":
			fmt.Fprint(w, `{"status":"ok"}`)
		case r.Header.Get("Authorization") != "Bearer "+os.Getenv("LLAMA_API_KEY"):
			w.WriteHeader(http.StatusUnauthorized)
		default:
			mux.ServeHTTP(w, r)
		}
	}))
}
