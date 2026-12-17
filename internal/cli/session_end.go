package cli

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/labdrian-ai/memorycard/internal/memory"
)

const (
	// episodeBytes caps an episode's body, and the turn ends added after a
	// compaction summary.
	episodeBytes = 8 * 1024
	// episodeToolCalls is how many tool calls a session needs to get an episode.
	episodeToolCalls = 10
	// sinceCompaction opens the turn ends added after a compaction summary. What
	// follows it is replaced when the same session ends again.
	sinceCompaction = "\n\n## Turn ends since the last compaction"
)

// facts is what an episode needs from a session's transcript.
type facts struct {
	entrypoint  string
	toolCalls   int
	turnEnds    []string // redacted, oldest first
	compacted   bool
	compactedAt int // how many turn ends came before the last compaction
	recap       string
	aiTitle     string
	customTitle string
	cwds        []string  // the working directories of the session, in order
	lastAt      time.Time // when the agent last wrote something
}

var (
	typeKey   = []byte(`"type":"`)
	factTypes = [][]byte{[]byte(`assistant"`), []byte(`system"`), []byte(`ai-title"`), []byte(`custom-title"`)}
)

// mayHoldFacts reports whether line names, at any depth, the type of a record
// that holds facts. Most of a transcript's bytes are tool results and API
// requests, so only these lines are decoded, and each is searched once.
func mayHoldFacts(line []byte) bool {
	for {
		i := bytes.Index(line, typeKey)
		if i < 0 {
			return false
		}
		line = line[i+len(typeKey):]
		for _, t := range factTypes {
			if bytes.HasPrefix(line, t) {
				return true
			}
		}
	}
}

type transcriptRecord struct {
	Type        string          `json:"type"`
	Subtype     string          `json:"subtype"`
	Entrypoint  string          `json:"entrypoint"`
	CWD         string          `json:"cwd"`
	Timestamp   string          `json:"timestamp"`
	IsSidechain bool            `json:"isSidechain"`
	IsAPIError  bool            `json:"isApiErrorMessage"`
	Content     json.RawMessage `json:"content"`
	AITitle     string          `json:"aiTitle"`
	CustomTitle string          `json:"customTitle"`
	Message     struct {
		Model      string          `json:"model"`
		StopReason string          `json:"stop_reason"`
		Content    json.RawMessage `json:"content"`
	} `json:"message"`
}

// readFacts reads a Claude Code transcript. A line that is not a record it
// understands is passed over.
func readFacts(path string) (facts, error) {
	var f facts
	file, err := os.Open(path)
	if err != nil {
		return f, err
	}
	defer file.Close()
	r := bufio.NewReaderSize(file, 1<<20)
	var long []byte
	for {
		line, err := r.ReadSlice('\n')
		if err == bufio.ErrBufferFull {
			long = append(long, line...)
			continue
		}
		if len(long) > 0 {
			line = append(long, line...)
			long = long[:0]
		}
		if mayHoldFacts(line) {
			f.add(line)
		}
		if err == io.EOF {
			return f, nil
		}
		if err != nil {
			return f, err
		}
	}
}

func (f *facts) add(line []byte) {
	var rec transcriptRecord
	if json.Unmarshal(line, &rec) != nil || rec.IsSidechain {
		return
	}
	switch rec.Type {
	case "ai-title":
		if t := clean(rec.AITitle); t != "" {
			f.aiTitle = t
		}
	case "custom-title":
		if t := clean(rec.CustomTitle); t != "" {
			f.customTitle = t
		}
	case "system":
		switch rec.Subtype {
		case "compact_boundary":
			f.compacted, f.compactedAt = true, len(f.turnEnds)
		case "away_summary":
			var s string
			if json.Unmarshal(rec.Content, &s) == nil {
				if s = clean(s); s != "" {
					f.recap = s
				}
			}
		}
	case "assistant":
		if f.entrypoint == "" {
			f.entrypoint = rec.Entrypoint
		}
		if rec.CWD != "" && (len(f.cwds) == 0 || f.cwds[len(f.cwds)-1] != rec.CWD) {
			f.cwds = append(f.cwds, rec.CWD)
		}
		var blocks []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		}
		if json.Unmarshal(rec.Message.Content, &blocks) != nil {
			return
		}
		var texts []string
		for _, b := range blocks {
			switch b.Type {
			case "tool_use":
				f.toolCalls++
			case "text":
				texts = append(texts, b.Text)
			}
		}
		// An API error, such as a usage limit, and "No response requested." are
		// written as assistant messages too; neither is something the agent said.
		if rec.IsAPIError || rec.Message.Model == "<synthetic>" {
			return
		}
		if t, err := time.Parse(time.RFC3339Nano, rec.Timestamp); err == nil && t.After(f.lastAt) {
			f.lastAt = t.UTC().Truncate(time.Second)
		}
		if rec.Message.StopReason != "end_turn" {
			return
		}
		if t := clean(strings.Join(texts, "\n\n")); t != "" {
			f.turnEnds = append(f.turnEnds, t)
		}
	}
}

// clean redacts s whole, before anything cuts it: a secret or a <private>
// block that lost its end to a cut would no longer be recognised.
func clean(s string) string {
	s = strings.TrimSpace(memory.RedactSecrets(s))
	if memory.BlankAfterRedaction(s) {
		return ""
	}
	return s
}

