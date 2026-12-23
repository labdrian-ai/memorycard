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
	// Embed may return the vectors of the first texts beside an error.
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

// hostnamer is an Embedder that knows the host it sends text to.
type hostnamer interface{ Host() string }

// Host is the host, with its port when the URL has one, that receives the text
// e embeds, or "" when e is not hosted. It looks through wrappers like Hosted
// does, and never holds the userinfo, path or query of the URL, so it is safe
// to show.
func Host(e Embedder) string {
	if !Hosted(e) {
		return ""
	}
	for e != nil {
		if h, ok := e.(hostnamer); ok {
			return h.Host()
		}
		u, ok := e.(unwrapper)
		if !ok {
			return ""
		}
		e = u.Unwrap()
	}
	return ""
}
