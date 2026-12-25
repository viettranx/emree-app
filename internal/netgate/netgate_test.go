package netgate

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"localai/internal/storage"
)

type fake func(*http.Request) *http.Response

func (f fake) RoundTrip(r *http.Request) (*http.Response, error) { return f(r), nil }

func answer(code int, body, location string) *http.Response {
	return &http.Response{StatusCode: code, Header: http.Header{"Location": {location}}, Body: io.NopCloser(strings.NewReader(body))}
}

func TestGate(t *testing.T) {
	st, err := storage.Open(t.Context(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	offline, sent := false, []string{}
	g := New(st.DB, func() bool { return offline }, Known)
	g.next = fake(func(r *http.Request) *http.Response {
		sent = append(sent, r.URL.Host)
		switch r.URL.Path {
		case "/file":
			return answer(302, "", "https://cdn.hf.co/data")
		case "/evil":
			return answer(302, "", "https://example.com/x")
		}
		return answer(200, "xin chào", "")
	})
	try := func(p Purpose, url string) error {
		req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, url, nil)
		if err != nil {
			t.Fatal(err)
		}
		res, err := g.Do(p, req)
		if err != nil {
			return err
		}
		_, _ = io.Copy(io.Discard, res.Body)
		return res.Body.Close()
	}
	for _, url := range []string{"https://example.com/", "http://huggingface.co/", "https://huggingface.co:8443/", "https://nothuggingface.co/", "https://huggingface.co.example.com/", "https://127.0.0.1/"} {
		if err := try(Model, url); !errors.Is(err, ErrRefused) {
			t.Errorf("%s gave %v", url, err)
		}
	}
	if err := try(ModelSearch, "https://cdn.hf.co/data"); !errors.Is(err, ErrRefused) {
		t.Errorf("a host of another purpose gave %v", err)
	}
	if len(sent) != 0 {
		t.Fatalf("refused requests were sent to %v", sent)
	}
	if err := try(Model, "https://huggingface.co/evil"); !errors.Is(err, ErrRefused) {
		t.Errorf("a redirect to another host gave %v", err)
	}
	if err := try(Model, "https://huggingface.co/file"); err != nil {
		t.Fatal(err)
	}
	list, err := g.Ledger(t.Context(), 2)
	if err != nil || len(list) != 2 || list[0].Host != "cdn.hf.co" || list[0].Status != "200" || list[0].BytesIn != int64(len("xin chào")) || list[1].Status != "302" {
		t.Errorf("ledger: %+v, %v", list, err)
	}
	offline, sent = true, nil
	if err := try(Model, "https://huggingface.co/file"); !errors.Is(err, ErrOffline) || sent != nil {
		t.Errorf("offline gave %v, sent to %v", err, sent)
	}
}
