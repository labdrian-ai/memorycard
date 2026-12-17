package cli

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/labdrian-ai/memorycard/internal/embed"
	"github.com/labdrian-ai/memorycard/internal/memory"
	"github.com/labdrian-ai/memorycard/internal/project"
)

const backfillUsage = "usage: memorycard session backfill [--dry-run] [--dir DIR ...]"

// stillOpen is how long after its transcript was written a session is taken
// to be open. Sessions sit idle for long: of 369 interactive ones measured on
// 2026-12-17, 44 % went on after an hour of silence, 29 % after six hours and
// 8 % after a day.
const stillOpen = 24 * time.Hour

// Why a session gets no episode, in the order the counts are printed.
const (
	reasonTaken      = "already have a memory"
	reasonHeadless   = "headless"
	reasonShort      = "fewer than 10 tool calls"
	reasonSilent     = "nothing said"
	reasonOpen       = "written in the last 24 hours"
	reasonUnreadable = "unreadable transcript"
)

var reasons = []string{reasonTaken, reasonHeadless, reasonShort, reasonSilent, reasonOpen, reasonUnreadable}

// sessionFile is the transcript of one session on disk.
type sessionFile struct {
	id, path string
	written  time.Time
}

// transcriptsIn lists the sessions under the projects directory of each Claude
// Code config directory, by id. A session found twice is its file written last.
func transcriptsIn(dirs []string) ([]sessionFile, error) {
	byID := map[string]sessionFile{}
	for _, dir := range dirs {
		root := filepath.Join(dir, "projects")
		projects, err := os.ReadDir(root)
		if err != nil {
			return nil, fmt.Errorf("no Claude Code transcripts in %s: %w", dir, err)
		}
		for _, p := range projects {
			files, err := os.ReadDir(filepath.Join(root, p.Name()))
			if err != nil {
				continue // a file among the project directories
			}
			for _, e := range files {
				id, ok := strings.CutSuffix(e.Name(), ".jsonl")
				if !ok || id == "" || strings.HasPrefix(id, "agent-") {
					continue // a subagent's transcript is not a session's
				}
				info, err := e.Info()
				if err != nil {
					continue // deleted since the directory was read
				}
				t := sessionFile{id: id, path: filepath.Join(root, p.Name(), e.Name()), written: info.ModTime()}
				if seen, dup := byID[id]; !dup || t.written.After(seen.written) {
					byID[id] = t
				}
			}
		}
	}
	out := make([]sessionFile, 0, len(byID))
	for _, t := range byID {
		out = append(out, t)
	}
	slices.SortFunc(out, func(a, b sessionFile) int { return cmp.Compare(a.id, b.id) })
	return out, nil
}

// past is the episode a session's transcript gives.
type past struct {
	in               memory.SaveInput
	created, updated time.Time
	// gone is the session's last directory when none it worked in exists.
	gone string
}

// pastEpisode builds the episode of the session in t, or returns why it has
// none. resolve names the project of a directory. err is set with
// reasonUnreadable.
func pastEpisode(t sessionFile, resolve func(string) string) (p past, reason string, err error) {
	f, err := readFacts(t.path)
	if err != nil {
		return p, reasonUnreadable, err
	}
	if reason := f.noEpisode(); reason != "" {
		return p, reason, nil
	}
	if len(f.cwds) == 0 {
		return p, reasonUnreadable, fmt.Errorf("no working directory in %s", t.path)
	}
	// The hook is given the directory the session ended in. That of a past one
	// may be gone, a removed worktree for one, and a gone directory resolves to
	// its own name: the last one that is still there is taken. When none is,
	// the run names the directory, so the person can name its project.
	cwd := f.cwds[len(f.cwds)-1]
	dir, gone := cwd, cwd
	for i := len(f.cwds) - 1; i >= 0; i-- {
		if info, err := os.Stat(f.cwds[i]); err == nil && info.IsDir() {
			dir, gone = f.cwds[i], ""
			break
		}
	}
	p.gone = gone
	proj := resolve(dir)

	start, ok := transcriptStart(t.path)
	if !ok {
		if start = f.lastAt; start.IsZero() {
			start = t.written.UTC().Truncate(time.Second)
		}
	}
	title, body := f.memoryOf(proj, start, hookEvent{CWD: cwd, TranscriptPath: t.path})
	p.in = memory.SaveInput{Project: proj, Scope: "project", Type: "session_summary",
		Title: title, Body: body, TopicKey: "session/" + t.id}
	p.created, p.updated = start, f.lastAt
	return p, "", nil
}

