package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/labdrian-ai/memorycard/internal/store"
)

// claudeLog builds a Claude Code transcript: one JSON record per line, with
// the fields of the real ones that ingest reads and the records around them
// that it must pass over.
type claudeLog struct {
	t     *testing.T
	entry string
	cwd   string // recorded on the records that follow, when set
	lines []string
	at    time.Time
}

func newTranscript(t *testing.T) *claudeLog {
	x := &claudeLog{t: t, entry: "cli", at: time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)}
	return x.raw(map[string]any{"type": "session-owner", "sessionId": "s1"})
}

func (x *claudeLog) raw(rec map[string]any) *claudeLog {
	x.t.Helper()
	b, err := json.Marshal(rec)
	if err != nil {
		x.t.Fatal(err)
	}
	x.lines = append(x.lines, string(b))
	return x
}

func (x *claudeLog) rec(typ string, fields map[string]any) *claudeLog {
	rec := map[string]any{"type": typ, "sessionId": "s1", "isSidechain": false,
		"entrypoint": x.entry, "timestamp": x.at.Format("2006-01-02T15:04:05.000Z")}
	if x.cwd != "" {
		rec["cwd"] = x.cwd
	}
	for k, v := range fields {
		rec[k] = v
	}
	x.at = x.at.Add(time.Minute)
	return x.raw(rec)
}

func (x *claudeLog) assistant(stop, model string, block map[string]any, extra map[string]any) *claudeLog {
	fields := map[string]any{"message": map[string]any{"id": fmt.Sprintf("msg_%d", len(x.lines)),
		"role": "assistant", "model": model, "stop_reason": stop, "content": []any{block}}}
	for k, v := range extra {
		fields[k] = v
	}
	return x.rec("assistant", fields)
}

func textBlock(s string) map[string]any { return map[string]any{"type": "text", "text": s} }

// prompt is a turn the user opens.
func (x *claudeLog) prompt(s string) *claudeLog {
	return x.rec("user", map[string]any{"message": map[string]any{"role": "user", "content": s}})
}

// tools is n tool calls with their results.
func (x *claudeLog) tools(n int) *claudeLog {
	for i := 0; i < n; i++ {
		x.assistant("tool_use", "claude", map[string]any{"type": "tool_use", "name": "Bash", "input": map[string]any{"command": "ls"}}, nil)
		x.rec("user", map[string]any{"message": map[string]any{"role": "user",
			"content": []any{map[string]any{"type": "tool_result", "content": "TOOLOUTPUT"}}}})
	}
	return x
}

// narrate is text the agent writes before a tool call, in the middle of a turn.
func (x *claudeLog) narrate(s string) *claudeLog {
	return x.assistant("tool_use", "claude", textBlock(s), nil)
}

// end is the text with which the agent ends a turn.
func (x *claudeLog) end(s string) *claudeLog {
	x.assistant("end_turn", "claude", map[string]any{"type": "thinking", "thinking": "THINKING"}, nil)
	return x.assistant("end_turn", "claude", textBlock(s), nil)
}

func (x *claudeLog) apiError(s string) *claudeLog {
	return x.assistant("stop_sequence", "<synthetic>", textBlock(s), map[string]any{"isApiErrorMessage": true})
}

func (x *claudeLog) recap(s string) *claudeLog {
	return x.rec("system", map[string]any{"subtype": "away_summary", "content": s})
}

func (x *claudeLog) title(typ, field, s string) *claudeLog {
	return x.raw(map[string]any{"type": typ, field: s, "sessionId": "s1"})
}

func (x *claudeLog) compact() *claudeLog {
	x.rec("system", map[string]any{"subtype": "compact_boundary", "content": "Conversation compacted"})
	return x.rec("user", map[string]any{"isCompactSummary": true,
		"message": map[string]any{"role": "user", "content": "This session is being continued. COMPACTTEXT"}})
}

