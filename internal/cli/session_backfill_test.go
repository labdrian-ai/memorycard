package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/labdrian-ai/memorycard/internal/store"
)

// configDir is a Claude Code config directory holding the transcripts of past
// sessions.
type configDir struct {
	t    *testing.T
	path string
}

func newConfigDir(t *testing.T) configDir {
	t.Helper()
	path := t.TempDir()
	if err := os.MkdirAll(filepath.Join(path, "projects"), 0o755); err != nil {
		t.Fatal(err)
	}
	return configDir{t, path}
}

// add writes x as the transcript of session id, last written age ago.
func (c configDir) add(id string, age time.Duration, x *claudeLog) string {
	c.t.Helper()
	dir := filepath.Join(c.path, "projects", "-home-someone")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		c.t.Fatal(err)
	}
	path := filepath.Join(dir, id+".jsonl")
	if err := os.WriteFile(path, []byte(strings.Join(x.lines, "\n")+"\n"), 0o644); err != nil {
		c.t.Fatal(err)
	}
	at := time.Now().Add(-age)
	if err := os.Chtimes(path, at, at); err != nil {
		c.t.Fatal(err)
	}
	return path
}

// over is how long ago the transcript of a session that is over was written.
const over = 48 * time.Hour

// projectDir is an existing directory that resolves to the project name.
func projectDir(t *testing.T, name string) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), name)
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	return dir
}

// worked is a session in cwd that gets an episode, ending with said.
func worked(t *testing.T, cwd, said string) *claudeLog {
	x := newTranscript(t)
	x.cwd = cwd
	return x.tools(10).end(said)
}

func backfill(t *testing.T, db string, env map[string]string, args ...string) (int, string, string) {
	t.Helper()
	return runEnv(t, db, env, "", append([]string{"session", "backfill"}, args...)...)
}

// backfilled runs backfill over c and returns what it printed.
func backfilled(t *testing.T, db string, c configDir, args ...string) string {
	t.Helper()
	code, out, errOut := backfill(t, db, nil, append([]string{"--dir", c.path}, args...)...)
	if code != 0 || errOut != "" {
		t.Fatalf("backfill: code=%d out=%q err=%q", code, out, errOut)
	}
	return out
}

func TestBackfillMakesTheEpisodeTheHookWouldHaveMade(t *testing.T) {
	cwd := projectDir(t, "alpha")
	x := newTranscript(t)
	x.cwd = cwd
	x.tools(10).end("FIRST done").prompt("seguí").end("SECOND done").
		recap("Goal: ship it.").title("ai-title", "aiTitle", "Fix the parser")
	c := newConfigDir(t)
	path := c.add("s1", over, x)

	hooked := newDB(t)
	env := map[string]string{"MEMORYCARD_PROJECT": ""}
	if code, out, errOut := sessionEnd(t, hooked, env, endEvent(t, path, map[string]any{"cwd": cwd})); code != 0 || out != "" || errOut != "" {
		t.Fatalf("session end: code=%d out=%q err=%q", code, out, errOut)
	}
	want := oneSession(t, hooked)

	// MEMORYCARD_PROJECT is set to p here: past sessions are of many projects,
	// so it does not apply to them.
	db := newDB(t)
	backfilled(t, db, c)
	if got := oneSession(t, db); got != want {
		t.Errorf("episode =\n%+v\nwant the hook's\n%+v", got, want)
	}
}

func TestBackfillDatesAnEpisodeWithItsSession(t *testing.T) {
	c := newConfigDir(t)
	// Records are a minute apart from 2026-12-10T09:00:00Z, and the last thing
	// the agent wrote is the 22nd.
	c.add("s1", over, worked(t, projectDir(t, "alpha"), "shipped the parser"))
	db := newDB(t)
	backfilled(t, db, c)

	d, err := store.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	var created, updated string
	err = d.SQL().QueryRow(`select created_at, updated_at from memories`).Scan(&created, &updated)
	_ = d.Close()
	if err != nil {
		t.Fatal(err)
	}
	if created != "2026-12-10T09:00:00Z" || updated != "2026-12-10T09:21:00Z" {
		t.Errorf("created %s, updated %s; want the session's start and its last turn end", created, updated)
	}

	on := func(day string) string {
		code, out, errOut := run(t, db, "", "search", "--project", "alpha", "--since", day, "--until", day, "parser")
		if code != 0 {
			t.Fatalf("search: %q", errOut)
		}
		return out
	}
	if out := on("2026-12-10"); !strings.Contains(out, "#1 session_summary") {
		t.Errorf("a search on the session's day does not return it:\n%s", out)
	}
	if out := on("2026-12-11"); strings.Contains(out, "#1 session_summary") {
		t.Errorf("a search on another day returns it:\n%s", out)
	}
}

