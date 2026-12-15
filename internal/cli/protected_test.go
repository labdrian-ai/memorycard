package cli

import (
	"strings"
	"testing"

	"github.com/labdrian-ai/memorycard/internal/embed"
	"github.com/labdrian-ai/memorycard/internal/store"
)

// vectorModels are the distinct models of the stored vectors, comma separated.
func vectorModels(t *testing.T, db string) string {
	t.Helper()
	d, err := store.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	var m string
	if err := d.SQL().QueryRow(`select coalesce(group_concat(model), '') from (select distinct model from vectors order by model)`).Scan(&m); err != nil {
		t.Fatal(err)
	}
	return m
}

// markAll gives every memory the mark of the stand-in's destination for openai:m.
func markAll(t *testing.T, db string) {
	t.Helper()
	d, err := store.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	if _, err := d.SQL().Exec(`insert or replace into embed_marks(memory_id, model, host) select id, 'openai:m', ? from memories`, standInHost); err != nil {
		t.Fatal(err)
	}
}

// hostedStored stores three memories with a hosted openai:m embedder (the
// stand-in), so their vectors and marks are of that destination.
func hostedStored(t *testing.T) (db string, hosted map[string]string, srv *textsServer) {
	t.Helper()
	db = newDB(t)
	srv = &textsServer{}
	hosted = srv.start(t)
	wrapEmbedder = func(e embed.Embedder) embed.Embedder { return standIn{e} }
	defer func() { wrapEmbedder = nil }()
	for _, w := range []string{"alpha", "bravo", "charlie"} {
		if code, _, e := runEnv(t, db, hosted, "", "save", "--title", w+" title", "--body", w+" body"); code != 0 {
			t.Fatalf("save: %q", e)
		}
	}
	if m := vectorModels(t, db); m != "openai:m" {
		t.Fatalf("setup: models %q", m)
	}
	return db, hosted, srv
}

func TestOllamaEmbedLeavesHostedVectorsAndSaysSo(t *testing.T) {
	db, _, _ := hostedStored(t)
	f := &fakeOllama{vec: func(string) []float32 { return []float32{0, 1, 0} }}
	env := f.start(t)
	code, out, errOut := runEnv(t, db, env, "", "embed")
	if code != 0 {
		t.Fatalf("code=%d err=%q", code, errOut)
	}
	if !strings.HasPrefix(out, "embedded 0\n") || !strings.Contains(out, "3 memories") || !strings.Contains(out, "memorycard embed --send-stored` replaces") {
		t.Errorf("out = %q", out)
	}
	if len(f.calls) != 0 {
		t.Errorf("ollama received %q", f.calls)
	}
	if m := vectorModels(t, db); m != "openai:m" {
		t.Errorf("models = %q", m)
	}
}

func TestOllamaSendStoredSaysWhatIsReplacedAndDoesNotTalkOfAHost(t *testing.T) {
	db, _, _ := hostedStored(t)
	f := &fakeOllama{vec: func(string) []float32 { return []float32{0, 1, 0} }}
	env := f.start(t)
	code, out, errOut := runEnv(t, db, env, "", "embed", "--send-stored")
	if code != 0 {
		t.Fatalf("code=%d err=%q", code, errOut)
	}
	first := strings.SplitN(out, "\n", 2)[0]
	for _, want := range []string{"3", "hosted model", "bge-m3"} {
		if !strings.Contains(first, want) {
			t.Errorf("first line %q lacks %q", first, want)
		}
	}
	if strings.Contains(out, "sending") || strings.Contains(out, "sent to") || strings.Contains(out, "held") {
		t.Errorf("a local embedder is said to send: %q", out)
	}
	if !strings.HasSuffix(out, "embedded 3\n") {
		t.Errorf("out = %q", out)
	}
	if m := vectorModels(t, db); m != "bge-m3" {
		t.Errorf("models = %q", m)
	}
}

func TestHostedEmbedLeavesOllamaVectorsAndCountsThemAsHeld(t *testing.T) {
	db := newDB(t)
	f := &fakeOllama{vec: func(string) []float32 { return []float32{0, 1, 0} }}
	env := f.start(t)
	for _, w := range []string{"alpha", "bravo", "charlie"} {
		if code, _, e := runEnv(t, db, env, "", "save", "--title", w+" title", "--body", w+" body"); code != 0 {
			t.Fatal(e)
		}
	}
	hostedByStandIn(t)
	srv := &textsServer{}
	hosted := srv.start(t)
	markAll(t, db) // as if saved with the provider while it failed
	code, out, _ := runEnv(t, db, hosted, "", "embed")
	if code != 0 || !strings.Contains(out, "3 memories") || !strings.Contains(out, "--send-stored") || srv.sent() != "" {
		t.Errorf("code=%d out=%q sent=%q", code, out, srv.sent())
	}
	if !strings.Contains(out, "another model") {
		t.Errorf("the held line does not say they have vectors of another model: %q", out)
	}
	if n := statsLine(t, db, hosted, "held: "); n != "3" {
		t.Errorf("held = %s", n)
	}
	code, out, _ = runEnv(t, db, hosted, "", "embed", "--send-stored")
	if code != 0 || !strings.HasPrefix(out, "sending 3 held memories to "+standInHost) || vectorModels(t, db) != "openai:m" {
		t.Errorf("code=%d out=%q models=%q", code, out, vectorModels(t, db))
	}
}

func TestNothingProtectedKeepsTheOutputOfEmbed(t *testing.T) {
	db := threeStored(t)
	f := &fakeOllama{vec: func(string) []float32 { return []float32{1, 0, 0} }}
	env := f.start(t)
	for _, c := range []struct {
		args []string
		out  string
	}{{[]string{"embed"}, "embedded 3\n"}, {[]string{"embed", "--send-stored"}, "embedded 0\n"}} {
		code, out, errOut := runEnv(t, db, env, "", c.args...)
		if code != 0 || out != c.out || strings.Contains(errOut, "replace") {
			t.Errorf("%v: code=%d out=%q err=%q", c.args, code, out, errOut)
		}
	}
}

func TestImportDoesNotCountHeldMemoriesAsWithoutEmbedding(t *testing.T) {
	hostedByStandIn(t)
	db, src := newDB(t), fakeEngramDB(t)
	f := &fakeOllama{vec: func(string) []float32 { return []float32{0, 1, 0} }}
	for _, w := range []string{"alpha", "bravo", "charlie"} {
		if code, _, e := runEnv(t, db, f.start(t), "", "save", "--title", w+" title", "--body", w+" body"); code != 0 {
			t.Fatal(e)
		}
	}
	srv := &textsServer{}
	env := srv.start(t)
	code, out, _ := runEnv(t, db, env, "", "import", "engram", src)
	if code != 0 || !strings.Contains(out, "without embedding: 2\n") || !strings.Contains(out, "\n4 held") || !strings.Contains(out, "--send-stored") {
		t.Errorf("code=%d out=%q", code, out)
	}
}
