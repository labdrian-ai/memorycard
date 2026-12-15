package memory

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/labdrian-ai/memorycard/internal/embed"
)

// Obviously fake credentials: a PEM block longer than one window, an sk- token
// that straddles the cut of the first window, and a NAME=value pair.
var (
	fakePEMLines = func() string {
		var b strings.Builder
		for i := 0; i < 120; i++ {
			fmt.Fprintf(&b, "FAKEPEMLINE%03dZZZZZZZZ\n", i)
		}
		return b.String()
	}()
	fakePEM   = "-----BEGIN FAKE PRIVATE KEY-----\n" + fakePEMLines + "-----END FAKE PRIVATE KEY-----"
	fakeSK    = "sk-FAKESKTOKEN0123456789ABCDEF"
	fakeAssig = "API_TOKEN=FAKEASSIGNVALUE777"

	// What must never be sent to a hosted provider: pieces of each credential,
	// from its start, middle and end.
	credFragments = []string{
		"FAKEPEMLINE000", "FAKEPEMLINE060", "FAKEPEMLINE119", "END FAKE PRIVATE",
		"sk-FAKESK", "FAKESKTOKEN", "ABCDEF", "FAKEASSIGNVALUE777",
	}
)

// hostedMemories are the memories of the tests: Title, Body.
func hostedMemories() [][2]string {
	return [][2]string{
		{"pem memory", strings.Repeat("word ", 200) + fakePEM + " pemtail"},
		{"token memory", strings.Repeat("word ", 298) + " " + fakeSK + " " + strings.Repeat("more ", 100) + "sktail"},
		{"assign memory", "settings: " + fakeAssig + " assigntail"},
	}
}

// recordingServer answers like the OpenAI and the ollama embedding APIs, with
// one vector per input, and records the raw request bodies.
type recordingServer struct {
	*httptest.Server
	bodies []string
}

func newRecordingServer() *recordingServer {
	rs := &recordingServer{}
	rs.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		rs.bodies = append(rs.bodies, string(raw))
		var q struct {
			Input []string `json:"input"`
		}
		json.Unmarshal(raw, &q)
		vec := []float32{1, 0, 0}
		if strings.HasSuffix(r.URL.Path, "/api/embed") {
			var out [][]float32
			for range q.Input {
				out = append(out, vec)
			}
			json.NewEncoder(w).Encode(map[string]any{"embeddings": out})
			return
		}
		var data []map[string]any
		for i := range q.Input {
			data = append(data, map[string]any{"index": i, "embedding": vec})
		}
		json.NewEncoder(w).Encode(map[string]any{"data": data})
	}))
	return rs
}

type toServer struct{ target *url.URL }

func (t toServer) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.URL.Scheme, r.URL.Host = t.target.Scheme, t.target.Host
	return http.DefaultTransport.RoundTrip(r)
}

// hostedClient is a real OpenAI client at a remote URL whose requests all go
// to rs.
func hostedClient(t *testing.T, rs *recordingServer) embed.Embedder {
	t.Helper()
	e, err := embed.Config{Provider: "openai", Model: "m", URL: "http://embed.example/v1", APIKey: "FAKE-API-KEY-0000"}.New()
	if err != nil {
		t.Fatal(err)
	}
	target, _ := url.Parse(rs.URL)
	e.(*embed.OpenAI).HTTP.Transport = toServer{target}
	if !embed.Hosted(e) {
		t.Fatal("the client should be hosted")
	}
	return e
}

func savedMemories(t *testing.T, s *Service) []int64 {
	var ids []int64
	for _, m := range hostedMemories() {
		ids = append(ids, save(t, s, SaveInput{Project: "p", Title: m[0], Body: m[1]}).ID)
	}
	return ids
}