func (x *claudeLog) write() string {
	x.t.Helper()
	path := filepath.Join(x.t.TempDir(), "s1.jsonl")
	if err := os.WriteFile(path, []byte(strings.Join(x.lines, "\n")+"\n"), 0o644); err != nil {
		x.t.Fatal(err)
	}
	return path
}

func endEvent(t *testing.T, path string, fields map[string]any) string {
	t.Helper()
	ev := map[string]any{"session_id": "s1", "cwd": t.TempDir(), "transcript_path": path,
		"hook_event_name": "SessionEnd", "reason": "clear"}
	for k, v := range fields {
		if v == nil {
			delete(ev, k)
		} else {
			ev[k] = v
		}
	}
	b, err := json.Marshal(ev)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func sessionEnd(t *testing.T, db string, env map[string]string, stdin string) (int, string, string) {
	t.Helper()
	return runEnv(t, db, env, stdin, "session", "ingest", "--from", "claude-session-end")
}

// episode ingests x and returns the one memory it leaves.
func episode(t *testing.T, x *claudeLog) memRow {
	t.Helper()
	db := newDB(t)
	if code, out, errOut := sessionEnd(t, db, nil, endEvent(t, x.write(), nil)); code != 0 || out != "" || errOut != "" {
		t.Fatalf("session end: code=%d out=%q err=%q", code, out, errOut)
	}
	return oneSession(t, db)
}

func TestSessionEndSavesTheTurnEndsInOrder(t *testing.T) {
	x := newTranscript(t).
		prompt("seguí").narrate("MIDTURN").tools(4).end("FIRST done").
		prompt("y?").tools(3).end("SECOND done").
		prompt("dale").tools(3).end("THIRD done, type /clear")
	cwd := t.TempDir()
	path := x.write()
	db := newDB(t)
	code, out, errOut := sessionEnd(t, db, nil, endEvent(t, path, map[string]any{"cwd": cwd}))
	if code != 0 || out != "" || errOut != "" {
		t.Fatalf("session end: code=%d out=%q err=%q", code, out, errOut)
	}
	r := oneSession(t, db)
	if r.Type != "session_summary" || r.TopicKey != "session/s1" || r.Status != "active" || r.Project != "p" {
		t.Errorf("row = %+v, want active session_summary of p with topic_key session/s1", r)
	}
	want := "Date: 2026-12-10T09:00:00Z · cwd: " + cwd + " · transcript: " + path +
		"\n\n## Turn 1\nFIRST done\n\n## Turn 2\nSECOND done\n\n## Turn 3\nTHIRD done, type /clear"
	if r.Body != want {
		t.Errorf("body =\n%s\nwant\n%s", r.Body, want)
	}
}

func TestSessionEndDropsTheOldestTurnEndsOverTheCap(t *testing.T) {
	x := newTranscript(t).tools(10)
	for i := 1; i <= 12; i++ {
		x.end(fmt.Sprintf("END%02d %s", i, strings.Repeat("ñ", 500)))
	}
	body := episode(t, x).Body
	if len(body) > 8*1024 {
		t.Errorf("body is %d bytes, want at most 8 KB", len(body))
	}
	if !strings.Contains(body, "## Turn 12\nEND12 ") || !strings.Contains(body, "END06") {
		t.Errorf("body lost the newest turn ends:\n%.400s", body)
	}
	if strings.Contains(body, "END01") || strings.Contains(body, "END04") {
		t.Errorf("body kept the oldest turn ends:\n%.400s", body)
	}
}

func TestSessionEndCutsATurnEndThatAloneIsOverTheCap(t *testing.T) {
	body := episode(t, newTranscript(t).tools(10).end("OLD").end("BIG "+strings.Repeat("ñ", 9000))).Body
	if len(body) > 8*1024 || len(body) < 8*1024-100 {
		t.Errorf("body is %d bytes, want the newest turn end cut to fill 8 KB", len(body))
	}
	if !strings.Contains(body, "## Turn 2\nBIG ñ") || strings.Contains(body, "OLD") {
		t.Errorf("body does not hold only the newest turn end:\n%.400s", body)
	}
}

func TestSessionEndPutsTheRecapBeforeTheTurnEnds(t *testing.T) {
	x := newTranscript(t).recap("an earlier recap").tools(10).end("done").recap("Goal: ship it. Next: merge.")
	body := episode(t, x).Body
	if !strings.Contains(body, "\n\n## Recap\nGoal: ship it. Next: merge.\n\n## Turn 1\ndone") || strings.Contains(body, "an earlier recap") {
		t.Errorf("body does not open with the last recap:\n%s", body)
	}
}

func TestSessionEndTitle(t *testing.T) {
	for name, c := range map[string]struct {
		build func(*claudeLog)
		want  string
	}{
		"ai title": {func(x *claudeLog) {
			x.title("ai-title", "aiTitle", "First guess").tools(10).end("done").recap("Goal: x").title("ai-title", "aiTitle", "Fix the parser")
		}, "Fix the parser"},
		"custom title wins": {func(x *claudeLog) {
			x.tools(10).end("done").title("custom-title", "customTitle", "My name for it").title("ai-title", "aiTitle", "Fix the parser")
		}, "My name for it"},
		"recap": {func(x *claudeLog) {
			x.tools(10).end("done").recap("Goal: wire the check.\nNext: your go-ahead.")
		}, "Goal: wire the check."},
		"longest turn end": {func(x *claudeLog) {
			x.tools(10).end("short").end("## **Merged the release**\n\nwith a much longer report after it").end("type /clear")
		}, "Merged the release"},
		"cut": {func(x *claudeLog) {
			x.title("ai-title", "aiTitle", strings.Repeat("w", 120)).tools(10).end("done")
		}, strings.Repeat("w", 80)},
	} {
		x := newTranscript(t)
		c.build(x)
		if got, want := episode(t, x).Title, "Session 2026-12-10 · p · "+c.want; got != want {
			t.Errorf("%s: title = %q, want %q", name, got, want)
		}
	}
}

func TestSessionEndLeavesOutApiErrorsSyntheticAndSubagentMessages(t *testing.T) {
	x := newTranscript(t).tools(10).end("the real end")
	x.assistant("end_turn", "claude", textBlock("SUBAGENT report"), map[string]any{"isSidechain": true})
	x.assistant("end_turn", "<synthetic>", textBlock("No response requested."), nil)
	x.apiError("You've hit your session limit")
	body := episode(t, x).Body
	if !strings.HasSuffix(body, "\n\n## Turn 1\nthe real end") {
		t.Errorf("body holds more than the one real turn end:\n%s", body)
	}
}

func TestSessionEndSkipsHeadlessAndShortSessions(t *testing.T) {
	headless := newTranscript(t)
	headless.entry = "sdk-cli"
	headless.tools(15).end("headless report")
	short := newTranscript(t).tools(9).end("quick answer")
	subagentTools := newTranscript(t).tools(9)
	subagentTools.assistant("tool_use", "claude", map[string]any{"type": "tool_use", "name": "Bash"}, map[string]any{"isSidechain": true})
	subagentTools.end("its tenth call was a subagent's")
	silent := newTranscript(t).tools(12).apiError("You've hit your session limit")
	for name, x := range map[string]*claudeLog{"headless": headless, "short": short, "subagent tool calls": subagentTools, "nothing said": silent} {
		db := newDB(t)
		code, out, errOut := sessionEnd(t, db, nil, endEvent(t, x.write(), nil))
		if code != 0 || out != "" || errOut != "" {
			t.Errorf("%s: code=%d out=%q err=%q, want a silent exit 0", name, code, out, errOut)
		}
		if _, err := os.Stat(db); err == nil {
			t.Errorf("%s: the store was opened for a session that gets no episode", name)
		}
	}
	if r := episode(t, newTranscript(t).tools(10).end("ten calls")); !strings.Contains(r.Body, "ten calls") {
		t.Errorf("a session with 10 tool calls got no episode: %+v", r)
	}
}

func TestSessionEndSecondRunUpdatesTheSameMemory(t *testing.T) {
	db := newDB(t)
	x := newTranscript(t).tools(10).end("before the resume")
	sessionEnd(t, db, nil, endEvent(t, x.write(), nil))
	first := oneSession(t, db)
	x.prompt("otra cosa").end("after the resume")
	if code, out, errOut := sessionEnd(t, db, nil, endEvent(t, x.write(), map[string]any{"reason": "prompt_input_exit"})); code != 0 || out != "" || errOut != "" {
		t.Fatalf("second run: code=%d out=%q err=%q", code, out, errOut)
	}
	second := oneSession(t, db)
	if second.ID != first.ID || !strings.Contains(second.Body, "before the resume") || !strings.Contains(second.Body, "after the resume") {
		t.Errorf("second row = %+v, want memory %d with both turn ends", second, first.ID)
	}
}

func TestSessionEndAfterACompactionKeepsTheSummary(t *testing.T) {
	db := newDB(t)
	x := newTranscript(t).tools(10).end("BEFORE the compaction").recap("RECAP text").
		title("ai-title", "aiTitle", "Claude's title").compact()
	summary := "1. Primary Request and Intent:\n   Do the thing.\n\n8. Current Work:\n   KEEP8 tests\n"
	if code, _, errOut := ingest(t, db, nil, hook(t, map[string]any{"compact_summary": summary, "transcript_path": x.write()})); code != 0 || errOut != "" {
		t.Fatalf("postcompact: code=%d err=%q", code, errOut)
	}
	compacted := oneSession(t, db)

	// Nothing was said since the compaction: the summary stays as it is.
	if code, out, errOut := sessionEnd(t, db, nil, endEvent(t, x.write(), nil)); code != 0 || out != "" || errOut != "" {
		t.Fatalf("end with nothing new: code=%d out=%q err=%q", code, out, errOut)
	}
	if r := oneSession(t, db); r != compacted {
		t.Errorf("row changed with nothing said since the compaction:\n%+v\nwant\n%+v", r, compacted)
	}

	x.tools(2).end("AFTER one")
	sessionEnd(t, db, nil, endEvent(t, x.write(), nil))
	want := compacted
	want.Body += "\n\n## Turn ends since the last compaction\n\n### Turn 1\nAFTER one"
	if r := oneSession(t, db); r != want {
		t.Errorf("row =\n%+v\nwant\n%+v", r, want)
	}

	// The session goes on after a resume: the section is replaced, not repeated.
	x.prompt("seguí").end("AFTER two")
	sessionEnd(t, db, nil, endEvent(t, x.write(), nil))
	want.Body += "\n\n### Turn 2\nAFTER two"
	if r := oneSession(t, db); r != want {
		t.Errorf("row after a second end =\n%+v\nwant\n%+v", r, want)
	}
}

func TestSessionEndCapsTheTurnEndsAfterACompaction(t *testing.T) {
	db := newDB(t)
	x := newTranscript(t).tools(10).compact()
	ingest(t, db, nil, hook(t, map[string]any{"transcript_path": x.write()}))
	compacted := oneSession(t, db)
	for i := 1; i <= 12; i++ {
		x.end(fmt.Sprintf("END%02d %s", i, strings.Repeat("ñ", 500)))
	}
	sessionEnd(t, db, nil, endEvent(t, x.write(), nil))
	added := strings.TrimPrefix(oneSession(t, db).Body, compacted.Body)
	if len(added) > 8*1024+2 || !strings.Contains(added, "END12") || strings.Contains(added, "END01") {
		t.Errorf("the section after the summary is %d bytes, want the newest turn ends in 8 KB:\n%.400s", len(added), added)
	}
}

func TestSessionEndCompactedWithoutASummaryGetsAPlainEpisode(t *testing.T) {
	r := episode(t, newTranscript(t).tools(10).end("BEFORE").compact().end("AFTER"))
	if !strings.HasSuffix(r.Body, "\n\n## Turn 1\nBEFORE\n\n## Turn 2\nAFTER") {
		t.Errorf("body = %q, want every turn end of the session", r.Body)
	}
}

func TestSessionEndCompactedWithoutASummaryEndsAgainTheSame(t *testing.T) {
	db := newDB(t)
	x := newTranscript(t).tools(10).end("BEFORE").compact().end("AFTER")
	path := x.write()
	sessionEnd(t, db, nil, endEvent(t, path, map[string]any{"cwd": "/nonexistent/x"}))
	first := oneSession(t, db)
	sessionEnd(t, db, nil, endEvent(t, path, map[string]any{"cwd": "/nonexistent/x"}))
	if second := oneSession(t, db); second != first {
		t.Errorf("row after a second end with nothing new =\n%+v\nwant\n%+v", second, first)
	}
}

func TestSessionEndCompactedAfterAnEpisodeKeepsEveryTurnEnd(t *testing.T) {
	db := newDB(t)
	x := newTranscript(t).tools(10).end("BEFORE")
	sessionEnd(t, db, nil, endEvent(t, x.write(), nil))
	// Resumed, and compacted with no summary saved.
	x.end("RESUMED").compact().end("AFTER")
	sessionEnd(t, db, nil, endEvent(t, x.write(), nil))
	if body := oneSession(t, db).Body; !strings.HasSuffix(body, "\n\n## Turn 1\nBEFORE\n\n## Turn 2\nRESUMED\n\n## Turn 3\nAFTER") {
		t.Errorf("body =\n%s\nwant the episode rebuilt with its three turn ends", body)
	}
}

func execSQL(t *testing.T, db, query string) {
	t.Helper()
	d, err := store.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = d.Close() }()
	if _, err := d.SQL().Exec(query); err != nil {
		t.Fatal(err)
	}
}

