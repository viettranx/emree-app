package engines

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"time"

	"localai/internal/llm"
)

const (
	callTime     = time.Minute
	maxSmall     = 4 << 20 // the properties hold the chat template of the model
	maxLine      = 1 << 20
	maxPerToken  = 4 << 10 // one token is sent as one small JSON object
	maxOverhead  = 8 << 20 // progress lines and pings
	maxCalls     = 16      // in one answer
	typeTooLong  = "exceed_context_size_error"
	pathCount    = "/v1/chat/completions/input_tokens"
	pathGenerate = "/v1/chat/completions"
)

var (
	errAddress = errors.New("engines are only reached on this machine")
	errBroken  = failed("broken") // the connection ended early
	errSilent  = failed(whySilent)
)

// client talks to one engine. Everything the engine says is untrusted.
type client struct {
	base string
	key  string
	http *http.Client
	// basalt is set for the engine of that name. It speaks almost the same language.
	basalt bool
	// picture is the most tokens that Basalt lets one picture take.
	picture int
}

func newClient(addr netip.AddrPort, key string) (*client, error) {
	if !addr.Addr().IsLoopback() {
		return nil, errAddress
	}
	return &client{base: "http://" + addr.String(), key: key, http: &http.Client{
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		Transport: &http.Transport{
			Proxy:                  nil, // prompts must not pass through a proxy of the system
			DialContext:            dialLoopback,
			MaxResponseHeaderBytes: 64 << 10,
			MaxIdleConns:           2,
			IdleConnTimeout:        time.Minute,
		},
	}}, nil
}

// dialLoopback is the last guard: names and outside addresses are refused, whatever the request says.
func dialLoopback(ctx context.Context, network, address string) (net.Conn, error) {
	a, err := netip.ParseAddrPort(address)
	if err != nil || !a.Addr().IsLoopback() {
		return nil, errAddress
	}
	return (&net.Dialer{Timeout: 5 * time.Second}).DialContext(ctx, network, address)
}

func (c *client) send(ctx context.Context, method, path string, body any) (*http.Response, error) {
	var data []byte
	if body != nil {
		var err error
		if data, err = json.Marshal(body); err != nil {
			return nil, errors.New("the request cannot be written as JSON") // the original text may quote the prompt
		}
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, bytes.NewReader(data))
	if err != nil {
		return nil, errAddress
	}
	req.Header.Set("Authorization", "Bearer "+c.key)
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		if errors.Is(err, errAddress) {
			return nil, errAddress
		}
		return nil, errBroken
	}
	if resp.StatusCode != http.StatusOK {
		defer resp.Body.Close()
		return nil, refusal(resp)
	}
	return resp, nil
}

// refusal maps an error answer. The engine's own text is dropped, because it may quote the prompt.
func refusal(resp *http.Response) error {
	var e struct {
		Error engineError `json:"error"`
	}
	_ = json.NewDecoder(io.LimitReader(resp.Body, maxLine)).Decode(&e)
	if resp.StatusCode == http.StatusUnauthorized {
		return failed("wrong_key")
	}
	return e.Error.asError()
}

type engineError struct {
	Type    string `json:"type"`
	Message string `json:"message"` // may quote the prompt, so it is only looked at
}

func (e engineError) asError() error {
	if e.Type == typeTooLong || strings.HasPrefix(e.Message, basaltTooLong) {
		return llm.ErrTooLong
	}
	return failed("refused")
}

// call sends a request with a short answer.
func (c *client) call(ctx context.Context, method, path string, body, out any) error {
	ctx, cancel := context.WithTimeout(ctx, callTime)
	defer cancel()
	resp, err := c.send(ctx, method, path, body)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxSmall+1))
	if err != nil {
		return errBroken
	}
	if len(data) > maxSmall || json.Unmarshal(data, out) != nil {
		return failed(whyAnswer)
	}
	return nil
}

func (c *client) healthy(ctx context.Context) bool {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	var h struct {
		Status string `json:"status"`
		Loaded *bool  `json:"loaded"` // only Basalt says this: for a moment before it begins to load, its status is ok too
	}
	return c.call(ctx, http.MethodGet, "/health", nil, &h) == nil && h.Status == "ok" && (h.Loaded == nil || *h.Loaded)
}

type props struct {
	Name     string `json:"model_alias"`
	Settings struct {
		Window int `json:"n_ctx"`
	} `json:"default_generation_settings"`
}

func (c *client) props(ctx context.Context) (p props, err error) {
	return p, c.call(ctx, http.MethodGet, "/props", nil, &p)
}

type format struct {
	Type   string `json:"type"`
	Schema struct {
		Name   string          `json:"name"`
		Schema json.RawMessage `json:"schema"`
	} `json:"json_schema"`
}