// exercise runs every path that embeds, each on a store of its own.
func exercise(t *testing.T, emb embed.Embedder) {
	t.Helper()
	ctx := context.Background()
	// Save indexes at once.
	s := newSvc(t)
	s.SetEmbedder(emb)
	savedMemories(t, s)
	// EmbedPending, two passes and then until nothing is left.
	s = newSvc(t)
	savedMemories(t, s)
	s.SetEmbedder(emb)
	for i := 0; ; i++ {
		n, err := s.EmbedPending(ctx, 10)
		if err != nil {
			t.Fatal(err)
		}
		if n == 0 {
			break
		}
		if i > 10 {
			t.Fatal("EmbedPending does not reach 0")
		}
	}
	// EmbedMemories and EmbedFirstWindows (then the rest).
	for _, first := range []bool{false, true} {
		s = newSvc(t)
		ids := savedMemories(t, s)
		s.SetEmbedder(emb)
		var err error
		if first {
			_, err = s.EmbedFirstWindows(ctx, ids)
		} else {
			_, err = s.EmbedMemories(ctx, ids)
		}
		if err != nil {
			t.Fatal(err)
		}
		if _, err := s.EmbedPending(ctx, 10); err != nil {
			t.Fatal(err)
		}
		// Search by meaning, with a credential in the query.
		if _, err := s.Search(ctx, SearchInput{Project: "p", Query: "where is " + fakeSK + " " + fakeAssig}); err != nil {
			t.Fatal(err)
		}
	}
	// EmbedInputs, then a deferred save that stores its vectors.
	s = newSvc(t)
	s.SetEmbedder(emb)
	var ins []SaveInput
	for _, m := range hostedMemories() {
		ins = append(ins, SaveInput{Project: "p", Title: m[0], Body: m[1], DeferEmbed: true})
	}
	if err := s.EmbedInputs(ctx, ins); err != nil {
		t.Fatal(err)
	}
	for _, in := range ins {
		save(t, s, in)
	}
}

// storedBodiesAreWhole checks that a save embedded by emb stores the text as
// it was given.
func storedBodiesAreWhole(t *testing.T, emb embed.Embedder) {
	t.Helper()
	s := newSvc(t)
	s.SetEmbedder(emb)
	ids := savedMemories(t, s)
	if n := count(t, s, `select count(*) from vectors`); n != len(ids) {
		t.Fatalf("vectors = %d, want %d", n, len(ids))
	}
	for i, id := range ids {
		var body string
		if err := s.db.SQL().QueryRow(`select body from memories where id=?`, id).Scan(&body); err != nil {
			t.Fatal(err)
		}
		if body != hostedMemories()[i][1] {
			t.Errorf("memory %d: stored body changed", id)
		}
	}
}

func TestHostedEmbedderGetsNoCredential(t *testing.T) {
	rs := newRecordingServer()
	defer rs.Close()
	emb := hostedClient(t, rs)
	exercise(t, emb)
	all := strings.Join(rs.bodies, "\n")
	if len(rs.bodies) == 0 {
		t.Fatal("nothing was sent")
	}
	for _, f := range credFragments {
		if strings.Contains(all, f) {
			t.Errorf("a request holds the credential fragment %q", f)
		}
	}
	for _, rest := range []string{"pemtail", "sktail", "assigntail", "pem memory", "[REDACTED]"} {
		if !strings.Contains(all, rest) {
			t.Errorf("the rest of the text %q was not sent", rest)
		}
	}
	storedBodiesAreWhole(t, emb)
}

func TestOllamaGetsTheTextAsItIs(t *testing.T) {
	rs := newRecordingServer()
	defer rs.Close()
	exercise(t, embed.NewOllama(rs.URL, "m"))
	all := strings.Join(rs.bodies, "\n")
	for _, f := range []string{"FAKEPEMLINE060", "FAKEPEMLINE119", "sk-FAKESKTOKEN0123456789ABCDEF", "FAKEASSIGNVALUE777"} {
		if !strings.Contains(all, f) {
			t.Errorf("ollama did not get %q as it is", f)
		}
	}
	if strings.Contains(all, "[REDACTED]") {
		t.Error("ollama text was redacted")
	}
}

