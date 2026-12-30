package engines

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/netip"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"localai/internal/llm"
)

// Basalt is a second engine, for NVIDIA Blackwell cards only. The pinned version is in the catalogue. Its program starts a server in Python,
// which starts the engine itself; each ends when the one before it is gone.

const (
	basaltTooLong = "request exceeds the context window"
	doctorTime    = time.Minute
	keyOption     = "--api-key-file"
)

// ErrUnfit means that an engine which the app fetched says it cannot run on this machine.
var ErrUnfit = errors.New("the engine cannot run on this machine")

func basaltArguments(l Launch, s step, addr netip.AddrPort, name string) []string {
	a := []string{
		"serve", l.File,
		"--host", addr.Addr().String(), "--port", strconv.Itoa(int(addr.Port())),
		"--alias", name,
		keyOption, keyFile(name), // other people on the machine can read a command line
		"--health-loading", "503", // otherwise it calls itself ready before the model is loaded
		"--max-context", strconv.Itoa(s.window),
		"--max-running", "1",
		"--mmap-experts",      // otherwise it keeps up to 10 GiB of the model in RAM as well, more with a longer window; the model is only offered when it fits on the card
		"--image-remote-only", // pictures only from the request itself, never from a path in it
	}
	if l.Vision != "" {
		a = append(a, "--vision", "dynamic")
	}
	if n, ok := strings.CutPrefix(l.Device, "CUDA"); ok {
		a = append(a, "--gpu", n)
	}
	return a
}

// basaltEnvironment gives Basalt the libraries that came with it and a home of its own, so that what it writes goes when it is removed.
func basaltEnvironment(binary, key string) []string {
	top := filepath.Dir(filepath.Dir(binary))
	env := append(without("BASALT_", "PYTHON", "VIRTUAL_ENV", "DYLD_", "LD_", "HOME=", "USERPROFILE=", "XDG_", inputKey),
		"HOME="+filepath.Join(top, "home"), "USERPROFILE="+filepath.Join(top, "home"), "LD_LIBRARY_PATH="+filepath.Join(top, "lib"), "PYTHONNOUSERSITE=1")
	if key != "" {
		env = append(env, inputKey+"="+key)
	}
	return env
}

// CheckBasalt lets Basalt look at the card, the driver and its own parts. It gives ErrUnfit when one of them will not do.
func CheckBasalt(ctx context.Context, binary string) error {
	out := &head{}
	p, err := startProcess(binary, []string{"doctor", "--json"}, basaltEnvironment(binary, ""), out)
	if err != nil {
		return err
	}
	select {
	case <-p.done:
	case <-time.After(doctorTime):
		p.stop()
		return ErrUnfit
	case <-ctx.Done():
		p.stop()
		return ctx.Err()
	}
	return readDoctor(out.b)
}

func readDoctor(out []byte) error {
	var got struct {
		Checks []struct{ ID, Status string }
	}
	at := bytes.IndexByte(out, '{') // a warning may come before it
	if at < 0 || json.NewDecoder(bytes.NewReader(out[at:])).Decode(&got) != nil {
		return ErrUnfit
	}
	for _, need := range []string{"driver", "gpu", "cublas", "python"} { // the others are about its usual port and settings
		if !slices.ContainsFunc(got.Checks, func(c struct{ ID, Status string }) bool { return c.ID == need && c.Status != "fail" }) {
			return ErrUnfit
		}
	}
	return nil
}

// basaltPicture is the most tokens one picture takes. Gemma has a limit of its own. Qwen reads squares of 32 dots at full size, and the app gives pictures of at most 1600 by 1600.
func basaltPicture(model string) int {
	if strings.HasPrefix(model, "qwen") {
		return 50 * 50
	}
	return 280
}

// countBasalt counts the text of the prompt exactly and takes the most for each picture.
func (c *client) countBasalt(ctx context.Context, r llm.Request) (int, error) {
	var prompt struct {
		Text *string `json:"prompt"`
	}
	if err := c.call(ctx, http.MethodPost, "/apply-template", ask(r), &prompt); err != nil {
		return 0, err
	}
	if prompt.Text == nil {
		return 0, failed(whyAnswer)
	}
	var got struct {
		Tokens []json.RawMessage `json:"tokens"`
	}
	if err := c.call(ctx, http.MethodPost, "/tokenize", map[string]any{"content": *prompt.Text, "add_special": false, "parse_special": true}, &got); err != nil {
		return 0, err
	}
	n := len(got.Tokens)
	if n == 0 {
		return 0, failed(whyAnswer)
	}
	for _, m := range r.Messages {
		n += len(m.Pictures) * c.picture
	}
	return n, nil
}
