package embed

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"
)

// scripted fails with the next error of errs on each call, then succeeds.
type scripted struct {
	errs  []error
	calls int
}

func (s *scripted) Model() string { return "m" }
func (s *scripted) Embed(ctx context.Context, texts []string, kind Kind) ([][]float32, error) {
	s.calls++
	if s.calls <= len(s.errs) {
		return nil, s.errs[s.calls-1]
	}
	return [][]float32{{1}}, nil
}

func limit(after time.Duration, useless bool) error {
	return &RateLimitError{RetryAfter: after, Useless: useless, msg: ErrUnavailable.Error() + ": HTTP 429"}
}

// retrying wraps s with recorded, instant waits and no jitter.
func retrying(s Embedder, waits *[]time.Duration) *Retrying {
	r := WithRetry(s, nil)
	r.sleep = func(ctx context.Context, d time.Duration) error { *waits = append(*waits, d); return ctx.Err() }
	r.jitter = func(time.Duration) time.Duration { return 0 }
	return r
}

func TestRetrySucceedsAfterTwo429s(t *testing.T) {
	s := &scripted{errs: []error{limit(0, false), limit(0, false)}}
	var waits []time.Duration
	r := retrying(s, &waits)
	var told []time.Duration
	r.onWait = func(w time.Duration, err error) { told = append(told, w) }
	got, err := r.Embed(context.Background(), []string{"a"}, KindDocument)
	if err != nil || len(got) != 1 || s.calls != 3 {
		t.Fatalf("got=%v err=%v calls=%d", got, err, s.calls)
	}
	if fmt.Sprint(waits) != "[1s 2s]" || fmt.Sprint(told) != "[1s 2s]" {
		t.Errorf("waits=%v told=%v", waits, told)
	}
	if r.Model() != "m" {
		t.Errorf("Model = %q", r.Model())
	}
}

func TestRetryHonoursRetryAfter(t *testing.T) {
	s := &scripted{errs: []error{limit(7*time.Second, false)}}
	var waits []time.Duration
	if _, err := retrying(s, &waits).Embed(context.Background(), nil, KindDocument); err != nil {
		t.Fatal(err)
	}
	if fmt.Sprint(waits) != "[7s]" {
		t.Errorf("waits = %v", waits)
	}
	// With real jitter the wait is never less than asked, and only a little more.
	s = &scripted{errs: []error{limit(7*time.Second, false)}}
	waits = nil
	r := retrying(s, &waits)
	r.jitter = jitter
	r.Embed(context.Background(), nil, KindDocument)
	if len(waits) != 1 || waits[0] < 7*time.Second || waits[0] > 9*time.Second {
		t.Errorf("waits = %v", waits)
	}
}

func TestRetryBackoffGrowsCapsAndJitters(t *testing.T) {
	var errs []error
	for i := 0; i < 5; i++ {
		errs = append(errs, limit(0, false))
	}
	s := &scripted{errs: errs}
	var waits []time.Duration
	r := retrying(s, &waits)
	r.jitter = jitter
	if _, err := r.Embed(context.Background(), nil, KindDocument); err != nil {
		t.Fatal(err)
	}
	base := time.Second
	for i, w := range waits {
		if w < base || w > base+base/4 {
			t.Errorf("wait %d = %v, want within [%v, %v]", i, w, base, base+base/4)
		}
		base *= 2
	}
	if got := backoff(10); got != time.Minute {
		t.Errorf("backoff(10) = %v, want the 60s cap", got)
	}
	for n := 0; n < 20; n++ {
		if w := backoff(n) + jitter(backoff(n)); w > time.Minute+time.Minute/4 {
			t.Errorf("wait %v above the cap with jitter", w)
		}
	}
	seen := map[time.Duration]bool{}
	for i := 0; i < 50; i++ {
		seen[jitter(time.Second)] = true
	}
	if len(seen) < 2 {
		t.Error("jitter is constant")
	}
}

func TestRetryRunsOutOfTries(t *testing.T) {
	last := limit(0, false)
	var errs []error
	for i := 0; i < 5; i++ {
		errs = append(errs, limit(0, false))
	}
	errs = append(errs, last, limit(0, false))
	s := &scripted{errs: errs}
	var waits []time.Duration
	_, err := retrying(s, &waits).Embed(context.Background(), nil, KindDocument)
	if s.calls != 6 || len(waits) != 5 {
		t.Errorf("calls=%d waits=%d, want 6 and 5", s.calls, len(waits))
	}
	if err != errs[5] || !errors.Is(err, ErrUnavailable) {
		t.Errorf("err = %v, want the sixth error unchanged", err)
	}
}

