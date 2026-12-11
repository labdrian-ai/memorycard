package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// limitServer is an OpenAI-style embeddings server. status(n) says how the
// n-th request (from 1) is answered: 200 with vectors, or 429 with the given
// body and a Retry-After of retryAfter seconds.
type limitServer struct {
	mu         sync.Mutex
	n          int
	ok         func(n int) bool
	body       string
	retryAfter string
}

func (l *limitServer) start(t *testing.T) map[string]string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct{ Input []string }
		json.NewDecoder(r.Body).Decode(&req)
		l.mu.Lock()
		l.n++
		n := l.n
		l.mu.Unlock()
		if !l.ok(n) {
			if l.retryAfter != "" {
				w.Header().Set("Retry-After", l.retryAfter)
			}
			w.WriteHeader(http.StatusTooManyRequests)
			fmt.Fprint(w, l.body)
			return
		}
		var data []map[string]any
		for i := range req.Input {
			data = append(data, map[string]any{"index": i, "embedding": []float32{1, 0, 0}})
		}
		json.NewEncoder(w).Encode(map[string]any{"data": data})
	}))
	t.Cleanup(srv.Close)
	return map[string]string{"MEMORYCARD_EMBED": "", "MEMORYCARD_EMBED_PROVIDER": "openai",
		"MEMORYCARD_EMBED_URL": srv.URL, "MEMORYCARD_EMBED_API_KEY": "k"}
}

func (l *limitServer) requests() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.n
}

const rateLimited = `{"error":{"code":"rate_limit_exceeded","type":"requests"}}`

// instantRetries makes the embed command's waits free and records them.
func instantRetries(t *testing.T) *[]time.Duration {
	t.Helper()
	var waits []time.Duration
	retrySleep = func(ctx context.Context, d time.Duration) error { waits = append(waits, d); return ctx.Err() }
	t.Cleanup(func() { retrySleep = nil })
	return &waits
}

// pendingThree saves three memories without embedding them.
func pendingThree(t *testing.T) string {
	t.Helper()
	db := newDB(t)
	for _, title := range []string{"one", "two", "three"} {
		if code, _, e := run(t, db, "", "save", "--title", title, "--body", "text of "+title, "--defer-embed"); code != 0 {
			t.Fatalf("save: %q", e)
		}
	}
	return db
}

func TestEmbedRetriesAfterRateLimits(t *testing.T) {
	waits := instantRetries(t)
	db := pendingThree(t)
	l := &limitServer{ok: func(n int) bool { return n > 2 }, body: rateLimited, retryAfter: "3"}
	env := l.start(t)
	code, out, errOut := runEnv(t, db, env, "", "embed")
	if code != 0 || !strings.Contains(out, "embedded 3") {
		t.Fatalf("code=%d out=%q err=%q", code, out, errOut)
	}
	if len(*waits) != 2 || (*waits)[0] < 3*time.Second {
		t.Errorf("waits = %v, want two of at least 3s", *waits)
	}
	if got := strings.Count(errOut, "limiting requests"); got != 2 || !strings.Contains(errOut, "waiting 3") {
		t.Errorf("stderr = %q, want one line per wait that says the provider is limiting requests", errOut)
	}
	if n := statsLine(t, db, env, "without embedding: "); n != "0" {
		t.Errorf("without embedding = %s", n)
	}
}

func TestEmbedDoesNotRetryAnExhaustedCredit(t *testing.T) {
	waits := instantRetries(t)
	db := pendingThree(t)
	l := &limitServer{ok: func(int) bool { return false }, body: `{"error":{"code":"insufficient_quota"}}`}
	code, out, errOut := runEnv(t, db, l.start(t), "", "embed")
	if code != 1 || !strings.Contains(out, "embedded 0") || errOut == "" {
		t.Errorf("code=%d out=%q err=%q", code, out, errOut)
	}
	if l.requests() != 1 || len(*waits) != 0 {
		t.Errorf("requests=%d waits=%v, want one request and no wait", l.requests(), *waits)
	}
}

func TestEmbedKeepsWhatItStoredWhenTheTriesRunOut(t *testing.T) {
	instantRetries(t)
	db := pendingThree(t)
	l := &limitServer{ok: func(n int) bool { return n == 1 }, body: rateLimited}
	env := l.start(t)
	code, out, errOut := runEnv(t, db, env, "", "embed", "--limit", "1")
	if code != 1 || !strings.Contains(out, "embedded 1") || !strings.Contains(errOut, "429") {
		t.Errorf("code=%d out=%q err=%q", code, out, errOut)
	}
	if l.requests() != 7 {
		t.Errorf("requests = %d, want 1 + 6 tries", l.requests())
	}
	if n := statsLine(t, db, env, "without embedding: "); n != "2" {
		t.Errorf("without embedding = %s, want 2", n)
	}
}

func TestSaveAndSearchDoNotWaitForARetry(t *testing.T) {
	db := newDB(t)
	l := &limitServer{ok: func(int) bool { return false }, body: rateLimited, retryAfter: "30"}
	env := l.start(t)
	start := time.Now()
	code, out, errOut := runEnv(t, db, env, "", "save", "--title", "one", "--body", "text of one")
	if code != 0 || !strings.Contains(out+errOut, "embedding pending") || !strings.Contains(out, "created #1") {
		t.Errorf("save: code=%d out=%q err=%q", code, out, errOut)
	}
	if l.requests() != 1 {
		t.Errorf("save made %d requests, want 1", l.requests())
	}
	code, out, _ = runEnv(t, db, env, "", "search", "text")
	if code != 0 || !strings.Contains(out, "mode: lexical") || l.requests() != 2 {
		t.Errorf("search: code=%d out=%q requests=%d, want one more request", code, out, l.requests())
	}
	if time.Since(start) > 5*time.Second {
		t.Errorf("took %v: something waited", time.Since(start))
	}
}

func TestCatchUpStopsAtTheFirstRateLimit(t *testing.T) {
	for name, do := range map[string]func(t *testing.T, db string, env map[string]string) (int, string, string){
		"session ingest": func(t *testing.T, db string, env map[string]string) (int, string, string) {
			return ingest(t, db, env, hook(t, nil))
		},
		"capture": func(t *testing.T, db string, env map[string]string) (int, string, string) {
			return runEnv(t, db, env, oneLearning, "capture")
		},
	} {
		t.Run(name, func(t *testing.T) {
			db := pendingStore(t)
			l := &limitServer{ok: func(n int) bool { return n == 1 }, body: rateLimited}
			env := l.start(t)
			start := time.Now()
			if code, _, errOut := do(t, db, env); code != 0 {
				t.Fatalf("code=%d err=%q", code, errOut)
			}
			if l.requests() != 2 {
				t.Errorf("requests = %d, want its own embed and the first 429", l.requests())
			}
			if time.Since(start) > 5*time.Second {
				t.Errorf("took %v", time.Since(start))
			}
		})
	}
}
