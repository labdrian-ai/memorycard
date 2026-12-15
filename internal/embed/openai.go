package embed

import (
	"context"
	"net/http"
	"strings"
	"time"
)

// hostedBatch is the most texts a hosted provider gets in one request.
const hostedBatch = 100

// hostedQueryTimeout is how long a query to a hosted service waits.
const hostedQueryTimeout = 10 * time.Second

// OpenAI embeds through the OpenAI embeddings API, or any server compatible
// with it.
type OpenAI struct {
	HTTP *http.Client

	baseURL      string
	apiModel     string
	identity     string
	key          string
	dim          int
	hosted       bool
	queryTimeout time.Duration
}

func newOpenAI(c Config) (Embedder, error) {
	return &OpenAI{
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
func (o *OpenAI) Model() string { return o.identity }

// Embed implements Embedder. It sends at most hostedBatch texts per request,
// in order; any failure fails the whole call.
func (o *OpenAI) Embed(ctx context.Context, texts []string, kind Kind) ([][]float32, error) {
	if kind == KindQuery && o.hosted {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, o.queryTimeout)
		defer cancel()
	}
	if o.hosted {
		texts = redactAll(texts)
	}
	headers := map[string]string{}
	if o.key != "" {
		headers["Authorization"] = "Bearer " + o.key
	}
	all := make([][]float32, 0, len(texts))
	for start := 0; start < len(texts); start += hostedBatch {
		batch := texts[start:min(start+hostedBatch, len(texts))]
		payload := map[string]any{"model": o.apiModel, "input": batch, "encoding_format": "float"}
		if o.dim > 0 {
			payload["dimensions"] = o.dim
		}
		var out struct {
			Data []struct {
				Index     int       `json:"index"`
				Embedding []float32 `json:"embedding"`
			} `json:"data"`
		}
		if err := postHosted(ctx, o.HTTP, o.baseURL+"/embeddings", o.key, headers, payload, &out); err != nil {
			return nil, err
		}
		indexes := make([]int, len(out.Data))
		vectors := make([][]float32, len(out.Data))
		for i, d := range out.Data {
			indexes[i], vectors[i] = d.Index, d.Embedding
		}
		ordered, err := orderVectors(indexes, vectors, len(batch))
		if err != nil {
			return nil, err
		}
		all = append(all, ordered...)
	}
	return all, nil
}

// Hosted reports whether the text goes to a hosted service.
func (o *OpenAI) Hosted() bool { return o.hosted }

// Host is the host that receives the text: the URL's host and port.
func (o *OpenAI) Host() string { return hostOf(o.baseURL) }
