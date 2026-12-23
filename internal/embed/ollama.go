package embed

import (
	"context"
	"net/http"
	"strings"
	"time"
)

// DefaultOllamaURL is where a local ollama listens.
const DefaultOllamaURL = "http://localhost:11434"

// Ollama embeds through a local ollama server.
type Ollama struct {
	BaseURL     string
	ModelName   string
	DocPrefix   string // prepended to documents; empty for bge-m3
	QueryPrefix string // prepended to queries; empty for bge-m3
	HTTP        *http.Client

	queryTimeout time.Duration
}

// ollamaQueryTimeout bounds how long a search waits for its embedding before it
// answers by words. It stays well above the load of a cold model (6.2 s was the
// slowest measured, query included): ollama drops a load whose client goes away,
// so a limit under the load time would leave every search without its meaning.
const ollamaQueryTimeout = 15 * time.Second

// NewOllama returns a client for model at baseURL (DefaultOllamaURL if empty).
func NewOllama(baseURL, model string) *Ollama {
	if baseURL == "" {
		baseURL = DefaultOllamaURL
	}
	return &Ollama{
		BaseURL:   strings.TrimRight(baseURL, "/"),
		ModelName: model,
		HTTP:      &http.Client{Timeout: 60 * time.Second},

		queryTimeout: ollamaQueryTimeout,
	}
}

// Model implements Embedder.
func (o *Ollama) Model() string { return o.ModelName }

// Embed implements Embedder. It sends one text per request: ollama works through
// a request before it starts the next, so a search issued during a batch would
// wait for all of it. The total time is the same. On an error it returns the
// vectors it has.
func (o *Ollama) Embed(ctx context.Context, texts []string, kind Kind) ([][]float32, error) {
	prefix := o.DocPrefix
	if kind == KindQuery {
		prefix = o.QueryPrefix
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, o.queryTimeout)
		defer cancel()
	}
	vecs := make([][]float32, 0, len(texts))
	for _, t := range texts {
		var out struct {
			Embeddings [][]float32 `json:"embeddings"`
		}
		payload := map[string]any{"model": o.ModelName, "input": []string{prefix + t}}
		if err := postJSON(ctx, o.HTTP, o.BaseURL+"/api/embed", nil, payload, &out); err != nil {
			return vecs, err
		}
		if err := checkCount(len(out.Embeddings), 1); err != nil {
			return vecs, err
		}
		vecs = append(vecs, out.Embeddings[0])
	}
	return vecs, nil
}
