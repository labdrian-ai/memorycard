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
}

// NewOllama returns a client for model at baseURL (DefaultOllamaURL if empty).
func NewOllama(baseURL, model string) *Ollama {
	if baseURL == "" {
		baseURL = DefaultOllamaURL
	}
	return &Ollama{
		BaseURL:   strings.TrimRight(baseURL, "/"),
		ModelName: model,
		HTTP:      &http.Client{Timeout: 60 * time.Second},
	}
}

// Model implements Embedder.
func (o *Ollama) Model() string { return o.ModelName }

// Embed implements Embedder.
func (o *Ollama) Embed(ctx context.Context, texts []string, kind Kind) ([][]float32, error) {
	prefix := o.DocPrefix
	if kind == KindQuery {
		prefix = o.QueryPrefix
	}
	input := make([]string, len(texts))
	for i, t := range texts {
		input[i] = prefix + t
	}
	var out struct {
		Embeddings [][]float32 `json:"embeddings"`
	}
	payload := map[string]any{"model": o.ModelName, "input": input}
	if err := postJSON(ctx, o.HTTP, o.BaseURL+"/api/embed", nil, payload, &out); err != nil {
		return nil, err
	}
	if err := checkCount(len(out.Embeddings), len(texts)); err != nil {
		return nil, err
	}
	return out.Embeddings, nil
}