// question is the body of a chat request. Counting sends the same one, because thinking and the schema can change the prompt.
type question struct {
	Messages    []turn          `json:"messages"`
	MaxTokens   int             `json:"max_tokens,omitempty"`
	Temperature float64         `json:"temperature"`
	Template    map[string]bool `json:"chat_template_kwargs"`
	Format      *format         `json:"response_format,omitempty"`
	Stream      bool            `json:"stream,omitempty"`
	Options     map[string]bool `json:"stream_options,omitempty"`
	Progress    bool            `json:"return_progress,omitempty"`
	Tools       []tool          `json:"tools,omitempty"`
	Choice      string          `json:"tool_choice,omitempty"`
	Parallel    *bool           `json:"parallel_tool_calls,omitempty"`
}

type tool struct {
	Type     string `json:"type"`
	Function struct {
		Name        string          `json:"name"`
		Description string          `json:"description"`
		Parameters  json.RawMessage `json:"parameters"`
	} `json:"function"`
}

type toolCall struct {
	Index    int    `json:"index"`
	ID       string `json:"id"`
	Type     string `json:"type"`
	Function struct {
		Name string `json:"name"`
		Args string `json:"arguments"`
	} `json:"function"`
}

// turn is a message as the engine wants it. Content is a text, or a list of parts when there are pictures.
type turn struct {
	Role     string     `json:"role"`
	Content  any        `json:"content"`
	Thinking string     `json:"reasoning_content,omitempty"`
	Calls    []toolCall `json:"tool_calls,omitempty"`
	CallID   string     `json:"tool_call_id,omitempty"`
}

type part struct {
	Type    string   `json:"type"`
	Text    string   `json:"text,omitempty"`
	Picture *picture `json:"image_url,omitempty"`
	Sound   *sound   `json:"input_audio,omitempty"`
}

type sound struct {
	Data   []byte `json:"data"` // written as base64
	Format string `json:"format"`
}

type picture struct {
	URL string `json:"url"`
}

func turns(list []llm.Message) []turn {
	out := make([]turn, len(list))
	for i, m := range list {
		out[i] = turn{Role: m.Role, Content: m.Content, CallID: m.CallID}
		for n, c := range m.Calls {
			out[i].Thinking = m.Thinking
			x := toolCall{Index: n, ID: c.ID, Type: "function"}
			x.Function.Name, x.Function.Args = c.Name, c.Args
			if !json.Valid([]byte(c.Args)) { // the chat template reads it as JSON
				x.Function.Args = "{}"
			}
			out[i].Calls = append(out[i].Calls, x)
		}
		if len(m.Pictures) == 0 && len(m.Sound) == 0 {
			continue
		}
		var parts []part
		for _, p := range m.Pictures {
			// The bytes themselves travel in the request, so the engine has nothing to fetch.
			parts = append(parts, part{Type: "image_url", Picture: &picture{"data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(p)}})
		}
		if len(m.Sound) > 0 {
			parts = append(parts, part{Type: "input_audio", Sound: &sound{m.Sound, "wav"}})
		}
		out[i].Content = append(parts, part{Type: "text", Text: m.Content})
	}
	return out
}

func ask(r llm.Request) question {
	q := question{Messages: turns(r.Messages), MaxTokens: r.MaxTokens, Temperature: r.Temperature, Template: map[string]bool{"enable_thinking": r.Think}}
	if len(r.Schema) > 0 {
		q.Format = &format{Type: "json_schema"}
		q.Format.Schema.Name, q.Format.Schema.Schema = "answer", r.Schema
	}
	for _, t := range r.Tools {
		x := tool{Type: "function"}
		x.Function.Name, x.Function.Description, x.Function.Parameters = t.Name, t.Description, t.Parameters
		q.Tools = append(q.Tools, x)
	}
	if len(q.Tools) > 0 {
		q.Parallel = new(bool) // one after the other: the next call may depend on the result
		switch {
		case r.NoCall:
			q.Choice = "none"
		case r.MustCall:
			q.Choice = "required"
		}
	}
	return q
}

// count asks the engine to apply the chat template and count, without answering.
func (c *client) count(ctx context.Context, r llm.Request) (int, error) {
	if c.basalt {
		return c.countBasalt(ctx, r)
	}
	var got struct {
		Tokens *int `json:"input_tokens"`
	}
	if err := c.call(ctx, http.MethodPost, pathCount, ask(r), &got); err != nil {
		return 0, err
	}
	if got.Tokens == nil || *got.Tokens < 0 {
		return 0, failed(whyAnswer)
	}
	return *got.Tokens, nil
}