// turnEndSections renders the newest of ends that fit in budget bytes, oldest
// first, each under heading and its number. When not even the newest fits, it
// is cut.
func turnEndSections(ends []string, heading string, budget int) string {
	var out string
	for i := len(ends) - 1; i >= 0; i-- {
		s := fmt.Sprintf("\n\n%s Turn %d\n%s", heading, i+1, ends[i])
		if len(s)+len(out) > budget {
			if out == "" {
				out = cutBytes(s, max(budget, 0))
			}
			break
		}
		out = s + out
	}
	return out
}

var (
	// episodeStart matches the body of an episode: the date line, then the recap
	// or a turn end. A compaction summary has its own sections there.
	episodeStart = regexp.MustCompile(`^Date: [^\n]*\n\n## (?:Recap|Turn \d+)\n`)
	// addedTurnEnds matches where the turn ends added to a compaction summary
	// begin. The heading alone is not enough: a summary may quote it.
	addedTurnEnds = regexp.MustCompile(regexp.QuoteMeta(sinceCompaction) + `\n\n### Turn \d+\n`)
)

// withTurnEnds is a compaction summary with ends, the turn ends since the
// compaction, after it and in place of those an earlier end of the session
// added. ok is false when there are none or no room for them.
func withTurnEnds(summary string, ends []string) (body string, ok bool) {
	if at := addedTurnEnds.FindAllStringIndex(summary, -1); len(at) > 0 {
		summary = summary[:at[len(at)-1][0]]
	}
	room := min(episodeBytes, memory.HardCapBytes-len(summary)) - len(sinceCompaction)
	if len(ends) == 0 || room < 256 {
		return "", false
	}
	return summary + sinceCompaction + turnEndSections(ends, "###", room), true
}

// what names the session in its title: Claude Code's title, else the recap,
// else the longest turn end.
func (f *facts) what() string {
	text := f.customTitle
	if text == "" {
		text = f.aiTitle
	}
	if text == "" {
		text = f.recap
	}
	if text == "" {
		for _, t := range f.turnEnds {
			if len(t) > len(text) {
				text = t
			}
		}
	}
	return cutRunes(strings.TrimSpace(strings.TrimLeft(firstLine(text), "#")), titleRunes)
}

// noEpisode says why the session gets no episode, or nothing when it gets one.
func (f *facts) noEpisode() string {
	switch {
	case f.entrypoint != "cli" && f.entrypoint != "":
		return reasonHeadless
	case f.toolCalls < episodeToolCalls:
		return reasonShort
	case f.entrypoint == "" || (f.recap == "" && len(f.turnEnds) == 0):
		return reasonSilent
	}
	return ""
}

// memoryOf is the title and body of the episode of the session ev names, which
// is of project proj and started at start.
func (f *facts) memoryOf(proj string, start time.Time, ev hookEvent) (title, body string) {
	body = cutBytes(memory.RedactSecrets(dateLine(start, ev)), episodeBytes)
	if f.recap != "" {
		body += cutBytes("\n\n## Recap\n"+f.recap, episodeBytes-len(body))
	}
	body += turnEndSections(f.turnEnds, "##", episodeBytes-len(body))
	return sessionTitle(start, proj, memory.RedactSecrets(f.what())), body
}

// episode saves the memory of the session one SessionEnd event closes. It does
// not embed: Claude Code gives the hook 1.5 seconds, and the embed that runs at
// the next session start indexes it.
func (a *app) episode(ctx context.Context) error {
	var ev hookEvent
	if err := json.NewDecoder(a.in).Decode(&ev); err != nil {
		return fmt.Errorf("unreadable hook event: %w", err)
	}
	if ev.AgentID != "" {
		return nil
	}
	id := strings.TrimSpace(ev.SessionID)
	if id == "" {
		return fmt.Errorf("missing session_id")
	}
	if ev.TranscriptPath == "" {
		return fmt.Errorf("missing transcript_path")
	}
	f, err := readFacts(ev.TranscriptPath)
	if err != nil {
		return fmt.Errorf("unreadable transcript: %w", err)
	}
	if f.noEpisode() != "" {
		return nil
	}

	proj := a.projectOf(ev.CWD)
	svc, _, closeDB, err := a.open()
	if err != nil {
		return err
	}
	defer closeDB()
	a.noticeText(svc)

	in := memory.SaveInput{Project: proj, Scope: "project", Type: "session_summary",
		TopicKey: "session/" + id, DeferEmbed: true}
	old, found, err := svc.TopicHolder(ctx, in.Project, in.Scope, in.TopicKey)
	if err != nil {
		return err
	}
	if found {
		// The session may have been filed from another directory than this one.
		in.Project = old.Project
	}
	switch {
	case !found:
	case old.Status != "active":
		return nil // a save would restore what was archived
	case episodeStart.MatchString(old.Body):
		// An earlier end of this session, or a backfill, made it, so it is made
		// again, and stays held if it was.
		in.KeepHeld = old.Held
	case old.Held:
		return nil // an edit would mark its whole text for the hosted provider
	case f.compacted && strings.HasPrefix(old.Body, "Date: "):
		body, ok := withTurnEnds(old.Body, f.turnEnds[f.compactedAt:])
		if !ok {
			return nil
		}
		in.Title, in.Body = old.Title, body
		_, err = svc.Save(ctx, in)
		return err
	default:
		return nil // a summary someone else wrote under the session's key
	}

	start, ok := transcriptStart(ev.TranscriptPath)
	if !ok {
		start = time.Now().UTC().Truncate(time.Second)
	}
	in.Title, in.Body = f.memoryOf(in.Project, start, ev)
	_, err = svc.Save(ctx, in)
	return err
}
