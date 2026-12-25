package engines

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/coder/websocket"

	"localai/internal/llm"
)

// ComfyLaunch says where the engine for pictures is. It is a Python program and starts without its page being opened.
type ComfyLaunch struct {
	Python string // full path
	Home   string // the folder with main.py and models
	Work   string // the folder for what it reads and writes; pictures go into Work/input and come out in Work/output
}

// Ready says whether both places are known.
func (l ComfyLaunch) Ready() bool { return filepath.IsAbs(l.Python) && filepath.IsAbs(l.Home) }

// Stage is what the engine for pictures does now.
type Stage string

const (
	StageLoad   Stage = "load"
	StageRead   Stage = "read"
	StageDraw   Stage = "draw"
	StageFinish Stage = "finish"
)

// PictureStep is one report of the engine while it makes a picture. Preview is a small, blurred JPEG that comes after each step of StageDraw.
type PictureStep struct {
	Stage   Stage
	Step    int
	Of      int
	Preview []byte
}

const (
	comfyLoad    = 2 * time.Minute
	maxComfyRead = 8 << 20
	comfyJPEG    = 1 // the first number of a message that holds a preview
)

// Comfy is a running engine for pictures.
type Comfy struct {
	p    *process
	out  *output
	addr string
	http *http.Client
}

func comfyArguments(l ComfyLaunch, port uint16) []string {
	in := func(name string) string { return filepath.Join(l.Work, name) }
	a := []string{filepath.Join(l.Home, "main.py"),
		"--listen", "127.0.0.1", "--port", fmt.Sprint(port),
		"--input-directory", in("input"), "--output-directory", in("output"), "--temp-directory", in("temp"), "--user-directory", in("user"),
		"--front-end-root", in("page"), // empty: its own page is not installed
		"--database-url", "sqlite:///" + filepath.ToSlash(in("comfy.db")),
		"--preview-method", "auto", "--disable-metadata", "--disable-auto-launch", "--disable-all-custom-nodes", "--offline"}
	if runtime.GOOS != "windows" { // Triton, which Sage Attention needs, has no package for Windows: PyTorch does the work there
		a = append(a, "--enable-triton-backend", "--use-sage-attention")
	}
	return a
}

func comfyEnvironment() []string {
	return append(without("PYTHON", "VIRTUAL_ENV", "COMFY", "HF_", "LD_", "DYLD_"),
		"PYTHONNOUSERSITE=1", "PYTHONUTF8=1", "HF_HUB_OFFLINE=1", "COMFYUI_DISABLE_PRODUCT_TIPS=1")
}

// OpenComfy starts the engine and waits until it answers. Its models are loaded with the first picture.
func OpenComfy(ctx context.Context, l ComfyLaunch) (*Comfy, error) {
	if !l.Ready() || !filepath.IsAbs(l.Work) {
		return nil, llm.ErrNoEngine
	}
	addr, err := freePort()
	if err != nil {
		return nil, failed(whyPort)
	}
	c := &Comfy{out: &output{}, addr: addr.String(), http: &http.Client{Transport: &http.Transport{Proxy: nil}}}
	if c.p, err = startProcess(l.Python, comfyArguments(l, addr.Port()), comfyEnvironment(), c.out); err != nil {
		return nil, failed(whyMissing)
	}
	wait, cancel := context.WithTimeout(ctx, comfyLoad)
	defer cancel()
	for !c.answers(wait) {
		select {
		case <-c.p.done:
			return nil, c.gone()
		case <-wait.Done():
			c.Close()
			if ctx.Err() != nil {
				return nil, context.Cause(ctx)
			}
			return nil, failed(whyTimeout)
		case <-time.After(200 * time.Millisecond):
		}
	}
	return c, nil
}

// Close ends the engine and frees its memory.
func (c *Comfy) Close() { c.p.stop() }

func (c *Comfy) answers(ctx context.Context) bool {
	r, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+c.addr+"/system_stats", nil)
	if err != nil {
		return false
	}
	a, err := c.http.Do(r)
	if err != nil {
		return false
	}
	_ = a.Body.Close()
	return a.StatusCode == http.StatusOK
}

// gone explains why a process that ended did so.
func (c *Comfy) gone() error {
	why := c.p.why(c.out)
	if why == whyMemory {
		return llm.ErrNoMemory
	}
	return failed(why)
}

