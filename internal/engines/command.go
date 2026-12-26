package engines

import (
	"bytes"
	"net/netip"
	"os"
	"runtime"
	"strconv"
	"strings"
	"sync"
)

// pictureTokens is the finest look Gemma 4 has. With less it reads names on an invoice wrongly. Models with one fixed size ignore it.
const pictureTokens = "1120"

// pictureBatch holds one whole picture: Gemma cannot read it in parts and the engine's own 512 refuses it.
// It is above pictureTokens because the sides are rounded up; a strip of 30 to 1 took 1302.
const pictureBatch = "1536"

// arguments follow the llama-server documentation of the pinned version.
func arguments(l Launch, s step, addr netip.AddrPort) []string {
	layers, device := strconv.Itoa(s.layers), l.Device
	switch s.layers {
	case AllLayers:
		layers = "all"
	case 0:
		device = "none" // without it the graphics device still does part of the work
	}
	a := []string{
		"--model", l.File,
		"--host", addr.Addr().String(), "--port", strconv.Itoa(int(addr.Port())),
		"--ctx-size", strconv.Itoa(s.window),
		"--parallel", "1", // the window is shared between slots
		"--no-context-shift", // a full window must stop the answer, never drop its beginning
		"--n-gpu-layers", layers,
		"--fit", "off", // the engine would move layers to the processor without a word
		"--cache-ram", "0", // the default may take 8 GiB that nobody counted
		"--reasoning-format", "deepseek", // thinking arrives apart from the text
		"--no-chat-input-special", // text of a document must not end its message and begin another
		"--cors-origins", "localhost",
		"--no-ui", "--no-slots", "--offline",
		"--log-verbosity", "1", "--log-colors", "off", // errors only
	}
	if device != "" {
		a = append(a, "--device", device)
	}
	if s.experts > 0 && s.layers != 0 {
		a = append(a, "--n-cpu-moe", strconv.Itoa(s.experts))
	}
	if runtime.GOOS == "windows" && s.layers != 0 {
		// Windows keeps a mapped file in the main memory after it was copied to the card: 14 GB for Gemma 4 26B, against 1.4 GB without.
		a = append(a, "--load-mode", "none")
	}
	if l.Table != "" {
		// The option takes a list with commas, so a path is quoted. Without the second one, some devices would hold the whole table in memory.
		a = append(a, "--shard", `"`+strings.ReplaceAll(l.Table, `"`, `""`)+`"`, "--lazy-mode", "on")
	}
	if l.Reader {
		return append(append(a, "--mmproj", l.Vision, "--special"), tag...) // without the last one the places are left out
	}
	if l.Vision != "" {
		a = append(a, "--mmproj", l.Vision, "--image-min-tokens", pictureTokens, "--image-max-tokens", pictureTokens, "--ubatch-size", pictureBatch)
		if l.VisionOnCPU || s.layers == 0 {
			a = append(a, "--no-mmproj-offload")
		}
	}
	return append(a, tag...)
}

// environment passes the secrets, which other people on the machine could read from a command line.
// Settings for the engine or the loader that happen to be set on this machine are dropped: they could open the engine to the network.
func environment(key, name string) []string {
	return append(without("LLAMA_", "GGML_", "MTMD_", "HF_", "DYLD_", "LD_"), "LLAMA_API_KEY="+key, "LLAMA_ARG_ALIAS="+name)
}

// without returns the environment of the app less the variables that begin so.
func without(prefixes ...string) []string {
	var out []string
	for _, v := range os.Environ() {
		if !startsWithAny(strings.ToUpper(v), prefixes...) {
			out = append(out, v)
		}
	}
	return out
}

func startsWithAny(s string, prefixes ...string) bool {
	for _, p := range prefixes {
		if strings.HasPrefix(s, p) {
			return true
		}
	}
	return false
}

// output reads what the engine prints and keeps only a code, so that no text of the person can stay in memory or reach a log.
type output struct {
	mu   sync.Mutex
	line []byte
	code string
}

const maxOutputLine = 1024

// signs are parts of messages in the pinned version, in lower case.
var signs = []struct{ text, code string }{
	{"couldn't bind http server socket", whyPort},
	{"failed to allocate", whyMemory},
	{"cudamalloc failed", whyMemory},
	{"vm_allocate failed", whyMemory},
	{"out of memory", whyMemory},
	{"outofmemory", whyMemory},
	{"outofdevicememory", whyMemory},
	{"outofhostmemory", whyMemory},
	{"insufficient memory", whyMemory},
}

func (o *output) Write(p []byte) (int, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	for _, b := range p {
		if b == '\n' {
			o.look()
		} else if len(o.line) < maxOutputLine {
			o.line = append(o.line, b)
		}
	}
	return len(p), nil
}

func (o *output) look() {
	low := bytes.ToLower(o.line)
	for _, s := range signs {
		if o.code == "" && bytes.Contains(low, []byte(s.text)) {
			o.code = s.code
		}
	}
	clear(o.line)
	o.line = o.line[:0]
}

func (o *output) why() string {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.look()
	if o.code == "" {
		return whyExit
	}
	return o.code
}
