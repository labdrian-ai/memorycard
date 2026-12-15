package cli

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/labdrian-ai/memorycard/internal/embed"
	"github.com/labdrian-ai/memorycard/internal/store"
)

const (
	standInHost = "stand-in.example:8443"
	secretKey   = "SECRETKEY-0123456789abcdef"
)

// standIn makes the embedder it wraps count as hosted at standInHost. The
// httptest servers listen on loopback, so by URL they never are.
type standIn struct{ embed.Embedder }

func (standIn) Hosted() bool { return true }
func (standIn) Host() string { return standInHost }

func hostedByStandIn(t *testing.T) {
	t.Helper()
	wrapEmbedder = func(e embed.Embedder) embed.Embedder { return standIn{e} }
	t.Cleanup(func() { wrapEmbedder = nil })
}

// textsServer is an OpenAI-style embeddings server that records the texts of
// every request, and what the command had printed when the first one came.
type textsServer struct {
	mu       sync.Mutex
	requests [][]string
	atFirst  string
	printed  func() string
	fail     bool
}

func (s *textsServer) start(t *testing.T) map[string]string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct{ Input []string }
		json.NewDecoder(r.Body).Decode(&req)
		s.mu.Lock()
		if len(s.requests) == 0 && s.printed != nil {
			s.atFirst = s.printed()
		}
		s.requests = append(s.requests, req.Input)
		fail := s.fail
		s.mu.Unlock()
		if fail {
			http.Error(w, "down", http.StatusInternalServerError)
			return
		}
		var data []map[string]any
		for i := range req.Input {
			data = append(data, map[string]any{"index": i, "embedding": []float32{1, 0, 0}})
		}
		json.NewEncoder(w).Encode(map[string]any{"data": data})
	}))
	t.Cleanup(srv.Close)
	return map[string]string{"MEMORYCARD_EMBED": "", "MEMORYCARD_EMBED_PROVIDER": "openai", "MEMORYCARD_EMBED_MODEL": "m",
		"MEMORYCARD_EMBED_URL": srv.URL, "MEMORYCARD_EMBED_API_KEY": secretKey}
}

func (s *textsServer) sent() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	var b strings.Builder
	for _, r := range s.requests {
		b.WriteString(strings.Join(r, "\n") + "\n")
	}
	return b.String()
}

// threeStored saves three memories with the embedder off.
func threeStored(t *testing.T) string {
	t.Helper()
	db := newDB(t)
	for _, w := range []string{"alpha", "bravo", "charlie"} {
		if code, _, e := run(t, db, "", "save", "--title", w+" title", "--body", w+" body"); code != 0 {
			t.Fatalf("save: %q", e)
		}
	}
	return db
}

