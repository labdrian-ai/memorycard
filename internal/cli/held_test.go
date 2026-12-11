package cli

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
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

func destinations(t *testing.T, db string) (rows int, maxID int64) {
	t.Helper()
	d, err := store.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	if err := d.SQL().QueryRow(`select count(*), coalesce(max(max_id), 0) from embed_destinations`).Scan(&rows, &maxID); err != nil {
		t.Fatal(err)
	}
	return rows, maxID
}

func noKey(t *testing.T, outs ...string) {
	t.Helper()
	for _, o := range outs {
		if strings.Contains(o, secretKey) {
			t.Errorf("the key is in %q", o)
		}
	}
}

func TestEmbedHoldsWhatWasStoredAndSendStoredSendsIt(t *testing.T) {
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
	if rows, id := destinations(t, db); rows != 1 || id != 3 {
		t.Errorf("records = %d, recorded id = %d, want 1 and 3", rows, id)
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
	// The store is empty when the hosted embedder is first used: it records 0.
	if code, _, e := runEnv(t, db, env, "", "stats"); code != 0 {
		t.Fatal(e)
	}
	run(t, db, "", "save", "--title", "delta title", "--body", "delta body", "--defer-embed")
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
	if rows, _ := destinations(t, db); rows != 0 {
		t.Errorf("ollama wrote %d records", rows)
	}
}

func TestLoopbackURLHoldsNothingAndWritesNoRecord(t *testing.T) {
	db := threeStored(t)
	srv := &textsServer{}
	env := srv.start(t) // openai at a loopback URL: not hosted
	code, out, errOut := runEnv(t, db, env, "", "embed")
	if code != 0 || out != "embedded 3\n" {
		t.Fatalf("code=%d out=%q err=%q", code, out, errOut)
	}
	if rows, _ := destinations(t, db); rows != 0 {
		t.Errorf("a loopback URL wrote %d records", rows)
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

func TestAMemoryEditedAfterTheRecordWhoseEmbeddingFailedIsSentByEmbed(t *testing.T) {
	hostedByStandIn(t)
	db := threeStored(t)
	run(t, db, "", "save", "--title", "keyed", "--body", "first", "--topic", "k")
	srv := &textsServer{}
	env := srv.start(t)
	if code, _, e := runEnv(t, db, env, "", "embed"); code != 0 { // records the destination
		t.Fatal(e)
	}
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
	if strings.Contains(got, "bravo") || strings.Contains(got, "charlie") || strings.Contains(got, "first") {
		t.Errorf("held memories were sent: %q", got)
	}
}

func TestWhenTheRecordCannotBeWrittenNothingStoredIsSent(t *testing.T) {
	hostedByStandIn(t)
	db := threeStored(t)
	srv := &textsServer{}
	env := srv.start(t)
	d, err := store.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.SQL().ExecContext(context.Background(), `drop table embed_destinations`); err != nil {
		t.Fatal(err)
	}
	d.Close()
	for _, args := range [][]string{{"embed"}, {"embed", "--send-stored"}} {
		if code, _, errOut := runEnv(t, db, env, "", args...); code == 0 || !strings.Contains(errOut, "cannot record") {
			t.Errorf("%v: code=%d err=%q, want a failure that says the record cannot be written", args, code, errOut)
		}
	}
	if code, _, _ := runEnv(t, db, env, oneLearning, "capture"); code != 0 {
		t.Error("capture must still exit 0")
	}
	// The query goes out as it is, so it is not one of the stored words.
	if code, out, _ := runEnv(t, db, env, "", "search", "title"); code != 0 || !strings.Contains(out, "bravo") {
		t.Errorf("search by text: code=%d out=%q", code, out)
	}
	got := srv.sent()
	for _, w := range []string{"alpha", "bravo", "charlie"} {
		if strings.Contains(got, w) {
			t.Errorf("%s was sent with no record: %q", w, got)
		}
	}
}