func TestBackfillDoesNotDateAnEpisodeByAnApiError(t *testing.T) {
	x := worked(t, projectDir(t, "alpha"), "done")
	x.at = x.at.Add(90 * 24 * time.Hour) // resumed months later, at a usage limit
	x.apiError("You've hit your session limit")
	x.assistant("end_turn", "<synthetic>", textBlock("No response requested."), nil)
	c := newConfigDir(t)
	c.add("s1", over, x)
	db := newDB(t)
	backfilled(t, db, c)

	d, err := store.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	var updated string
	err = d.SQL().QueryRow(`select updated_at from memories`).Scan(&updated)
	_ = d.Close()
	if err != nil {
		t.Fatal(err)
	}
	if updated != "2026-12-10T09:21:00Z" {
		t.Errorf("updated %s, want the last thing the agent wrote, 2026-12-10T09:21:00Z", updated)
	}
}

func TestBackfillLeavesASessionThatHasAMemoryAlone(t *testing.T) {
	for name, c := range map[string]struct{ project, status string }{
		"active":          {"alpha", "active"},
		"archived":        {"alpha", "archived"},
		"superseded":      {"alpha", "superseded"},
		"another project": {"elsewhere", "active"},
	} {
		t.Run(name, func(t *testing.T) {
			dir := newConfigDir(t)
			dir.add("s1", over, worked(t, projectDir(t, "alpha"), "done"))
			db := newDB(t)
			if code, _, errOut := run(t, db, "", "save", "--project", c.project, "--type", "session_summary",
				"--topic", "session/s1", "--title", "A summary", "--body", "Decided X because Y"); code != 0 {
				t.Fatalf("save: %q", errOut)
			}
			execSQL(t, db, "update memories set status = '"+c.status+"'")
			before := oneSession(t, db)
			want := "episodes created: 0\nsessions without a new episode: 1\n  already have a memory: 1\n"
			if out := backfilled(t, db, dir); out != want {
				t.Errorf("output =\n%s\nwant\n%s", out, want)
			}
			if after := oneSession(t, db); after != before {
				t.Errorf("row =\n%+v\nwant it untouched:\n%+v", after, before)
			}
		})
	}
}

func TestBackfillSecondRunCreatesNothing(t *testing.T) {
	c := newConfigDir(t)
	c.add("s1", over, worked(t, projectDir(t, "alpha"), "one"))
	c.add("s2", over, worked(t, projectDir(t, "beta"), "two"))
	db := newDB(t)
	backfilled(t, db, c)
	before := rowsHash(t, db)
	want := "episodes created: 0\nsessions without a new episode: 2\n  already have a memory: 2\n"
	if out := backfilled(t, db, c); out != want {
		t.Errorf("second run =\n%s\nwant\n%s", out, want)
	}
	if len(memRows(t, db)) != 2 || rowsHash(t, db) != before {
		t.Errorf("the second run changed the store: %+v", memRows(t, db))
	}
}

func TestBackfillDryRunCountsPerProjectAndSavesNothing(t *testing.T) {
	c := newConfigDir(t)
	alpha := projectDir(t, "alpha")
	c.add("s1", over, worked(t, projectDir(t, "beta"), "one"))
	c.add("s2", over, worked(t, alpha, "two"))
	c.add("s3", over, worked(t, alpha, "three"))
	db := newDB(t)
	if out, want := backfilled(t, db, c, "--dry-run"), "episodes to create: 3\n  alpha: 2\n  beta: 1\n"; out != want {
		t.Errorf("dry run =\n%s\nwant\n%s", out, want)
	}
	if rows := memRows(t, db); len(rows) != 0 {
		t.Errorf("the dry run saved %+v", rows)
	}
	if out, want := backfilled(t, db, c), "episodes created: 3\n  alpha: 2\n  beta: 1\n"; out != want {
		t.Errorf("run =\n%s\nwant\n%s", out, want)
	}
}