// marked is how many memories carry a mark.
func marked(t *testing.T, db string) int {
	t.Helper()
	d, err := store.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	var n int
	if err := d.SQL().QueryRow(`select count(*) from embed_marks`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func noKey(t *testing.T, outs ...string) {
	t.Helper()
	for _, o := range outs {
		if strings.Contains(o, secretKey) {
			t.Errorf("the key is in %q", o)
		}
	}
}

func TestEmbedHoldsWhatWasStoredWithoutTheProviderAndSendStoredSendsIt(t *testing.T) {
	hostedByStandIn(t)
	db := threeStored(t)
	srv := &textsServer{}
	env := srv.start(t)

	code, out, errOut := runEnv(t, db, env, "", "embed")
	if code != 0 || !strings.Contains(out, "embedded 0") {
		t.Fatalf("code=%d out=%q err=%q", code, out, errOut)
	}
	for _, want := range []string{"3 memories", "held", "memorycard embed --send-stored"} {
		if !strings.Contains(out, want) {
			t.Errorf("plain embed output lacks %q: %q", want, out)
		}
	}
	if got := srv.sent(); got != "" {
		t.Fatalf("plain embed sent %q", got)
	}
	if n := marked(t, db); n != 0 {
		t.Errorf("marks = %d, want 0: embed marks nothing", n)
	}
	noKey(t, out, errOut)

	// With the flag: what it prints comes before the first request.
	var mu sync.Mutex
	var printed strings.Builder
	srv.printed = func() string { mu.Lock(); defer mu.Unlock(); return printed.String() }
	w := writerFunc(func(p []byte) (int, error) { mu.Lock(); defer mu.Unlock(); return printed.Write(p) })
	env2 := map[string]string{"MEMORYCARD_DB": db, "MEMORYCARD_PROJECT": "p"}
	for k, v := range env {
		env2[k] = v
	}
	var errBuf strings.Builder
	code = Run([]string{"embed", "--send-stored"}, strings.NewReader(""), w, &errBuf, func(k string) string { return env2[k] })
	if code != 0 {
		t.Fatalf("code=%d err=%q", code, errBuf.String())
	}
	for _, want := range []string{"3", "openai:m", standInHost} {
		if !strings.Contains(srv.atFirst, want) {
			t.Errorf("before the first request it had printed %q, lacks %q", srv.atFirst, want)
		}
	}
	for _, w := range []string{"alpha", "bravo", "charlie"} {
		if !strings.Contains(srv.sent(), w) {
			t.Errorf("%s was not sent with --send-stored", w)
		}
	}
	noKey(t, printed.String(), errBuf.String(), srv.atFirst)

	// Nothing is held now: plain embed says nothing about it.
	_, out, _ = runEnv(t, db, env, "", "embed")
	if strings.Contains(out, "held") {
		t.Errorf("embed after sending: %q", out)
	}
}

type writerFunc func(p []byte) (int, error)

func (f writerFunc) Write(p []byte) (int, error) { return f(p) }

var _ io.Writer = writerFunc(nil)

func TestSendStoredWithNothingHeldIsPlainEmbed(t *testing.T) {
	hostedByStandIn(t)
	db := newDB(t)
	srv := &textsServer{}
	env := srv.start(t)
	// Saved with the provider configured: marked, so not held.
	if code, _, e := runEnv(t, db, env, "", "save", "--title", "delta title", "--body", "delta body", "--defer-embed"); code != 0 {
		t.Fatal(e)
	}
	code, out, _ := runEnv(t, db, env, "", "embed", "--send-stored")
	if code != 0 || out != "embedded 1\n" || !strings.Contains(srv.sent(), "delta") {
		t.Errorf("code=%d out=%q sent=%q", code, out, srv.sent())
	}
}

func TestSendStoredWithoutAHostedEmbedderIsPlainEmbed(t *testing.T) {
	db := threeStored(t)
	f := &fakeOllama{vec: func(string) []float32 { return []float32{1, 0, 0} }}
	env := f.start(t)
	code, out, errOut := runEnv(t, db, env, "", "embed", "--send-stored")
	if code != 0 || out != "embedded 3\n" {
		t.Errorf("code=%d out=%q err=%q", code, out, errOut)
	}
	if n := marked(t, db); n != 0 {
		t.Errorf("ollama wrote %d marks", n)
	}
}

func TestLoopbackURLHoldsNothingAndMarksNothing(t *testing.T) {
	db := threeStored(t)
	srv := &textsServer{}
	env := srv.start(t) // openai at a loopback URL: not hosted
	code, out, errOut := runEnv(t, db, env, "", "embed")
	if code != 0 || out != "embedded 3\n" {
		t.Fatalf("code=%d out=%q err=%q", code, out, errOut)
	}
	if code, _, e := runEnv(t, db, env, "", "save", "--title", "delta title", "--body", "delta body"); code != 0 {
		t.Fatalf("save: %q", e)
	}
	if n := marked(t, db); n != 0 {
		t.Errorf("a loopback URL wrote %d marks", n)
	}
	_, out, _ = runEnv(t, db, env, "", "stats")
	if strings.Contains(out, "held") || strings.Contains(out, "sends memory text") {
		t.Errorf("stats of a store that is not hosted: %q", out)
	}
}

func TestStatsKeepsItsOutputWhenNotHosted(t *testing.T) {
	db := threeStored(t)
	_, out, _ := run(t, db, "", "stats")
	want := "db: " + db + "\nmemories: 3\nactive: 3\nsuperseded: 0\narchived: 0\nwithout embedding: 3\nembedder: off\n"
	if out != want {
		t.Errorf("stats = %q, want %q", out, want)
	}
}

func TestStatsShowsTheHostAndTheHeldCount(t *testing.T) {
	hostedByStandIn(t)
	db := threeStored(t)
	srv := &textsServer{}
	env := srv.start(t)
	code, out, errOut := runEnv(t, db, env, "", "stats")
	if code != 0 {
		t.Fatalf("code=%d err=%q", code, errOut)
	}
	for _, want := range []string{"embedder: openai:m\n", standInHost, "held: 3\n"} {
		if !strings.Contains(out, want) {
			t.Errorf("stats lacks %q: %q", want, out)
		}
	}
	noKey(t, out, errOut)
}

func TestCatchUpOfCaptureAndSessionIngestLeavesStoredMemoriesHeld(t *testing.T) {
	hostedByStandIn(t)
	for name, c := range map[string]struct {
		own string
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
			db := threeStored(t)
			srv := &textsServer{}
			env := srv.start(t)
			if code, _, errOut := c.do(t, db, env); code != 0 {
				t.Fatalf("code=%d err=%q", code, errOut)
			}
			got := srv.sent()
			if !strings.Contains(got, c.own) {
				t.Errorf("its own memory was not sent: %q", got)
			}
			for _, w := range []string{"alpha", "bravo", "charlie"} {
				if strings.Contains(got, w) {
					t.Errorf("%s was stored before and was sent", w)
				}
			}
			if n := statsLine(t, db, env, "held: "); n != "3" {
				t.Errorf("held = %s, want 3", n)
			}
			// Sent with the flag.
			if code, _, e := runEnv(t, db, env, "", "embed", "--send-stored"); code != 0 {
				t.Fatal(e)
			}
			if !strings.Contains(srv.sent(), "bravo") {
				t.Error("--send-stored did not send them")
			}
		})
	}
}

