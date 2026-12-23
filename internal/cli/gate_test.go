package cli

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/labdrian-ai/memorycard/internal/store"
)

// topicVec makes texts about the same topic word identical to the embedder.
func topicVec(s string) []float32 {
	switch {
	case strings.Contains(s, "limit"):
		return []float32{1, 0, 0}
	case strings.Contains(s, "cache"):
		return []float32{0, 1, 0}
	}
	return []float32{0, 0, 1}
}

func block(items ...string) string {
	var b strings.Builder
	b.WriteString("## Key Learnings\n")
	for _, it := range items {
		b.WriteString("1. " + it + "\n")
	}
	return b.String()
}

const (
	limit16      = "The body limit of one stored memory in this project is 16 KB, no more than that."
	limit16Again = "In this project the limit on the body of one stored memory is 16 KB and no higher."
	limit64      = "The body limit of one stored memory in this project is 64 KB, no more than that."
	limit64Again = "In this project the limit on the body of one stored memory is 64 KB and no higher."
	cacheNote    = "The cache of the search results is dropped whenever any memory is written again."
)

func TestCaptureSkipsANearDuplicateNamesItAndLogsIt(t *testing.T) {
	db := newDB(t)
	f := &fakeOllama{vec: topicVec}
	env := f.start(t)
	runEnv(t, db, env, block(limit16), "capture")

	code, out, errOut := runEnv(t, db, env, block(limit16Again, cacheNote), "capture")
	want := "skipped (near-duplicate of #1): " + strings.TrimSuffix(limit16Again, ".") + "\n" +
		"created #2\n" +
		"captured: 1 saved, 1 skipped (1 near-duplicate)\n"
	if code != 0 || errOut != "" || out != want {
		t.Fatalf("code=%d err=%q\nout  %q\nwant %q", code, errOut, out, want)
	}
	if n := memoriesCount(t, db); n != "2" {
		t.Errorf("memories = %s, want 2", n)
	}
	if n := statsLine(t, db, env, "without embedding: "); n != "0" {
		t.Errorf("without embedding = %s, want 0", n)
	}
	if len(f.calls) != 3 {
		t.Errorf("embed requests = %d, want one per item", len(f.calls))
	}
	events := readEvents(t, db)
	if len(events) != 1 || events[0].tool != "capture" || events[0].project != "p" ||
		events[0].query != limit16Again || len(events[0].ids) != 1 || events[0].ids[0] != 1 {
		t.Fatalf("events = %+v, want one capture event with the item and #1", events)
	}
	s, err := store.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	var score float64
	if err := s.SQL().QueryRow(`select score from events`).Scan(&score); err != nil || score < 0.999 {
		t.Errorf("score = %v (err %v), want 1", score, err)
	}
	// A skip is neither a return nor an opening of the memory it names, and
	// usage lists it with its text, so the gate can be audited.
	_, usage, _ := runEnv(t, db, env, "", "usage")
	for _, want := range []string{
		"memories returned or opened: 0\n",
		"learnings capture skipped: 1\n",
		" near-duplicate of #1 (1.00): " + limit16Again + "\n",
	} {
		if !strings.Contains(usage, want) {
			t.Errorf("usage = %q, want it to hold %q", usage, want)
		}
	}
}

func TestCaptureSavesALearningWithANumberTheSimilarOneLacks(t *testing.T) {
	db := newDB(t)
	env := (&fakeOllama{vec: topicVec}).start(t)
	runEnv(t, db, env, block(limit16), "capture")

	_, out, _ := runEnv(t, db, env, block(limit64), "capture")
	if !strings.HasPrefix(out, "created #2\n") || !strings.HasSuffix(out, "captured: 1 saved, 0 skipped\n") {
		t.Fatalf("a changed number: out = %q", out)
	}
	// Both are as close; the one named is the one that holds the number.
	_, out, _ = runEnv(t, db, env, block(limit64Again), "capture")
	if !strings.HasPrefix(out, "skipped (near-duplicate of #2): ") {
		t.Errorf("a repeat of the newer: out = %q", out)
	}
}

func TestCaptureComparesWithEarlierItemsOfTheSameBlock(t *testing.T) {
	db := newDB(t)
	env := (&fakeOllama{vec: topicVec}).start(t)
	_, out, _ := runEnv(t, db, env, block(limit16, limit16Again), "capture")
	if !strings.Contains(out, "skipped (near-duplicate of #1): ") || !strings.HasSuffix(out, "captured: 1 saved, 1 skipped (1 near-duplicate)\n") {
		t.Errorf("out = %q", out)
	}
}

func TestCaptureComparesWithActiveMemoriesOfAnyTypeOfItsProject(t *testing.T) {
	db := newDB(t)
	env := (&fakeOllama{vec: topicVec}).start(t)
	runEnv(t, db, env, "", "save", "--type", "decision", "--title", "limit", "--body", "16 KB", "--project", "other")
	_, out, _ := runEnv(t, db, env, block(limit16), "capture")
	if !strings.HasPrefix(out, "created #2\n") {
		t.Fatalf("a memory of another project: out = %q", out)
	}
	runEnv(t, db, env, "", "save", "--type", "decision", "--title", "cache", "--body", "dropped on write")
	_, out, _ = runEnv(t, db, env, block(cacheNote), "capture")
	if !strings.HasPrefix(out, "skipped (near-duplicate of #3): ") {
		t.Fatalf("a decision of this project: out = %q", out)
	}

	s, err := store.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.SQL().Exec(`update memories set status='archived' where id=3`); err != nil {
		t.Fatal(err)
	}
	s.Close()
	_, out, _ = runEnv(t, db, env, block(cacheNote), "capture")
	if !strings.HasPrefix(out, "created #4\n") {
		t.Errorf("an archived memory: out = %q", out)
	}
}