// lost explains a broken connection, which often is the first sign of a crash.
func (c *Comfy) lost(ctx context.Context) error {
	if ctx.Err() != nil {
		return context.Cause(ctx)
	}
	select {
	case <-c.p.done:
		return c.gone()
	case <-time.After(500 * time.Millisecond):
		return failed(whyAnswer)
	}
}

// Run makes one picture or clip. graph is in the API format of ComfyUI. tell gets every step in order and must be quick.
// After ctx has ended, the engine may still be busy, so the caller closes it.
func (c *Comfy) Run(ctx context.Context, graph map[string]any, tell func(PictureStep)) error {
	id := random(16)
	ws, _, err := websocket.Dial(ctx, "ws://"+c.addr+"/ws?clientId="+id, &websocket.DialOptions{HTTPClient: c.http})
	if err != nil {
		return c.lost(ctx)
	}
	defer func() { _ = ws.CloseNow() }()
	ws.SetReadLimit(maxComfyRead)
	prompt, err := c.queue(ctx, id, graph)
	if err != nil {
		return err
	}
	now := PictureStep{Stage: StageLoad}
	for {
		kind, b, err := ws.Read(ctx)
		if err != nil {
			return c.lost(ctx)
		}
		if kind == websocket.MessageBinary {
			if len(b) > 8 && b[3] == comfyJPEG && bytes.HasPrefix(b[8:], []byte{0xff, 0xd8}) {
				now.Preview = b[8:]
				tell(now)
				now.Preview = nil
			}
			continue
		}
		done, err := follow(b, prompt, graph, &now, tell)
		if done || err != nil {
			return err
		}
	}
}

func (c *Comfy) queue(ctx context.Context, id string, graph map[string]any) (string, error) {
	body, err := json.Marshal(map[string]any{"prompt": graph, "client_id": id})
	if err != nil {
		return "", err
	}
	r, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://"+c.addr+"/prompt", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	r.Header.Set("Content-Type", "application/json")
	a, err := c.http.Do(r)
	if err != nil {
		return "", c.lost(ctx)
	}
	defer a.Body.Close()
	b, err := io.ReadAll(io.LimitReader(a.Body, maxComfyRead))
	if err != nil {
		return "", c.lost(ctx)
	}
	// A file name that is not in its lists means that a model is not there.
	if a.StatusCode != http.StatusOK && bytes.Contains(b, []byte("value_not_in_list")) {
		return "", llm.ErrNoModel
	}
	var got struct {
		ID string `json:"prompt_id"`
	}
	if a.StatusCode != http.StatusOK || json.Unmarshal(b, &got) != nil || got.ID == "" {
		return "", failed(whyAnswer)
	}
	return got.ID, nil
}

// follow reads one message. It is a function of its own so that it can be tested without the engine.
func follow(b []byte, prompt string, graph map[string]any, now *PictureStep, tell func(PictureStep)) (done bool, err error) {
	var m struct {
		Type string `json:"type"`
		Data struct {
			Prompt    string  `json:"prompt_id"`
			Node      *string `json:"node"`
			Value     int     `json:"value"`
			Max       int     `json:"max"`
			Exception string  `json:"exception_type"`
			Message   string  `json:"exception_message"`
		} `json:"data"`
	}
	if json.Unmarshal(b, &m) != nil || m.Data.Prompt != prompt {
		return false, nil
	}
	class := ""
	if m.Data.Node != nil {
		if node, ok := graph[*m.Data.Node].(map[string]any); ok {
			class, _ = node["class_type"].(string)
		}
	}
	switch m.Type {
	case "execution_success":
		return true, nil
	case "execution_error":
		if text := strings.ToLower(m.Data.Exception + m.Data.Message); strings.Contains(text, "outofmemory") || strings.Contains(text, "out of memory") {
			return true, llm.ErrNoMemory
		}
		return true, failed(whyAnswer)
	case "execution_interrupted":
		return true, context.Canceled
	case "executing":
		next := now.Stage
		switch class {
		case "MiniMaxH3ImageConditioning", "MiniMaxH3ImageToVideo", "CLIPTextEncode":
			next = StageRead
		case "VAEDecode":
			next = StageFinish
		}
		if next != now.Stage {
			*now = PictureStep{Stage: next}
			tell(*now)
		}
	case "progress":
		if (class == "KSampler" || class == "SamplerCustomAdvanced") && m.Data.Max > 0 {
			*now = PictureStep{Stage: StageDraw, Step: m.Data.Value, Of: m.Data.Max}
			tell(*now)
		}
	}
	return false, nil
}
