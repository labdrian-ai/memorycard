package embed

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

const fakeCred = "sk-FAKEFAKEFAKEFAKEFAKE0123456789"

// bodyServer answers every request, OpenAI or Gemini shaped, with one vector
// per input and records the raw request bodies.
func bodyServer(bodies *[]string) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		*bodies = append(*bodies, string(raw))
		var q struct {
			Input    []string          `json:"input"`
			Requests []json.RawMessage `json:"requests"`
		}
		json.Unmarshal(raw, &q)
		if strings.Contains(r.URL.Path, "batchEmbedContents") {
			var embs []map[string]any
			for range q.Requests {
				embs = append(embs, map[string]any{"values": []float32{1, 0}})
			}
			json.NewEncoder(w).Encode(map[string]any{"embeddings": embs})
			return
		}
		var data []map[string]any
		for i := range q.Input {
			data = append(data, map[string]any{"index": i, "embedding": []float32{1, 0}})
		}
		json.NewEncoder(w).Encode(map[string]any{"data": data})
	}))
}

type providerCase struct {
	name string
	make func(t *testing.T, url string) (Embedder, func(hosted bool))
}

var providerCases = []providerCase{
	{"openai", func(t *testing.T, url string) (Embedder, func(bool)) {
		o := openaiFor(t, url, "", 0)
		return o, func(h bool) { o.hosted = h }
	}},
	{"gemini", func(t *testing.T, url string) (Embedder, func(bool)) {
		g := geminiFor(t, url, "", 0)
		return g, func(h bool) { g.hosted = h }
	}},
}

func TestHostedProvidersRedactWhatTheySend(t *testing.T) {
	for _, pc := range providerCases {
		for _, kind := range []Kind{KindDocument, KindQuery} {
			for _, hosted := range []bool{true, false} {
				var bodies []string
				srv := bodyServer(&bodies)
				e, setHosted := pc.make(t, srv.URL)
				setHosted(hosted)
				text := "deploy notes with " + fakeCred + " and the rest"
				in := []string{text}
				if pc.name == "openai" {
					in = append(in, "second text")
				}
				orig := slices.Clone(in)
				if _, err := e.Embed(context.Background(), in, kind); err != nil {
					t.Fatalf("%s: %v", pc.name, err)
				}
				srv.Close()
				if !slices.Equal(in, orig) {
					t.Errorf("%s hosted=%v: the caller's slice changed: %q", pc.name, hosted, in)
				}
				all := strings.Join(bodies, "")
				has := strings.Contains(all, fakeCred)
				if hosted && (has || !strings.Contains(all, "[REDACTED]") || !strings.Contains(all, "and the rest")) {
					t.Errorf("%s kind=%d hosted: body %s", pc.name, kind, all)
				}
				if !hosted && !has {
					t.Errorf("%s kind=%d not hosted: text was changed: %s", pc.name, kind, all)
				}
			}
		}
	}
}

func TestHostedFunction(t *testing.T) {
	cases := []struct {
		name string
		cfg  Config
		want bool
	}{
		{"ollama", Config{Provider: "ollama", Model: "m"}, false},
		{"ollama remote", Config{Provider: "ollama", Model: "m", URL: "http://box.example:11434"}, false},
		{"openai default", Config{Provider: "openai", Model: "m", APIKey: "k"}, true},
		{"gemini default", Config{Provider: "gemini", Model: "m", APIKey: "k"}, true},
		{"openai loopback", Config{Provider: "openai", Model: "m", URL: "http://127.0.0.1:9/v1"}, false},
		{"gemini loopback", Config{Provider: "gemini", Model: "m", URL: "http://localhost:9/v1beta"}, false},
	}
	for _, c := range cases {
		e, err := c.cfg.New()
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if got := Hosted(e); got != c.want {
			t.Errorf("%s: Hosted = %v, want %v", c.name, got, c.want)
		}
		if got := Hosted(WithRetry(e, nil)); got != c.want {
			t.Errorf("%s through WithRetry: Hosted = %v, want %v", c.name, got, c.want)
		}
	}
	if Hosted(nil) {
		t.Error("nil is not hosted")
	}
	if Hosted(NewOllama("http://x", "m")) {
		t.Error("ollama is not hosted")
	}
}