func TestSessionEndLeavesAMemoryThatIsNotActiveAlone(t *testing.T) {
	for _, status := range []string{"archived", "superseded"} {
		for name, compacted := range map[string]bool{"episode": false, "compaction summary": true} {
			db := newDB(t)
			x := newTranscript(t).tools(10).end("BEFORE")
			if compacted {
				x.compact()
				ingest(t, db, nil, hook(t, map[string]any{"transcript_path": x.write()}))
			} else {
				sessionEnd(t, db, nil, endEvent(t, x.write(), nil))
			}
			execSQL(t, db, "update memories set status = '"+status+"'")
			before := oneSession(t, db)
			x.end("AFTER the resume")
			if code, out, errOut := sessionEnd(t, db, nil, endEvent(t, x.write(), nil)); code != 0 || out != "" || errOut != "" {
				t.Fatalf("%s %s: code=%d out=%q err=%q", status, name, code, out, errOut)
			}
			if rows := memRows(t, db); len(rows) != 1 || rows[0] != before {
				t.Errorf("%s %s: rows =\n%+v\nwant it untouched:\n%+v", status, name, rows, before)
			}
		}
	}
}

func TestSessionEndLeavesASummaryItDidNotWriteAlone(t *testing.T) {
	for name, x := range map[string]*claudeLog{
		"no compaction": newTranscript(t).tools(10).end("done"),
		"compacted":     newTranscript(t).tools(10).compact().end("done"),
	} {
		db := newDB(t)
		if code, _, errOut := run(t, db, "", "save", "--type", "session_summary", "--topic", "session/s1",
			"--title", "Session s1 summary", "--body", "Decided X because Y"); code != 0 {
			t.Fatalf("save: %q", errOut)
		}
		before := oneSession(t, db)
		if code, out, errOut := sessionEnd(t, db, nil, endEvent(t, x.write(), nil)); code != 0 || out != "" || errOut != "" {
			t.Fatalf("%s: code=%d out=%q err=%q", name, code, out, errOut)
		}
		if r := oneSession(t, db); r != before {
			t.Errorf("%s: row =\n%+v\nwant it untouched:\n%+v", name, r, before)
		}
	}
}

