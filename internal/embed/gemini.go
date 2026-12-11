package embed

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// geminiUseless lists the codes of a Gemini 429 that waiting does not fix (a
// daily quota). Per-minute codes are retried.
var geminiUseless = map[string]bool{"quota_exceeded": true}

// Gemini embeds through the Gemini API batchEmbedContents method. The task is
// part of the text, because gemini-embedding-2 refuses the task field.
type Gemini struct {
	HTTP *http.Client

	baseURL      string
	apiModel     string
	identity     string
	key          string
	dim          int
	hosted       bool
	queryTimeout time.Duration
}

func newGemini(c Config) (Embedder, error) {
	return &Gemini{
		HTTP:         hostedClient(),
		baseURL:      strings.TrimRight(c.URL, "/"),
		apiModel:     c.Model,
		identity:     c.Identity(),
		key:          c.APIKey,
		dim:          c.Dim,
		hosted:       remoteURL(c.URL),
		queryTimeout: hostedQueryTimeout,
	}, nil
}

// Model implements Embedder.
func (g *Gemini) Model() string { return g.identity }

// geminiText puts the task in the text: our document text already starts with
// the title, so the title field is none.
func geminiText(text string, kind Kind) string {
	if kind == KindQuery {
		return "task: search result | query: " + text
	}
	return "title: none | text: " + text
}

// Embed implements Embedder. It sends at most hostedBatch texts per request,
// one request entry per text (several parts in one entry would be aggregated
// into one vector); any failure fails the whole call.
func (g *Gemini) Embed(ctx context.Context, texts []string, kind Kind) ([][]float32, error) {
	if kind == KindQuery && g.hosted {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, g.queryTimeout)
		defer cancel()
	}
	if g.hosted {
		texts = redactAll(texts)
	}
	headers := map[string]string{}
	if g.key != "" {
		headers["x-goog-api-key"] = g.key
	}
	endpoint := g.baseURL + "/models/" + url.PathEscape(g.apiModel) + ":batchEmbedContents"
	all := make([][]float32, 0, len(texts))
	for start := 0; start < len(texts); start += hostedBatch {
		batch := texts[start:min(start+hostedBatch, len(texts))]
		entries := make([]map[string]any, len(batch))
		for i, text := range batch {
			entry := map[string]any{
				"model":   "models/" + g.apiModel,
				"content": map[string]any{"parts": []map[string]string{{"text": geminiText(text, kind)}}},
			}
			if g.dim > 0 {
				entry["embedContentConfig"] = map[string]any{"outputDimensionality": g.dim}
			}
			entries[i] = entry
		}
		var out struct {
			Embeddings []struct {
				Values []float32 `json:"values"`
			} `json:"embeddings"`
		}
		if err := postHostedWith(ctx, g.HTTP, endpoint, g.key, headers, geminiUseless, map[string]any{"requests": entries}, &out); err != nil {
			return nil, err
		}
		// The response is in the order of the requests.
		indexes := make([]int, len(out.Embeddings))
		vectors := make([][]float32, len(out.Embeddings))
		for i, e := range out.Embeddings {
			indexes[i], vectors[i] = i, e.Values
		}
		ordered, err := orderVectors(indexes, vectors, len(batch))
		if err != nil {
			return nil, err
		}
		if g.dim > 0 {
			for _, v := range ordered {
				if len(v) != g.dim {
					return nil, fmt.Errorf("%w: embedder returned a vector of another dimension than MEMORYCARD_EMBED_DIM", ErrUnavailable)
				}
			}
		}
		all = append(all, ordered...)
	}
	return all, nil
}

// Hosted reports whether the text goes to a hosted service.
func (g *Gemini) Hosted() bool { return g.hosted }

// Host is the host that receives the text: the URL's host and port.
func (g *Gemini) Host() string { return hostOf(g.baseURL) }