// backfill runs "session backfill": it saves the episode of every past session
// whose transcript is on disk and that has no memory yet. It is run by a
// person, so unlike the hooks it fails when it cannot do its work.
func (a *app) backfill(args []string) int {
	fs := a.flags("session backfill")
	var dirs repeatedFlag
	fs.Var(&dirs, "dir", "Claude Code config directory, repeatable")
	dryRun := fs.Bool("dry-run", false, "count the episodes and save nothing")
	if fs.Parse(args) != nil {
		return 2
	}
	if fs.NArg() > 0 {
		fmt.Fprintln(a.err, backfillUsage)
		return 2
	}
	if len(dirs) == 0 {
		dir := a.getenv("CLAUDE_CONFIG_DIR")
		if dir == "" {
			dir = filepath.Join(a.getenv("HOME"), ".claude")
		}
		dirs = repeatedFlag{dir}
	}
	// Before the store is opened: a mistyped directory changes nothing.
	sessions, err := transcriptsIn(dirs)
	if err != nil {
		return a.fail(err)
	}

	svc, emb, closeDB, err := a.open()
	if err != nil {
		return a.fail(err)
	}
	defer closeDB()
	a.noticeText(svc)

	// MEMORYCARD_PROJECT names the project of the caller, not of these sessions.
	projectOf := map[string]string{}
	resolve := func(dir string) string {
		if _, ok := projectOf[dir]; !ok {
			projectOf[dir] = project.ResolveMain(dir, "")
		}
		return projectOf[dir]
	}

	ctx := context.Background()
	made, none, gone := map[string]int{}, map[string]int{}, map[string]string{}
	var failed error
	for _, t := range sessions {
		reason, err := a.backfillOne(ctx, svc, t, *dryRun, resolve, made, gone)
		if reason == "" && err != nil {
			failed = err
			break
		}
		if err != nil {
			fmt.Fprintf(a.err, "%s: %v\n", t.path, err)
		}
		if reason != "" {
			none[reason]++
		}
	}
	// Also after a failure: what was saved before it stays saved.
	a.printBackfill(*dryRun, made, none)
	if len(gone) > 0 {
		fmt.Fprintln(a.out, "these directories are gone, so their episodes get the project named here; a .memorycard file in a directory above one names another:")
		for _, dir := range slices.Sorted(maps.Keys(gone)) {
			fmt.Fprintf(a.out, "  %s: %s\n", dir, gone[dir])
		}
	}
	if failed != nil {
		return a.fail(failed)
	}
	if !*dryRun && len(made) > 0 {
		switch {
		case embed.Hosted(emb):
			fmt.Fprintf(a.out, "they are held, not sent to %s; `memorycard embed --send-stored` sends them\n", embed.Host(emb))
		case emb != nil:
			fmt.Fprintln(a.out, "run `memorycard embed` to index them")
		}
	}
	return 0
}

// backfillOne saves the episode of one session and counts it in made under its
// project, and in gone the directory of one whose directories are all gone, or
// returns why the session got none. An error with no reason is the store's and
// ends the run.
func (a *app) backfillOne(ctx context.Context, svc *memory.Service, t sessionFile, dryRun bool,
	resolve func(string) string, made map[string]int, gone map[string]string) (reason string, err error) {
	// Asked first, so a session that has its memory is not read at all.
	taken, err := svc.TopicTaken(ctx, "session/"+t.id)
	switch {
	case err != nil:
		return "", err
	case taken:
		return reasonTaken, nil
	case time.Since(t.written) < stillOpen:
		return reasonOpen, nil
	}
	p, reason, err := pastEpisode(t, resolve)
	if reason != "" {
		return reason, err
	}
	if !dryRun {
		saved, err := svc.SavePast(ctx, p.in, p.created, p.updated)
		if err != nil {
			return "", fmt.Errorf("session %s: %w", t.id, err)
		}
		if !saved {
			return reasonTaken, nil
		}
	}
	made[p.in.Project]++
	if p.gone != "" {
		gone[p.gone] = p.in.Project
	}
	return "", nil
}

func (a *app) printBackfill(dryRun bool, made, none map[string]int) {
	var names []string
	total := 0
	for name, n := range made {
		names = append(names, name)
		total += n
	}
	slices.SortFunc(names, func(x, y string) int {
		return cmp.Or(cmp.Compare(made[y], made[x]), cmp.Compare(x, y))
	})
	label := "episodes created"
	if dryRun {
		label = "episodes to create"
	}
	fmt.Fprintf(a.out, "%s: %d\n", label, total)
	for _, name := range names {
		fmt.Fprintf(a.out, "  %s: %d\n", name, made[name])
	}
	without := 0
	for _, n := range none {
		without += n
	}
	if without == 0 {
		return
	}
	fmt.Fprintf(a.out, "sessions without a new episode: %d\n", without)
	for _, r := range reasons {
		if none[r] > 0 {
			fmt.Fprintf(a.out, "  %s: %d\n", r, none[r])
		}
	}
}