func TestSessionEndKeepsASummaryThatQuotesTheHeading(t *testing.T) {
	db := newDB(t)
	x := newTranscript(t).tools(10).compact()
	summary := "1. Primary Request and Intent:\n   Do the thing.\n\n8. Current Work:\n   The body gets a new heading:\n\n   ## Turn ends since the last compaction\n\n   KEEPTAIL tests are next\n"
	ingest(t, db, nil, hook(t, map[string]any{"compact_summary": summary, "transcript_path": x.write()}))
	compacted := oneSession(t, db)
	sessionEnd(t, db, nil, endEvent(t, x.end("AFTER").write(), nil))
	want := compacted
	want.Body += "\n\n## Turn ends since the last compaction\n\n### Turn 1\nAFTER"
	if r := oneSession(t, db); r != want {
		t.Errorf("row =\n%+v\nwant\n%+v", r, want)
	}
}

func TestSessionEndLeavesAHeldMemoryHeld(t *testing.T) {
	db := newDB(t)
	x := newTranscript(t).tools(10).compact()
	// Saved before a hosted provider was chosen: it has no mark.
	ingest(t, db, nil, hook(t, map[string]any{"transcript_path": x.write()}))
	before := oneSession(t, db)

	srv := &textsServer{}
	hosted := srv.start(t)
	hostedByStandIn(t)
	if code, out, errOut := sessionEnd(t, db, hosted, endEvent(t, x.end("AFTER").write(), nil)); code != 0 || out != "" || errOut != "" {
		t.Fatalf("session end: code=%d out=%q err=%q", code, out, errOut)
	}
	if r := oneSession(t, db); r != before {
		t.Errorf("row =\n%+v\nwant it untouched: an edit marks its whole text for the hosted provider\n%+v", r, before)
	}
	if code, _, errOut := runEnv(t, db, hosted, "", "embed"); code != 0 {
		t.Fatalf("embed: %q", errOut)
	}
	srv.mu.Lock()
	defer srv.mu.Unlock()
	for _, req := range srv.requests {
		for _, text := range req {
			if strings.Contains(text, "Do the thing.") {
				t.Errorf("the held summary was sent: %q", text)
			}
		}
	}
}