func TestCaptureReportsIdenticalContentAsDuplicateNotNearDuplicate(t *testing.T) {
	db := newDB(t)
	env := (&fakeOllama{vec: topicVec}).start(t)
	runEnv(t, db, env, block(limit16), "capture")
	_, out, _ := runEnv(t, db, env, block(limit16), "capture")
	if !strings.HasSuffix(out, "captured: 0 saved, 1 skipped (1 duplicate)\n") {
		t.Errorf("out = %q", out)
	}
	if got := readEvents(t, db); len(got) != 0 {
		t.Errorf("events = %+v, want none", got)
	}
}

func TestCaptureWithoutEmbedderSavesNearDuplicates(t *testing.T) {
	db := newDB(t)
	_, out, _ := run(t, db, block(limit16, limit16Again), "capture")
	if out != "created #1\ncreated #2\ncaptured: 2 saved, 0 skipped\n" {
		t.Errorf("out = %q", out)
	}
}

func TestCaptureNeverEmbedsPrivateText(t *testing.T) {
	db := newDB(t)
	f := &fakeOllama{vec: topicVec}
	env := f.start(t)
	_, out, _ := runEnv(t, db, env, block("The deploy token <private>hunter2</private> is read from the environment on every run."), "capture")
	if !strings.HasSuffix(out, "captured: 1 saved, 0 skipped\n") {
		t.Fatalf("out = %q", out)
	}
	if len(f.calls) != 1 || strings.Contains(strings.Join(f.calls[0], " "), "hunter2") {
		t.Errorf("embed requests = %q, want one without the private text", f.calls)
	}
	if n := statsLine(t, db, env, "without embedding: "); n != "0" {
		t.Errorf("without embedding = %s, want 0", n)
	}
}

// The hook kills capture after 20 s, so an embedder that does not answer must
// not keep the items from being saved.
func TestCaptureSavesWhenTheEmbedderHangs(t *testing.T) {
	old := captureEmbedTimeout
	captureEmbedTimeout = 200 * time.Millisecond
	t.Cleanup(func() { captureEmbedTimeout = old })
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-release }))
	t.Cleanup(srv.Close)
	t.Cleanup(func() { close(release) }) // runs before srv.Close
	env := map[string]string{"MEMORYCARD_EMBED": "on", "MEMORYCARD_OLLAMA_URL": srv.URL}

	db := newDB(t)
	start := time.Now()
	code, out, errOut := runEnv(t, db, env, block(limit16, cacheNote), "capture")
	if took := time.Since(start); took > 5*time.Second {
		t.Errorf("capture took %v", took)
	}
	if code != 0 || errOut != "" || !strings.Contains(out, "warning: near-duplicate check skipped:") ||
		!strings.Contains(out, "warning: embedding pending:") || !strings.HasSuffix(out, "captured: 2 saved, 0 skipped\n") {
		t.Errorf("code=%d out=%q err=%q", code, out, errOut)
	}
}

// The learnings embedded before the time runs out are checked and searchable;
// only the rest are saved unchecked and left pending.
func TestCaptureKeepsWhatWasEmbeddedInTime(t *testing.T) {
	db := newDB(t)
	f := &fakeOllama{vec: topicVec}
	runEnv(t, db, f.start(t), block(limit16), "capture")

	old := captureEmbedTimeout
	captureEmbedTimeout = 300 * time.Millisecond
	t.Cleanup(func() { captureEmbedTimeout = old })
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct{ Input []string }
		json.NewDecoder(r.Body).Decode(&req)
		if strings.Contains(req.Input[0], "lighthouse") {
			<-release
			return
		}
		json.NewEncoder(w).Encode(map[string]any{"embeddings": [][]float32{topicVec(req.Input[0])}})
	}))
	t.Cleanup(srv.Close)
	t.Cleanup(func() { close(release) }) // runs before srv.Close
	env := map[string]string{"MEMORYCARD_EMBED": "on", "MEMORYCARD_OLLAMA_URL": srv.URL}

	slow := "The lighthouse sentence is the one whose embedding never comes back in time here."
	code, out, errOut := runEnv(t, db, env, block(limit16Again, cacheNote, slow), "capture")
	if code != 0 || errOut != "" || !strings.HasPrefix(out, "skipped (near-duplicate of #1): ") ||
		!strings.Contains(out, "warning: near-duplicate check skipped: 1 of 3 not embedded: ") ||
		!strings.HasSuffix(out, "captured: 2 saved, 1 skipped (1 near-duplicate)\n") {
		t.Errorf("code=%d out=%q err=%q", code, out, errOut)
	}
	if n := statsLine(t, db, env, "without embedding: "); n != "1" {
		t.Errorf("without embedding = %s, want only the slow one", n)
	}
}

func TestCaptureSavesANearDuplicateItCannotLog(t *testing.T) {
	db := newDB(t)
	env := (&fakeOllama{vec: topicVec}).start(t)
	runEnv(t, db, env, block(limit16), "capture")
	s, err := store.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.SQL().Exec(`create trigger no_log before insert on events begin select raise(abort, 'no log'); end`); err != nil {
		t.Fatal(err)
	}
	s.Close()

	code, out, errOut := runEnv(t, db, env, block(limit16Again), "capture")
	if code != 0 || !strings.Contains(errOut, "usage log:") || !strings.HasPrefix(out, "created #2\n") ||
		!strings.HasSuffix(out, "captured: 1 saved, 0 skipped\n") {
		t.Errorf("code=%d out=%q err=%q", code, out, errOut)
	}
	if n := statsLine(t, db, env, "without embedding: "); n != "0" {
		t.Errorf("without embedding = %s, want 0", n)
	}
}
