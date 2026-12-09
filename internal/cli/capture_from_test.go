package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/labdrian-ai/memorycard/internal/project"
)

func stopEvent(t *testing.T, fields map[string]any) string {
	t.Helper()
	ev := map[string]any{"hook_event_name": "SubagentStop", "cwd": t.TempDir(), "agent_id": "a1",
		"agent_type": "general-purpose", "last_assistant_message": learnings}
	for k, v := range fields {
		ev[k] = v
	}
	b, err := json.Marshal(ev)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func handbackEvent(t *testing.T, tool string, message any, fields map[string]any) string {
	t.Helper()
	ev := map[string]any{"hook_event_name": "PostToolUse", "cwd": t.TempDir(), "tool_name": tool,
		"tool_input": map[string]any{"message": message}}
	for k, v := range fields {
		ev[k] = v
	}
	b, err := json.Marshal(ev)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// savedRows counts the memories in db; a store that was never opened holds none.
func savedRows(t *testing.T, db string) int {
	t.Helper()
	if _, err := os.Stat(db); err != nil {
		return 0
	}
	return len(memRows(t, db))
}

func captureFrom(t *testing.T, db string, env map[string]string, stdin string) (int, string, string) {
	t.Helper()
	return runEnv(t, db, env, stdin, "capture", "--from", "claude-subagent")
}

func TestCaptureFromSavesLearnings(t *testing.T) {
	cases := []struct {
		name, stdin, wantOut string
		saved                int
	}{
		{"SubagentStop", stopEvent(t, nil), "created #1\ncreated #2\ncreated #3\ncaptured: 3 saved, 0 skipped\n", 3},
		{"SubagentHandback", handbackEvent(t, "SubagentHandback", learnings, nil), "created #1\ncreated #2\ncreated #3\ncaptured: 3 saved, 0 skipped\n", 3},
		{"no block", stopEvent(t, map[string]any{"last_assistant_message": "All done, nothing to learn."}), "", 0},
		{"other event", stopEvent(t, map[string]any{"hook_event_name": "Stop"}), "", 0},
		{"other tool", handbackEvent(t, "Bash", learnings, nil), "", 0},
		{"empty text", stopEvent(t, map[string]any{"last_assistant_message": "  "}), "", 0},
		{"non-string message", handbackEvent(t, "SubagentHandback", 42, nil), "", 0},
		{"malformed", "{not json", "", 0},
		{"empty stdin", "", "", 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			db := newDB(t)
			code, out, errOut := captureFrom(t, db, nil, c.stdin)
			if code != 0 || out != c.wantOut {
				t.Fatalf("code=%d out=%q, want 0 %q", code, out, c.wantOut)
			}
			if c.saved == 0 && errOut == "" && c.name != "no block" {
				t.Errorf("no reason on stderr")
			}
			if n := savedRows(t, db); n != c.saved {
				t.Errorf("rows = %d, want %d", n, c.saved)
			}
		})
	}
}

func TestCaptureFromSameReportThroughBothEventsSavesOnce(t *testing.T) {
	db := newDB(t)
	captureFrom(t, db, nil, stopEvent(t, nil))
	code, out, _ := captureFrom(t, db, nil, handbackEvent(t, "SubagentHandback", learnings, nil))
	if code != 0 {
		t.Fatalf("code=%d", code)
	}
	if n := savedRows(t, db); n != 3 {
		t.Errorf("rows = %d, want 3 (out %q)", n, out)
	}
	if want := "captured: 0 saved, 3 skipped (3 duplicate)\n"; len(out) < len(want) || out[len(out)-len(want):] != want {
		t.Errorf("out = %q", out)
	}
}

func TestCaptureFromProjectFromCwd(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, project.ConfigFile), []byte("from-cwd\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	db := newDB(t)
	captureFrom(t, db, unpinned, stopEvent(t, map[string]any{"cwd": dir}))
	unpinnedRows := memRows(t, db)
	if len(unpinnedRows) != 3 {
		t.Fatalf("unpinned rows = %d, want 3", len(unpinnedRows))
	}
	for _, r := range unpinnedRows {
		if r.Project != "from-cwd" {
			t.Errorf("project = %q, want from-cwd", r.Project)
		}
	}
	db = newDB(t)
	captureFrom(t, db, map[string]string{"MEMORYCARD_PROJECT": "pinned"}, stopEvent(t, map[string]any{"cwd": dir}))
	rows := memRows(t, db)
	if len(rows) != 3 || rows[0].Project != "pinned" {
		t.Errorf("rows = %+v, want project pinned", rows)
	}
}

func TestCaptureFromTranscriptFilesUnderTheRepositoryWorkedIn(t *testing.T) {
	other := otherRepo(t)
	cwd := t.TempDir()
	if err := os.WriteFile(filepath.Join(cwd, project.ConfigFile), []byte("from-cwd\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	tr := transcript(t, other, other, here(t))
	db := newDB(t)
	captureFrom(t, db, unpinned, stopEvent(t, map[string]any{"cwd": cwd, "agent_transcript_path": tr}))
	rows := memRows(t, db)
	if len(rows) != 3 || rows[0].Project == "from-cwd" {
		t.Errorf("rows = %+v, want the other repository's project", rows)
	}
}

func TestCaptureFromUsageErrors(t *testing.T) {
	for _, from := range []string{"codex", "claude-postcompact"} {
		db := newDB(t)
		code, out, errOut := runEnv(t, db, nil, stopEvent(t, nil), "capture", "--from", from)
		if code != 2 || out != "" || errOut == "" {
			t.Errorf("--from %s: code=%d out=%q err=%q", from, code, out, errOut)
		}
		if n := savedRows(t, db); n != 0 {
			t.Errorf("--from %s saved %d rows", from, n)
		}
	}
}

func TestCaptureFromUnopenableStoreExitsZero(t *testing.T) {
	file := filepath.Join(t.TempDir(), "f")
	os.WriteFile(file, nil, 0o644)
	code, _, errOut := captureFrom(t, filepath.Join(file, "x", "m.db"), nil, stopEvent(t, nil))
	if code != 0 || errOut == "" {
		t.Errorf("code=%d err=%q", code, errOut)
	}
}

// A handback event names only the parent's transcript and the agent_id; the
// subagent's transcript next to it routes the project.
func TestCaptureFromHandbackFindsTheSubagentTranscript(t *testing.T) {
	other := otherRepo(t)
	cwd := t.TempDir()
	if err := os.WriteFile(filepath.Join(cwd, project.ConfigFile), []byte("from-cwd\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(transcript(t, other, other, here(t)))
	if err != nil {
		t.Fatal(err)
	}
	parent := filepath.Join(t.TempDir(), "session.jsonl")
	dir := filepath.Join(filepath.Dir(parent), "session", "subagents")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "agent-a1.jsonl"), raw, 0o644); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name, agentID string
		wantCwd       bool
	}{
		{"found", "a1", false},
		{"missing", "a2", true},
		{"path in id", "../a1", true},
	} {
		t.Run(c.name, func(t *testing.T) {
			db := newDB(t)
			captureFrom(t, db, unpinned, handbackEvent(t, "SubagentHandback", learnings,
				map[string]any{"cwd": cwd, "transcript_path": parent, "agent_id": c.agentID}))
			rows := memRows(t, db)
			if len(rows) != 3 {
				t.Fatalf("rows = %d, want 3", len(rows))
			}
			if got := rows[0].Project == "from-cwd"; got != c.wantCwd {
				t.Errorf("project = %q, want from-cwd: %v", rows[0].Project, c.wantCwd)
			}
		})
	}
}
