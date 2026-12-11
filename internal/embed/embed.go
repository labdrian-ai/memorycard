// Package embed turns text into vectors. Implementations sit behind the
// Embedder interface so the model can change without touching the store.
package embed

import (
	"context"
	"errors"
)

// Kind says whether text is a stored document or a search query; some models
// want different prefixes for each.
type Kind int

const (
	KindDocument Kind = iota
	KindQuery
)

// ErrUnavailable means the embedder could not be reached or refused the
// request. Callers fall back to lexical search or retry later.
var ErrUnavailable = errors.New("embedder unavailable")

// Embedder produces one vector per input text, in order.
type Embedder interface {
	// Model identifies the model; stored vectors are only comparable within a model.
	Model() string
	Embed(ctx context.Context, texts []string, kind Kind) ([][]float32, error)
}

// unwrapper is an Embedder that wraps another one.
type unwrapper interface{ Unwrap() Embedder }

// hoster is an Embedder that knows whether it sends text to a hosted service.
type hoster interface{ Hosted() bool }

// Hosted reports whether e sends the text it embeds to a hosted service:
// openai or gemini at a URL that is not loopback. It looks through wrappers
// that have an Unwrap method. nil and unknown embedders are not hosted.
func Hosted(e Embedder) bool {
	for e != nil {
		if h, ok := e.(hoster); ok {
			return h.Hosted()
		}
		u, ok := e.(unwrapper)
		if !ok {
			return false
		}
		e = u.Unwrap()
	}
	return false
}