func TestBackfillSaysWhyASessionGotNoEpisode(t *testing.T) {
	cwd := projectDir(t, "alpha")
	c := newConfigDir(t)
	c.add("good", over, worked(t, cwd, "done"))
	headless := newTranscript(t)
	headless.entry, headless.cwd = "sdk-cli", cwd
	c.add("headless", over, headless.tools(15).end("headless report"))
	short := newTranscript(t)
	short.cwd = cwd
	c.add("short", over, short.tools(9).end("quick answer"))
	silent := newTranscript(t)
	silent.cwd = cwd
	c.add("silent", over, silent.tools(12).apiError("You've hit your session limit"))
	c.add("open", time.Hour, worked(t, cwd, "not over yet"))
	broken := filepath.Join(c.path, "projects", "-home-someone", "broken.jsonl")
	if err := os.Mkdir(broken, 0o755); err != nil {
		t.Fatal(err)
	}
	long := time.Now().Add(-over)
	if err := os.Chtimes(broken, long, long); err != nil {
		t.Fatal(err)
	}

	db := newDB(t)
	code, out, errOut := backfill(t, db, nil, "--dir", c.path)
	want := "episodes created: 1\n  alpha: 1\n" +
		"sessions without a new episode: 5\n  headless: 1\n  fewer than 10 tool calls: 1\n  nothing said: 1\n" +
		"  written in the last 24 hours: 1\n  unreadable transcript: 1\n"
	if code != 0 || out != want {
		t.Errorf("code=%d out =\n%s\nwant\n%s", code, out, want)
	}
	if !strings.Contains(errOut, broken) {
		t.Errorf("stderr does not name the unreadable transcript: %q", errOut)
	}
	if r := oneSession(t, db); r.TopicKey != "session/good" {
		t.Errorf("row = %+v, want the episode of session good", r)
	}
}

func TestBackfillTakesTheProjectFromTheNewestDirectoryThatExists(t *testing.T) {
	alpha, beta := projectDir(t, "alpha"), projectDir(t, "beta")
	gone := filepath.Join(t.TempDir(), "gone")
	for name, c := range map[string]struct{ first, last, want string }{
		"the last one":      {alpha, beta, "beta"},
		"the last is gone":  {alpha, gone, "alpha"},
		"the first is gone": {gone, beta, "beta"},
		"all are gone":      {filepath.Join(gone, "older"), filepath.Join(gone, "worktree"), "worktree"},
	} {
		x := newTranscript(t)
		x.cwd = c.first
		x.tools(5)
		x.cwd = c.last
		dir := newConfigDir(t)
		dir.add("s1", over, x.tools(5).end("done"))
		db := newDB(t)
		backfilled(t, db, dir)
		if r := oneSession(t, db); r.Project != c.want {
			t.Errorf("%s: project = %q, want %q", name, r.Project, c.want)
		}
	}
}

