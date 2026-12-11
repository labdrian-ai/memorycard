package cli

import (
	"encoding/json"
	"strings"
	"testing"
)

const badReason = "MEMORYCARD_EMBED_PROVIDER is unknown: use ollama, openai or gemini"

// badEnv is an invalid embedder configuration with the embedder not off.
func badEnv(extra ...string) map[string]string {
	env := map[string]string{"MEMORYCARD_EMBED": "", "MEMORYCARD_EMBED_PROVIDER": "nope"}
	for i := 0; i+1 < len(extra); i += 2 {
		env[extra[i]] = extra[i+1]
	}
	return env
}

func TestInvalidEmbedderSaveSearchByText(t *testing.T) {
	db := newDB(t)
	env := badEnv()
	code, out, errOut := runEnv(t, db, env, "", "save", "--title", "Rollout plan", "--body", "canary first")
	if code != 0 || !strings.Contains(out, "created #1") {
		t.Fatalf("save: code=%d out=%q err=%q", code, out, errOut)
	}
	if n := strings.Count(out, "embedding pending: "+badReason); n != 1 {
		t.Errorf("save out %q: warning %d times, want once", out, n)
	}
	if n := strings.Count(errOut, badReason); n != 1 || strings.Count(errOut, "\n") != 1 {
		t.Errorf("save stderr %q, want one line with the reason", errOut)
	}
	code, out, errOut = runEnv(t, db, env, "", "search", "canary")
	if code != 0 || !strings.Contains(out, "Rollout plan") || !strings.Contains(out, "mode: lexical") {
		t.Errorf("search: code=%d out=%q", code, out)
	}
	if strings.Count(errOut, badReason) != 1 {
		t.Errorf("search stderr %q", errOut)
	}
}

func TestInvalidEmbedderSplitBodyWarnsOnce(t *testing.T) {
	var b strings.Builder
	for i := 0; i < 80; i++ {
		b.WriteString(strings.Repeat("word ", 300) + "\n\n")
	}
	code, out, _ := runEnv(t, newDB(t), badEnv(), b.String(), "save", "--title", "Doc", "--body", "-", "--topic", "doc")
	if code != 0 || !strings.Contains(out, "parts") {
		t.Fatalf("code=%d out=%q, want a split save", code, out)
	}
	if n := strings.Count(out, "embedding pending: "+badReason); n != 1 {
		t.Errorf("warning %d times in %q, want once", n, out)
	}
}

func TestInvalidEmbedderOtherCases(t *testing.T) {
	for name, env := range map[string]map[string]string{
		"openai without a key":    badEnv("MEMORYCARD_EMBED_PROVIDER", "openai"),
		"dim with ollama":         badEnv("MEMORYCARD_EMBED_PROVIDER", "", "MEMORYCARD_EMBED_DIM", "5"),
		"gemini with a bad model": badEnv("MEMORYCARD_EMBED_PROVIDER", "gemini", "MEMORYCARD_EMBED_MODEL", "gemini-embedding-001", "MEMORYCARD_EMBED_API_KEY", "sk-secret-key-123"),
	} {
		code, out, errOut := runEnv(t, newDB(t), env, "", "save", "--title", "T", "--body", "b")
		if code != 0 || !strings.Contains(out, "created #1") || strings.Count(errOut, "memorycard: ") != 1 {
			t.Errorf("%s: code=%d out=%q err=%q", name, code, out, errOut)
		}
		if strings.Contains(out+errOut, "sk-secret-key-123") {
			t.Errorf("%s: the key is in the output", name)
		}
	}
}

func TestInvalidEmbedderStatsShowsTheReason(t *testing.T) {
	code, out, _ := runEnv(t, newDB(t), badEnv(), "", "stats")
	if code != 0 || !strings.Contains(out, "embedder: invalid configuration: "+badReason+"\n") {
		t.Errorf("stats: code=%d out=%q", code, out)
	}
}

func TestInvalidEmbedderEmbedAndDuplicatesFailWithTheReasonOnce(t *testing.T) {
	for _, cmd := range []string{"embed", "duplicates"} {
		code, out, errOut := runEnv(t, newDB(t), badEnv(), "", cmd)
		if code != 1 || out != "" || errOut != "error: "+badReason+"\n" {
			t.Errorf("%s: code=%d out=%q err=%q", cmd, code, out, errOut)
		}
	}
}

func TestInvalidEmbedderSessionIngestSavesTheSummary(t *testing.T) {
	db := newDB(t)
	code, out, errOut := ingest(t, db, badEnv(), hook(t, nil))
	if code != 0 || out != "" || strings.Count(errOut, badReason) != 1 {
		t.Errorf("ingest: code=%d out=%q err=%q, want exit 0 and the reason once", code, out, errOut)
	}
	if rows := memRows(t, db); len(rows) != 1 || rows[0].Type != "session_summary" {
		t.Errorf("rows = %+v, want one summary", rows)
	}
}

const learning = "## Key Learnings\n\n1. The deploy step needs the cache warmed first, otherwise the first request after a release times out for every user.\n"

func TestInvalidEmbedderCaptureSavesAndWarnsOnce(t *testing.T) {
	db := newDB(t)
	code, out, errOut := runEnv(t, db, badEnv(), learning, "capture")
	if code != 0 || !strings.Contains(out, "captured: 1 saved") {
		t.Fatalf("capture: code=%d out=%q err=%q", code, out, errOut)
	}
	if n := strings.Count(out, badReason); n != 1 || !strings.Contains(out, "warning: embedding pending: "+badReason+"\n") {
		t.Errorf("capture out %q, want one warning line", out)
	}
	if strings.Contains(out, "near-duplicate check skipped") {
		t.Errorf("capture out %q names the gate too", out)
	}
	if strings.Count(errOut, badReason) != 1 {
		t.Errorf("capture stderr %q", errOut)
	}
}

func TestInvalidEmbedderCaptureFromSavesAndWarnsOnce(t *testing.T) {
	db := newDB(t)
	evb, _ := json.Marshal(map[string]string{"hook_event_name": "SubagentStop", "cwd": t.TempDir(), "last_assistant_message": learning})
	ev := string(evb)
	code, out, errOut := runEnv(t, db, badEnv(), ev, "capture", "--from", "claude-subagent")
	if code != 0 || strings.Count(out, badReason) != 1 || strings.Count(errOut, badReason) != 1 {
		t.Errorf("capture --from: code=%d out=%q err=%q", code, out, errOut)
	}
	if rows := memRows(t, db); len(rows) != 1 {
		t.Errorf("rows = %+v, want one learning", rows)
	}
}

func TestValidAndOffConfigurationsPrintNoReason(t *testing.T) {
	code, out, errOut := run(t, newDB(t), "", "stats")
	if code != 0 || strings.Contains(out+errOut, "invalid") || errOut != "" || !strings.Contains(out, "embedder: off\n") {
		t.Errorf("off: code=%d out=%q err=%q", code, out, errOut)
	}
}
