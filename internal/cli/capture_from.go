package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/labdrian-ai/memorycard/internal/project"
)

// hasFromFlag reports whether args carry the --from flag of capture.
func hasFromFlag(args []string) bool {
	for _, s := range args {
		if s == "--" {
			return false
		}
		if n := strings.TrimLeft(s, "-"); n != s && len(s)-len(n) <= 2 && (n == "from" || strings.HasPrefix(n, "from=")) {
			return true
		}
	}
	return false
}

// subagentEvent is the part of a Claude Code SubagentStop or PostToolUse event
// that capture reads.
type subagentEvent struct {
	Event               string `json:"hook_event_name"`
	CWD                 string `json:"cwd"`
	AgentTranscriptPath string `json:"agent_transcript_path"`
	TranscriptPath      string `json:"transcript_path"`
	AgentID             string `json:"agent_id"`
	LastAssistantMsg    string `json:"last_assistant_message"`
	ToolName            string `json:"tool_name"`
	ToolInput           struct {
		Message string `json:"message"`
	} `json:"tool_input"`
}

// subagentTranscript is the subagent's own transcript. SubagentStop names it;
// PostToolUse(SubagentHandback) names only the parent's transcript and the
// agent_id, and Claude Code keeps the subagent's next to it, in
// <parent without .jsonl>/subagents/agent-<agent_id>.jsonl. That layout is
// observed, not documented: the path is used only when the file exists.
func (ev subagentEvent) subagentTranscript() string {
	if ev.AgentTranscriptPath != "" || ev.TranscriptPath == "" || ev.AgentID == "" ||
		strings.ContainsAny(ev.AgentID, `/\`) {
		return ev.AgentTranscriptPath
	}
	p := filepath.Join(strings.TrimSuffix(ev.TranscriptPath, ".jsonl"), "subagents", "agent-"+ev.AgentID+".jsonl")
	if _, err := os.Stat(p); err != nil {
		return ""
	}
	return p
}

// text is the subagent's report the event carries, or why it carries none.
func (ev subagentEvent) text() (string, error) {
	var text string
	switch {
	case ev.Event == "SubagentStop":
		text = ev.LastAssistantMsg
	case ev.Event == "PostToolUse" && ev.ToolName == "SubagentHandback":
		text = ev.ToolInput.Message
	default:
		return "", fmt.Errorf("not a subagent report: %s %s", ev.Event, ev.ToolName)
	}
	if strings.TrimSpace(text) == "" {
		return "", fmt.Errorf("%s carries no text", ev.Event)
	}
	return text, nil
}

// captureFrom is "capture --from claude-subagent": it reads a Claude Code hook
// event on stdin and captures the subagent's report with the rules of plain
// capture. A hook must never fail the session: every outcome of a valid --from
// exits 0, with the reason on stderr when nothing was saved.
func (a *app) captureFrom(args []string) (code int) {
	fs := a.flags("capture")
	from := fs.String("from", "", "hook event format: claude-subagent")
	if fs.Parse(args) != nil {
		return 2
	}
	if *from != "claude-subagent" {
		fmt.Fprintf(a.err, "unknown --from %q (want claude-subagent)\n", *from)
		return 2
	}
	defer func() {
		if r := recover(); r != nil {
			fmt.Fprintf(a.err, "capture skipped: %v\n", r)
			code = 0
		}
	}()
	if code := a.captureEvent(context.Background()); code != 0 {
		fmt.Fprintln(a.err, "capture: the event was not saved whole")
	}
	return 0
}

// captureEvent saves the learnings of one hook event; its code is that of the
// save, which captureFrom turns into exit 0.
func (a *app) captureEvent(ctx context.Context) int {
	b, err := io.ReadAll(a.in)
	if err != nil {
		return a.fail(err)
	}
	var ev subagentEvent
	if err := json.Unmarshal(b, &ev); err != nil {
		fmt.Fprintf(a.err, "capture skipped: unreadable hook event: %v\n", err)
		return 0
	}
	text, err := ev.text()
	if err != nil {
		fmt.Fprintf(a.err, "capture skipped: %v\n", err)
		return 0
	}
	items := keyLearnings(text)
	if len(items) == 0 {
		if hasLearningsHeading(text) {
			fmt.Fprintln(a.err, "capture skipped: the Key Learnings block has no numbered or bulleted items")
		} else {
			fmt.Fprintln(a.err, "capture skipped: no Key Learnings block")
		}
		return 0
	}
	svc, _, closeDB, err := a.open()
	if err != nil {
		return a.fail(err)
	}
	defer closeDB()
	a.noticeText(svc)

	// The project is the event's cwd, worktree to main checkout, as session
	// ingest resolves it; the transcript may move it to the repository the
	// subagent worked in.
	proj, wd := a.getenv("MEMORYCARD_PROJECT"), ev.CWD
	if wd != "" {
		proj = project.ResolveMain(wd, proj)
	} else {
		proj, wd = a.project(), ""
		if d, err := os.Getwd(); err == nil {
			wd = d
		}
	}
	return a.saveLearnings(ctx, svc, items, a.captureProjectAt(proj, wd, ev.subagentTranscript()))
}