func TestBackfillNamesTheDirectoriesThatAreGone(t *testing.T) {
	root := t.TempDir()
	worktree := filepath.Join(root, "repo-worktrees", "telemetry")
	if err := os.MkdirAll(filepath.Dir(worktree), 0o755); err != nil {
		t.Fatal(err)
	}
	c := newConfigDir(t)
	c.add("s1", over, worked(t, worktree, "one"))
	c.add("s2", over, worked(t, worktree, "two"))
	c.add("s3", over, worked(t, projectDir(t, "alpha"), "three"))
	db := newDB(t)
	note := "these directories are gone, so their episodes get the project named here; a .memorycard file in a directory above one names another:\n  " + worktree + ": "
	if out, want := backfilled(t, db, c, "--dry-run"), "episodes to create: 3\n  telemetry: 2\n  alpha: 1\n"+note+"telemetry\n"; out != want {
		t.Errorf("dry run =\n%s\nwant\n%s", out, want)
	}
	if err := os.WriteFile(filepath.Join(filepath.Dir(worktree), ".memorycard"), []byte("repo\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, want := backfilled(t, db, c), "episodes created: 3\n  repo: 2\n  alpha: 1\n"+note+"repo\n"; out != want {
		t.Errorf("run =\n%s\nwant\n%s", out, want)
	}
}

func TestBackfillReadsASessionFoundTwiceOnce(t *testing.T) {
	cwd := projectDir(t, "alpha")
	older, newer := newConfigDir(t), newConfigDir(t)
	older.add("s1", 2*over, worked(t, cwd, "the older copy"))
	newer.add("s1", over, worked(t, cwd, "the newer copy"))
	db := newDB(t)
	code, out, errOut := backfill(t, db, nil, "--dir", older.path, "--dir", newer.path, "--dry-run")
	if want := "episodes to create: 1\n  alpha: 1\n"; code != 0 || out != want || errOut != "" {
		t.Errorf("dry run: code=%d out=%q err=%q, want %q", code, out, errOut, want)
	}
	if code, _, errOut := backfill(t, db, nil, "--dir", older.path, "--dir", newer.path); code != 0 {
		t.Fatalf("backfill: %q", errOut)
	}
	if r := oneSession(t, db); !strings.Contains(r.Body, "the newer copy") {
		t.Errorf("body = %q, want the transcript written last", r.Body)
	}
}

func TestBackfillReadsTheDefaultConfigDirectory(t *testing.T) {
	named := newConfigDir(t)
	named.add("s1", over, worked(t, projectDir(t, "alpha"), "done"))
	home := t.TempDir()
	inHome := configDir{t, filepath.Join(home, ".claude")}
	inHome.add("s2", over, worked(t, projectDir(t, "beta"), "done"))
	for name, c := range map[string]struct {
		env  map[string]string
		want string
	}{
		"CLAUDE_CONFIG_DIR": {map[string]string{"CLAUDE_CONFIG_DIR": named.path, "HOME": home}, "episodes to create: 1\n  alpha: 1\n"},
		"~/.claude":         {map[string]string{"HOME": home}, "episodes to create: 1\n  beta: 1\n"},
	} {
		if code, out, errOut := backfill(t, newDB(t), c.env, "--dry-run"); code != 0 || out != c.want || errOut != "" {
			t.Errorf("%s: code=%d out=%q err=%q, want %q", name, code, out, errOut, c.want)
		}
	}
}

func TestBackfillRefusesWhatItCannotRead(t *testing.T) {
	for name, c := range map[string]struct {
		args []string
		code int
	}{
		"an argument":                    {[]string{"now"}, 2},
		"an unknown flag":                {[]string{"--force"}, 2},
		"a directory without projects":   {[]string{"--dir", t.TempDir()}, 1},
		"a directory that is not there":  {[]string{"--dir", "/nonexistent/claude"}, 1},
		"one good and one bad directory": {[]string{"--dir", newConfigDir(t).path, "--dir", "/nonexistent/claude"}, 1},
	} {
		db := newDB(t)
		code, out, errOut := backfill(t, db, nil, c.args...)
		if code != c.code || out != "" || strings.TrimSpace(errOut) == "" || strings.Contains(errOut, "session ingest") {
			t.Errorf("%s: code=%d out=%q err=%q, want exit %d with the reason on stderr", name, code, out, errOut, c.code)
		}
		if _, err := os.Stat(db); err == nil {
			t.Errorf("%s: the store was opened", name)
		}
	}
}

func TestBackfillNeverEmbedsAndSaysHowToIndex(t *testing.T) {
	var batches []int
	srv := embedServer(t, &batches)
	on := map[string]string{"MEMORYCARD_EMBED": "on", "MEMORYCARD_OLLAMA_URL": srv.URL}
	c := newConfigDir(t)
	c.add("s1", over, worked(t, projectDir(t, "alpha"), "done"))
	db := newDB(t)
	code, out, errOut := backfill(t, db, on, "--dir", c.path)
	if want := "episodes created: 1\n  alpha: 1\nrun `memorycard embed` to index them\n"; code != 0 || out != want || errOut != "" {
		t.Errorf("code=%d out=%q err=%q, want %q", code, out, errOut, want)
	}
	if len(batches) != 0 {
		t.Errorf("the embedder got %d requests, want none", len(batches))
	}
}

func TestBackfillHoldsTheEpisodesFromAHostedEmbedder(t *testing.T) {
	srv := &textsServer{}
	hosted := srv.start(t)
	hostedByStandIn(t)
	c := newConfigDir(t)
	c.add("s1", over, worked(t, projectDir(t, "alpha"), "SHIPPED the parser"))
	db := newDB(t)
	code, out, errOut := backfill(t, db, hosted, "--dir", c.path)
	want := "episodes created: 1\n  alpha: 1\nthey are held, not sent to " + standInHost + "; `memorycard embed --send-stored` sends them\n"
	if code != 0 || out != want || errOut != "" {
		t.Errorf("code=%d out=%q err=%q, want %q", code, out, errOut, want)
	}
	if code, _, errOut := runEnv(t, db, hosted, "", "embed"); code != 0 {
		t.Fatalf("embed: %q", errOut)
	}
	if sent := srv.sent(); strings.Contains(sent, "SHIPPED the parser") {
		t.Fatalf("a plain embed sent the episode of a past session:\n%s", sent)
	}
	if code, _, errOut := runEnv(t, db, hosted, "", "embed", "--send-stored"); code != 0 {
		t.Fatalf("embed --send-stored: %q", errOut)
	}
	if sent := srv.sent(); !strings.Contains(sent, "SHIPPED the parser") {
		t.Errorf("embed --send-stored did not send the episode:\n%s", sent)
	}
}

// A backfilled session may be resumed. Its end makes the episode again, in the
// project the episode is in, and leaves it held.
func TestSessionEndMakesABackfilledEpisodeAgain(t *testing.T) {
	for name, proj := range map[string]string{"the same project": "", "another project": "work"} {
		t.Run(name, func(t *testing.T) {
			srv := &textsServer{}
			hosted := srv.start(t)
			hostedByStandIn(t)
			cwd := projectDir(t, "alpha")
			x := worked(t, cwd, "BEFORE the resume")
			c := newConfigDir(t)
			c.add("s1", over, x)
			db := newDB(t)
			if code, _, errOut := backfill(t, db, hosted, "--dir", c.path); code != 0 {
				t.Fatalf("backfill: %q", errOut)
			}

			path := c.add("s1", 0, x.prompt("seguí").end("AFTER the resume"))
			env := map[string]string{"MEMORYCARD_PROJECT": proj}
			for k, v := range hosted {
				env[k] = v
			}
			if code, out, errOut := sessionEnd(t, db, env, endEvent(t, path, map[string]any{"cwd": cwd})); code != 0 || out != "" || errOut != "" {
				t.Fatalf("session end: code=%d out=%q err=%q", code, out, errOut)
			}
			r := oneSession(t, db)
			if r.Project != "alpha" || !strings.HasPrefix(r.Title, "Session 2026-12-10 · alpha · ") ||
				!strings.Contains(r.Body, "BEFORE the resume") || !strings.Contains(r.Body, "AFTER the resume") {
				t.Errorf("row = %+v, want the episode of alpha with both turn ends", r)
			}
			if code, _, errOut := runEnv(t, db, env, "", "embed"); code != 0 {
				t.Fatalf("embed: %q", errOut)
			}
			if sent := srv.sent(); strings.Contains(sent, "the resume") {
				t.Fatalf("a plain embed sent the episode of a past session:\n%s", sent)
			}
			if code, _, errOut := runEnv(t, db, env, "", "embed", "--send-stored"); code != 0 {
				t.Fatalf("embed --send-stored: %q", errOut)
			}
			if sent := srv.sent(); !strings.Contains(sent, "AFTER the resume") {
				t.Errorf("embed --send-stored did not send the episode:\n%s", sent)
			}
		})
	}
}
