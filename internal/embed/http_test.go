package embed

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// hostedProviders builds each hosted provider against url, with a key and no
// dimension.
func hostedProviders(t *testing.T, url string) map[string]Embedder {
	return map[string]Embedder{
		"openai": openaiFor(t, url, testKey, 0),
		"gemini": geminiFor(t, url, testKey, 0),
	}
}

// A 200 whose vectors cannot be used is a failure of the provider, so search
// falls back to words.
func TestHostedUnusableVectorsAreUnavailable(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{}`))
	}))
	defer srv.Close()
	for name, e := range hostedProviders(t, srv.URL) {
		if _, err := e.Embed(context.Background(), []string{"a"}, KindQuery); !errors.Is(err, ErrUnavailable) {
			t.Errorf("%s, no vectors: %v, want ErrUnavailable", name, err)
		}
	}

	wrong := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{"embeddings": []map[string]any{{"values": []float32{1, 2}}}})
	}))
	defer wrong.Close()
	if _, err := geminiFor(t, wrong.URL, "", 4).Embed(context.Background(), []string{"a"}, KindQuery); !errors.Is(err, ErrUnavailable) {
		t.Errorf("wrong dimension: %v, want ErrUnavailable", err)
	}
}

// net/http quotes a response that is not valid HTTP: none of it is copied,
// even when it does not hold the key.
func TestHostedMalformedResponseIsNotCopied(t *testing.T) {
	const echoed = "PRIVATEMEMORYTEXT"
	for name, raw := range map[string]string{
		"status line": echoed + "\r\n\r\n",
		"header":      "HTTP/1.1 200 OK\r\n" + echoed + "\r\n\r\n",
		"location":    "HTTP/1.1 302 Found\r\nLocation: http://%zz" + echoed + "\r\nContent-Length: 0\r\n\r\n",
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			c, _, err := w.(http.Hijacker).Hijack()
			if err != nil {
				t.Error(err)
				return
			}
			c.Write([]byte(raw))
			c.Close()
		}))
		for provider, e := range hostedProviders(t, srv.URL) {
			_, err := e.Embed(context.Background(), []string{"a"}, KindDocument)
			if !errors.Is(err, ErrUnavailable) || strings.Contains(err.Error(), echoed) {
				t.Errorf("%s, %s: %v", provider, name, err)
			}
		}
		srv.Close()
	}
}

// A network failure still says what failed.
func TestHostedNetworkErrorKeepsItsReason(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	url := srv.URL
	srv.Close()
	for name, e := range hostedProviders(t, url) {
		if _, err := e.Embed(context.Background(), []string{"a"}, KindDocument); err == nil || !strings.Contains(err.Error(), "refused") {
			t.Errorf("%s: %v, want the reason", name, err)
		}
	}
}