func TestRetryDoesNotRetryUselessOrOtherErrors(t *testing.T) {
	for name, e := range map[string]error{
		"useless":  limit(0, true),
		"other":    fmt.Errorf("%w: HTTP 500", ErrUnavailable),
		"canceled": context.Canceled,
	} {
		s := &scripted{errs: []error{e, e}}
		var waits []time.Duration
		_, err := retrying(s, &waits).Embed(context.Background(), nil, KindDocument)
		if err != e || s.calls != 1 || len(waits) != 0 {
			t.Errorf("%s: err=%v calls=%d waits=%v", name, err, s.calls, waits)
		}
	}
}

func TestRetryDoesNotWaitMoreThanFiveMinutes(t *testing.T) {
	e := limit(5*time.Minute+time.Second, false)
	s := &scripted{errs: []error{e}}
	var waits []time.Duration
	_, err := retrying(s, &waits).Embed(context.Background(), nil, KindDocument)
	if err != e || s.calls != 1 || len(waits) != 0 {
		t.Errorf("err=%v calls=%d waits=%v", err, s.calls, waits)
	}
	s = &scripted{errs: []error{limit(5*time.Minute, false)}}
	if _, err := retrying(s, &waits).Embed(context.Background(), nil, KindDocument); err != nil || len(waits) != 1 {
		t.Errorf("exactly 5 minutes is waited for: err=%v waits=%v", err, waits)
	}
}

func TestRetryWaitEndsWithTheContext(t *testing.T) {
	s := &scripted{errs: []error{limit(time.Hour/20, false), limit(0, false)}}
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(20*time.Millisecond, cancel)
	r := WithRetry(s, nil) // real sleep
	start := time.Now()
	_, err := r.Embed(ctx, nil, KindDocument)
	if time.Since(start) > 2*time.Second {
		t.Errorf("took %v, the wait did not end with the context", time.Since(start))
	}
	if !errors.Is(err, context.Canceled) || s.calls != 1 {
		t.Errorf("err=%v calls=%d", err, s.calls)
	}
}

func TestRetryJitterNeverPassesFiveMinutes(t *testing.T) {
	var waits []time.Duration
	r := retrying(&scripted{errs: []error{limit(5*time.Minute, false)}}, &waits)
	r.jitter = func(d time.Duration) time.Duration { return d / 4 }
	if _, err := r.Embed(context.Background(), []string{"a"}, KindDocument); err != nil {
		t.Fatal(err)
	}
	if len(waits) != 1 || waits[0] != 5*time.Minute {
		t.Errorf("waits = %v, want [5m0s]", waits)
	}
}

// batches records the size of each call and fails the first call that starts
// at text failAt with a 429.
type batches struct {
	sizes  []int
	failAt string
	failed bool
}

func (b *batches) Model() string { return "m" }
func (b *batches) Embed(ctx context.Context, texts []string, kind Kind) ([][]float32, error) {
	b.sizes = append(b.sizes, len(texts))
	if texts[0] == b.failAt && !b.failed {
		b.failed = true
		return nil, limit(0, false)
	}
	out := make([][]float32, len(texts))
	for i, t := range texts {
		var n int
		fmt.Sscan(t, &n)
		out[i] = []float32{float32(n)}
	}
	return out, nil
}

// A 429 on the second batch of a long call retries that batch alone: the
// texts already embedded are not sent again, and the vectors stay in order.
func TestRetryResendsOnlyTheBatchThatFailed(t *testing.T) {
	texts := make([]string, 250)
	for i := range texts {
		texts[i] = fmt.Sprint(i)
	}
	b := &batches{failAt: "100"}
	var waits []time.Duration
	got, err := retrying(b, &waits).Embed(context.Background(), texts, KindDocument)
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprint(b.sizes) != "[100 100 100 50]" {
		t.Errorf("sizes = %v, want [100 100 100 50]", b.sizes)
	}
	if len(got) != len(texts) {
		t.Fatalf("got %d vectors", len(got))
	}
	for i, v := range got {
		if v[0] != float32(i) {
			t.Fatalf("vector %d = %v", i, v)
		}
	}
}
