package engines

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"

	"localai/internal/llm"
)

func TestOnlyThisMachineIsReached(t *testing.T) {
	for _, a := range []string{"192.168.1.10:80", "8.8.8.8:80", "0.0.0.0:80", "[::]:80", "[2001:db8::1]:80", "169.254.169.254:80"} {
		if _, err := newClient(netip.MustParseAddrPort(a), "k"); !errors.Is(err, errAddress) {
			t.Error(a, err)
		}
	}
	// Even a changed address does not get past the dialer, and names are never looked up.
	c, err := newClient(netip.MustParseAddrPort("127.0.0.1:1"), "k")
	if err != nil {
		t.Fatal(err)
	}
	for _, base := range []string{"http://192.0.2.1", "http://localhost:80", "http://example.com", "http://0.0.0.0:80"} {
		c.base = base
		if _, err := c.send(t.Context(), http.MethodGet, "/health", nil); !errors.Is(err, errAddress) {
			t.Error(base, err)
		}
	}
}

func fakeServer(t *testing.T, h http.HandlerFunc) *client {
	s := httptest.NewServer(h)
	t.Cleanup(s.Close)
	c, err := newClient(netip.MustParseAddrPort(strings.TrimPrefix(s.URL, "http://")), "k")
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestProxyAndRedirectsAreIgnored(t *testing.T) {
	t.Setenv("HTTP_PROXY", "http://192.0.2.1:1")
	hits := 0
	c := fakeServer(t, func(w http.ResponseWriter, r *http.Request) {
		hits++
		http.Redirect(w, r, "/again", http.StatusTemporaryRedirect)
	})
	if _, err := c.count(t.Context(), say("a")); !errors.Is(err, llm.ErrEngine) || hits != 1 {
		t.Fatal(err, hits)
	}
}

func TestTooMuchIsRefused(t *testing.T) {
	c := fakeServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == pathGenerate {
			_, _ = w.Write([]byte("data: " + strings.Repeat("x", maxLine+1)))
			return
		}
		_, _ = w.Write([]byte(`{"input_tokens":1` + strings.Repeat(" ", maxSmall) + "}"))
	})
	if _, err := c.count(t.Context(), say("a")); !errors.Is(err, llm.ErrEngine) {
		t.Error(err)
	}
	if _, err := c.generate(context.Background(), say("a"), time.Minute, nil, nil); !errors.Is(err, llm.ErrEngine) {
		t.Error(err)
	}
}