func TestSessionEndNeverFailsTheHook(t *testing.T) {
	good := newTranscript(t).tools(10).end("done").write()
	for name, in := range map[string]string{
		"malformed json":      "{not json",
		"empty stdin":         "",
		"missing session":     endEvent(t, good, map[string]any{"session_id": nil}),
		"missing transcript":  endEvent(t, "/nonexistent/s1.jsonl", nil),
		"no transcript path":  endEvent(t, good, map[string]any{"transcript_path": nil}),
		"transcript is a dir": endEvent(t, t.TempDir(), nil),
	} {
		db := newDB(t)
		code, out, errOut := sessionEnd(t, db, nil, in)
		if code != 0 || out != "" || strings.TrimSpace(errOut) == "" {
			t.Errorf("%s: code=%d out=%q err=%q, want exit 0, empty stdout and a reason on stderr", name, code, out, errOut)
		}
		if _, err := os.Stat(db); err == nil {
			t.Errorf("%s: the store was opened", name)
		}
	}
}

func TestSessionEndUnopenableStoreExitsZero(t *testing.T) {
	blocker := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(blocker, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	path := newTranscript(t).tools(10).end("done").write()
	code, out, errOut := sessionEnd(t, filepath.Join(blocker, "sub", "memory.db"), nil, endEvent(t, path, nil))
	if code != 0 || out != "" || !strings.Contains(errOut, "session ingest skipped:") || strings.Contains(errOut, "unknown --from") {
		t.Errorf("code=%d out=%q err=%q, want exit 0 with the reason on stderr", code, out, errOut)
	}
}

func TestSessionEndPassesOverLinesThatAreNotJSON(t *testing.T) {
	x := newTranscript(t).tools(10)
	x.lines = append(x.lines, `{"type":"assistant", truncated`)
	if r := episode(t, x.end("still saved")); !strings.Contains(r.Body, "still saved") {
		t.Errorf("body = %q", r.Body)
	}
}

func TestSessionEndSkipsSubagentEvents(t *testing.T) {
	path := newTranscript(t).tools(10).end("done").write()
	db := newDB(t)
	code, out, errOut := sessionEnd(t, db, nil, endEvent(t, path, map[string]any{"agent_id": "a1b2"}))
	if code != 0 || out != "" || errOut != "" {
		t.Errorf("code=%d out=%q err=%q", code, out, errOut)
	}
	if _, err := os.Stat(db); err == nil {
		t.Errorf("a subagent event opened the store")
	}
}

func TestSessionEndRedactsSecrets(t *testing.T) {
	token := "ghp_" + strings.Repeat("A1b2", 6)
	pem := "-----BEGIN RSA PRIVATE KEY-----\nMIIBOgIBAAJBAKj34GkxFhD90vcNLYLInFEX\n-----END RSA PRIVATE KEY-----"
	x := newTranscript(t).tools(10).
		end("rotate " + token + " now, a report long enough to be the longest turn end of the session").
		end("<private>only for me</private>").
		end(pem + " and after the key").
		recap("Goal: use " + token)
	r := episode(t, x)
	for _, secret := range []string{"A1b2A1b2", "only for me", "MIIBOgIBAAJBAKj34GkxFhD90vcNLYLInFEX"} {
		if strings.Contains(r.Title, secret) || strings.Contains(r.Body, secret) {
			t.Errorf("%q survived:\ntitle %q\nbody %s", secret, r.Title, r.Body)
		}
	}
	if !strings.Contains(r.Title, "Goal: use [REDACTED]") || !strings.Contains(r.Body, "and after the key") {
		t.Errorf("title = %q, body:\n%s", r.Title, r.Body)
	}
}

func TestSessionEndRedactsBeforeItCuts(t *testing.T) {
	// The cut at 8 KB falls inside the private block: cut first, the block
	// would lose its closing tag and stay in the body.
	text := "HEAD " + strings.Repeat("a", 7000) + " <private>" + strings.Repeat("s3cret ", 400) + "</private> tail"
	if body := episode(t, newTranscript(t).tools(10).end(text)).Body; strings.Contains(body, "s3cret") {
		t.Errorf("part of a private block survived the cut:\n%.400s", body)
	}
}

func TestSessionEndDoesNotEmbed(t *testing.T) {
	var batches []int
	srv := embedServer(t, &batches)
	on := map[string]string{"MEMORYCARD_EMBED": "on", "MEMORYCARD_OLLAMA_URL": srv.URL}
	db := newDB(t)
	path := newTranscript(t).tools(10).end("done").write()
	if code, out, errOut := sessionEnd(t, db, on, endEvent(t, path, nil)); code != 0 || out != "" || errOut != "" {
		t.Fatalf("session end: code=%d out=%q err=%q", code, out, errOut)
	}
	oneSession(t, db)
	if len(batches) != 0 {
		t.Errorf("the embedder got %d requests, want none", len(batches))
	}
	if n := statsLine(t, db, on, "without embedding: "); n != "1" {
		t.Errorf("without embedding = %s, want 1", n)
	}
}

func TestSessionEndResolvesTheProjectFromCwd(t *testing.T) {
	cwd := filepath.Join(t.TempDir(), "demo")
	if err := os.Mkdir(cwd, 0o755); err != nil {
		t.Fatal(err)
	}
	db := newDB(t)
	path := newTranscript(t).tools(10).end("done").write()
	sessionEnd(t, db, map[string]string{"MEMORYCARD_PROJECT": ""}, endEvent(t, path, map[string]any{"cwd": cwd}))
	if r := oneSession(t, db); r.Project != "demo" {
		t.Errorf("project = %q, want demo", r.Project)
	}
}
