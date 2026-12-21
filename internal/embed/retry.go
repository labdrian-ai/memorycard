package embed

import (
	"context"
	"errors"
	"math/rand"
	"time"
)

const (
	maxTries      = 6
	firstBackoff  = time.Second
	maxBackoff    = time.Minute
	maxRetryAfter = 5 * time.Minute
)

// Retrying wraps an Embedder and retries a call the provider answered with a
// 429 that waiting can fix. Any other error, and a 429 for an exhausted credit
// or quota, returns at once.
type Retrying struct {
	Embedder
	sleep  func(ctx context.Context, d time.Duration) error
	jitter func(d time.Duration) time.Duration
	onWait func(wait time.Duration, err error)
}

// WithRetry wraps e. onWait, when not nil, is called before each wait with its
// length and the error that caused it.
func WithRetry(e Embedder, onWait func(wait time.Duration, err error)) *Retrying {
	return &Retrying{Embedder: e, sleep: sleep, jitter: jitter, onWait: onWait}
}

// SetSleep replaces the wait, for tests.
func (r *Retrying) SetSleep(f func(ctx context.Context, d time.Duration) error) { r.sleep = f }

// Embed sends texts in calls of at most hostedBatch, in order, so that a 429
// retries only the call that got it and never resends texts already embedded.
// Each call makes at most six tries; after the last it returns that try's
// error.
func (r *Retrying) Embed(ctx context.Context, texts []string, kind Kind) ([][]float32, error) {
	if len(texts) <= hostedBatch {
		return r.embedBatch(ctx, texts, kind)
	}
	all := make([][]float32, 0, len(texts))
	for start := 0; start < len(texts); start += hostedBatch {
		vectors, err := r.embedBatch(ctx, texts[start:min(start+hostedBatch, len(texts))], kind)
		if err != nil {
			return nil, err
		}
		all = append(all, vectors...)
	}
	return all, nil
}

func (r *Retrying) embedBatch(ctx context.Context, texts []string, kind Kind) ([][]float32, error) {
	for try := 0; ; try++ {
		vectors, err := r.Embedder.Embed(ctx, texts, kind)
		var rl *RateLimitError
		if err == nil || !errors.As(err, &rl) || rl.Useless || rl.RetryAfter > maxRetryAfter || try == maxTries-1 {
			return vectors, err
		}
		base := rl.RetryAfter
		if base <= 0 {
			base = backoff(try)
		}
		wait := min(base+r.jitter(base), maxRetryAfter)
		if r.onWait != nil {
			r.onWait(wait, err)
		}
		if err := r.sleep(ctx, wait); err != nil {
			return nil, err
		}
	}
}

// backoff is the wait after the n-th failed try (from 0): 1 s, doubling, up to 60 s.
func backoff(n int) time.Duration {
	if n >= 6 {
		return maxBackoff
	}
	return min(firstBackoff<<n, maxBackoff)
}

// jitter is a random extra of up to a quarter of d.
func jitter(d time.Duration) time.Duration {
	return time.Duration(rand.Int63n(int64(d/4) + 1))
}

func sleep(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// Unwrap returns the wrapped Embedder.
func (r *Retrying) Unwrap() Embedder { return r.Embedder }
