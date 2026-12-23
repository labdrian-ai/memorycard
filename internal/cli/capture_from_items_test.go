package cli

import (
	"path/filepath"
	"strings"
	"testing"
)

// The hook form names a block without items as what it is, not as a report
// that has no block.
func TestCaptureFromSaysWhenABlockYieldsNoItems(t *testing.T) {
	for text, want := range map[string]string{
		`## Key Learnings\n\nnone today`: "has no numbered or bulleted items",
		`all done`:                       "no Key Learnings block",
	} {
		in := `{"hook_event_name":"SubagentStop","last_assistant_message":"` + text + `"}`
		code, _, errOut := run(t, filepath.Join(t.TempDir(), "m.db"), in, "capture", "--from", "claude-subagent")
		if code != 0 || !strings.Contains(errOut, want) {
			t.Errorf("%q: exit %d, stderr %q, want 0 and %q", text, code, errOut, want)
		}
	}
}
