package cli

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const oneLearning = "## Key Learnings\n1. The only learning of this block is a standalone sentence long enough to keep.\n"

// pendingStore holds, without vectors, memory #1 superseded by #2, and #3.
func pendingStore(t *testing.T) string {
	t.Helper()
	db := newDB(t)
	run(t, db, "", "save", "--title", "replaced", "--body", "no longer true")
	run(t, db, "", "save", "--title", "older", "--body", "pending", "--supersedes", "1")
	run(t, db, "", "save", "--title", "newer", "--body", "pending too")
	return db
}

func TestSessionIngestAndCaptureCatchUpPendingMemories(t *testing.T) {
	for name, c := range map[string]struct {
		own string // text of the command's own memory
		do  func(t *testing.T, db string, env map[string]string) (int, string, string)
	}{
		"session ingest": {"Do the thing.", func(t *testing.T, db string, env map[string]string) (int, string, string) {
			return ingest(t, db, env, hook(t, nil))
		}},
		"capture": {"The only learning", func(t *testing.T, db string, env map[string]string) (int, string, string) {
			return runEnv(t, db, env, oneLearning, "capture")
		}},
	} {
		t.Run(name, func(t *testing.T) {
			db := pendingStore(t)
			f := &fakeOllama{vec: func(string) []float32 { return []float32{1, 0, 0} }}
			env := f.start(t)
			if code, _, errOut := c.do(t, db, env); code != 0 || errOut != "" {
				t.Fatalf("code=%d err=%q", code, errOut)
			}
			// Its own memory first, then the active pending ones, newest first,
			// one per request; the superseded one is left alone.
			want := []string{c.own, "newer\n", "older\n"}
			if len(f.calls) != len(want) {
				t.Fatalf("embed requests = %q, want %d", f.calls, len(want))
			}
			for i, w := range want {
				if len(f.calls[i]) != 1 || !strings.Contains(f.calls[i][0], w) {
					t.Errorf("request %d = %q, want one text with %q", i, f.calls[i], w)
				}
			}
			if n := statsLine(t, db, env, "without embedding: "); n != "1" {
				t.Errorf("without embedding = %s, want only the superseded one", n)
			}
		})
	}
}

func TestCatchUpEndsAtTheLimit(t *testing.T) {
	old := captureEmbedTimeout
	captureEmbedTimeout = 500 * time.Millisecond
	t.Cleanup(func() { captureEmbedTimeout = old })

	// Answers for the command's own memory and for "newer", then hangs.
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct{ Input []string }
		json.NewDecoder(r.Body).Decode(&req)
		if len(req.Input) != 1 || strings.HasPrefix(req.Input[0], "older\n") {
			<-release
			return
		}
		json.NewEncoder(w).Encode(map[string]any{"embeddings": [][]float32{{1, 0, 0}}})
	}))
	t.Cleanup(srv.Close)
	t.Cleanup(func() { close(release) })
	env := map[string]string{"MEMORYCARD_EMBED": "on", "MEMORYCARD_OLLAMA_URL": srv.URL}

	db := pendingStore(t)
	began := time.Now()
	code, out, errOut := runEnv(t, db, env, oneLearning, "capture")
	if took := time.Since(began); took > 5*time.Second {
		t.Errorf("capture took %s", took)
	}
	if code != 0 || errOut != "" || out != "created #4\ncaptured: 1 saved, 0 skipped\n" {
		t.Fatalf("code=%d out=%q err=%q", code, out, errOut)
	}
	// Left: "older", which the limit cut off, and the superseded one.
	if n := statsLine(t, db, env, "without embedding: "); n != "2" {
		t.Errorf("without embedding = %s, want 2", n)
	}
}

// rejecting answers every embed request except those holding a rejected text.
func rejecting(t *testing.T, reject func(string) bool) map[string]string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct{ Input []string }
		json.NewDecoder(r.Body).Decode(&req)
		vecs := make([][]float32, len(req.Input))
		for i, in := range req.Input {
			if reject(in) {
				http.Error(w, "rejected", http.StatusInternalServerError)
				return
			}
			vecs[i] = []float32{1, 0, 0}
		}
		json.NewEncoder(w).Encode(map[string]any{"embeddings": vecs})
	}))
	t.Cleanup(srv.Close)
	return map[string]string{"MEMORYCARD_EMBED": "on", "MEMORYCARD_OLLAMA_URL": srv.URL}
}

func TestCatchUpPassesOverAMemoryTheEmbedderRejects(t *testing.T) {
	env := rejecting(t, func(text string) bool { return strings.HasPrefix(text, "newer\n") })
	db := pendingStore(t)
	if code, _, errOut := runEnv(t, db, env, oneLearning, "capture"); code != 0 || errOut != "" {
		t.Fatalf("code=%d err=%q", code, errOut)
	}
	// Left: "newer", rejected, and the superseded one.
	if n := statsLine(t, db, env, "without embedding: "); n != "2" {
		t.Errorf("without embedding = %s, want 2: the older one has to be reached", n)
	}
}

// A first window must not wait for, or be lost with, a further chunk of another
// memory in the same batch.
func TestEmbedFailingOnAFurtherChunkHasEveryFirstWindowStored(t *testing.T) {
	db := newDB(t)
	run(t, db, "", "save", "--title", "long one", "--body", "HEAD "+strings.Repeat("word ", 1000))
	run(t, db, "", "save", "--title", "long two", "--body", "HEAD "+strings.Repeat("term ", 1000))
	run(t, db, "", "save", "--title", "short", "--body", "HEAD only")
	env := rejecting(t, func(text string) bool { return !strings.Contains(text, "\nHEAD") })
	// With 2 per batch, the short memory is alone with a long one's chunks.
	if code, _, errOut := runEnv(t, db, env, "", "embed", "--limit", "2"); code == 0 {
		t.Fatalf("embed succeeded with rejected chunks, err=%q", errOut)
	}
	if n := statsLine(t, db, env, "without embedding: "); n != "0" {
		t.Errorf("without embedding = %s, want 0", n)
	}
}