// A credential may be whole in the memory and yet match no pattern in the
// title or in the body alone.
func TestHostedWindowsRedactAcrossTitleAndBody(t *testing.T) {
	rs := newRecordingServer()
	defer rs.Close()
	s := newSvc(t)
	s.SetEmbedder(hostedClient(t, rs))
	for name, c := range map[string]struct{ title, body, leak, title0, rest string }{
		"key header in the title": {
			"old key -----BEGIN FAKE PRIVATE KEY-----", fakePEMLines + "-----END FAKE PRIVATE KEY-----\nafter the key",
			"FAKEPEMLINE", "old key [REDACTED]", "after the key"},
		"title cut inside a quoted value": {
			`The database uses "password": "correct...`, `The database uses "password": "correct horse battery" in config.`,
			"correct", `The database uses "password": "[REDACTED]`, "in config."},
		"title cut inside a URL": {
			"clone https://deploy:FAKEpa", "clone https://deploy:FAKEpassword@host.example/x and build",
			"FAKEpa", "clone https://deploy:[REDACTED]", "@host.example/x and build"},
		"title cut inside a token": {
			"rotate sk-FAKESK", "rotate " + fakeSK + " soon",
			"FAKESK", "rotate [REDACTED]", "soon"},
		"title that ends as the name of a value": {
			"STAGING SECRETS:", "DB_PASSWORD: FAKEhunter2\nand the rest",
			"FAKEhunter2", "STAGING SECRETS:", "and the rest"},
		"same, with a quoted value": {
			"STAGING SECRETS:", "password: \"FAKE horse battery\"\nand the rest",
			"horse", "STAGING SECRETS:", "and the rest"},
		"title cut inside a private block": {
			"deploy notes <private>FAKEprivate is the", "deploy notes [REDACTED] and then restart",
			"FAKEprivate", "deploy notes [REDACTED]", "and then restart"},
		"title that repeats a whole first line": {
			"plain title", "plain title\nwith " + fakeAssig + " set",
			"FAKEASSIGN", "plain title", "set"},
		"title cut where no credential is": {
			"a long plain...", "a long plain sentence, then " + fakeAssig + " set",
			"FAKEASSIGN", "a long plain...", "a long plain sentence, then API_TOKEN=[REDACTED] set"},
	} {
		t.Run(name, func(t *testing.T) {
			ws := s.windows(c.title, c.body)
			all := strings.Join(ws, "\n")
			if strings.Contains(all, c.leak) {
				t.Errorf("%q is in what is sent: %q", c.leak, all)
			}
			if !strings.HasPrefix(ws[0], c.title0+"\n") {
				t.Errorf("first window = %q, want the title %q", ws[0], c.title0)
			}
			if !strings.Contains(all, c.rest) {
				t.Errorf("%q is missing from what is sent: %q", c.rest, all)
			}
		})
	}
}

// EmbedPending picks the memories that need further chunks by their stored
// length, so a body of one window stays one when the marker makes it longer.
func TestHostedBodyThatGrowsStaysOneWindow(t *testing.T) {
	rs := newRecordingServer()
	defer rs.Close()
	s := newSvc(t)
	s.SetEmbedder(hostedClient(t, rs))
	body := strings.Repeat("x", EmbedBodyRunes-20) + " token=ab growntail"
	ws := s.windows("T", body)
	if len(ws) != 1 || !strings.HasSuffix(ws[0], "token=[REDACTED] growntail") {
		t.Errorf("windows = %d, last ends %q; want one with the whole body", len(ws), ws[len(ws)-1][max(0, len(ws[len(ws)-1])-40):])
	}
}

func TestHostedQueryIsSentRedacted(t *testing.T) {
	rs := newRecordingServer()
	defer rs.Close()
	s := newSvc(t)
	savedMemories(t, s)
	s.SetEmbedder(hostedClient(t, rs))
	if _, err := s.Search(context.Background(), SearchInput{Project: "p", Query: "where is " + fakeAssig + " used"}); err != nil {
		t.Fatal(err)
	}
	if all := strings.Join(rs.bodies, "\n"); !strings.Contains(all, "where is API_TOKEN=[REDACTED] used") {
		t.Errorf("requests = %q, want the redacted query", all)
	}
}