func TestAMemoryEditedWithTheProviderWhoseEmbeddingFailedIsSentByEmbed(t *testing.T) {
	hostedByStandIn(t)
	db := threeStored(t)
	run(t, db, "", "save", "--title", "keyed", "--body", "first", "--topic", "k")
	srv := &textsServer{}
	env := srv.start(t)
	srv.fail = true
	if code, _, _ := runEnv(t, db, env, "", "save", "--title", "keyed", "--body", "second", "--topic", "k"); code != 0 {
		t.Fatal("save failed")
	}
	srv.mu.Lock()
	srv.fail = false
	srv.requests = nil
	srv.mu.Unlock()
	code, out, _ := runEnv(t, db, env, "", "embed")
	if code != 0 {
		t.Fatalf("code=%d out=%q", code, out)
	}
	got := srv.sent()
	if !strings.Contains(got, "second") {
		t.Errorf("the edited memory was not sent: %q", got)
	}
	for _, w := range []string{"alpha", "bravo", "charlie", "first"} {
		if strings.Contains(got, w) {
			t.Errorf("a held memory (%s) was sent: %q", w, got)
		}
	}
}

func TestWhatOllamaSavedBetweenTwoHostedUsesIsHeld(t *testing.T) {
	hostedByStandIn(t)
	db := newDB(t)
	srv := &textsServer{}
	env := srv.start(t)
	runEnv(t, db, env, "", "save", "--title", "alpha title", "--body", "alpha body")
	run(t, db, "", "save", "--title", "bravo title", "--body", "bravo body") // embedder off
	code, out, _ := runEnv(t, db, env, "", "embed")
	if code != 0 || !strings.Contains(out, "held: 1 memories") {
		t.Errorf("code=%d out=%q", code, out)
	}
	if strings.Contains(srv.sent(), "bravo") {
		t.Errorf("sent %q", srv.sent())
	}
}

func TestAnUnchangedSessionSummaryOfAHeldMemoryIsNotSent(t *testing.T) {
	hostedByStandIn(t)
	db := newDB(t)
	srv := &textsServer{}
	env := srv.start(t)
	// A transcript with a time keeps the summary's date line the same in both
	// ingests; without one it is the time of the ingest.
	transcript := filepath.Join(t.TempDir(), "transcript.jsonl")
	if err := os.WriteFile(transcript, []byte(`{"timestamp":"2026-01-02T03:04:05Z"}`+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	event := hook(t, map[string]any{"transcript_path": transcript})
	if code, _, e := ingest(t, db, nil, event); code != 0 { // embedder off: held afterwards
		t.Fatal(e)
	}
	if code, _, e := ingest(t, db, env, event); code != 0 {
		t.Fatal(e)
	}
	if got := srv.sent(); got != "" {
		t.Errorf("an unchanged held summary was sent: %q", got)
	}
	if n := statsLine(t, db, env, "held: "); n != "1" {
		t.Errorf("held = %s, want 1", n)
	}
}

func TestImportedMemoriesAreHeldAndTheImportSaysSo(t *testing.T) {
	hostedByStandIn(t)
	db, src := newDB(t), fakeEngramDB(t)
	srv := &textsServer{}
	env := srv.start(t)
	code, out, errOut := runEnv(t, db, env, "", "import", "engram", src)
	if code != 0 {
		t.Fatalf("code=%d err=%q", code, errOut)
	}
	for _, want := range []string{"imported: 2", "1 held", standInHost, // one of the two is superseded, and not sent
		"memorycard embed --send-stored"} {
		if !strings.Contains(out, want) {
			t.Errorf("import output lacks %q: %q", want, out)
		}
	}
	if strings.Contains(out, "run `memorycard embed` to index") {
		t.Errorf("import suggests a plain embed for held memories: %q", out)
	}
	noKey(t, out, errOut)
	if code, _, _ := runEnv(t, db, env, "", "embed"); code != 0 || srv.sent() != "" {
		t.Errorf("embed sent %q", srv.sent())
	}
	if n := marked(t, db); n != 0 {
		t.Errorf("marks = %d, want 0", n)
	}
}
