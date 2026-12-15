package cli

import (
	"strings"
	"testing"
)

// A save made while --send-stored runs was never in the count it printed.
func TestSendStoredDoesNotSendWhatIsSavedOrEditedWhileItRuns(t *testing.T) {
	hostedByStandIn(t)
	db := threeStored(t)
	srv := &textsServer{}
	env := srv.start(t)
	during := false
	srv.printed = func() string { // runs while the first request is in flight
		during = true
		if code, _, e := run(t, db, "", "save", "--title", "late title", "--body", "written while sending"); code != 0 {
			t.Errorf("save: %q", e)
		}
		return ""
	}
	if code, _, e := runEnv(t, db, env, "", "embed", "--send-stored", "--limit", "1"); code != 0 {
		t.Fatalf("code=%d err=%q", code, e)
	}
	if !during {
		t.Fatal("nothing was saved during the run")
	}
	if got := srv.sent(); strings.Contains(got, "written while sending") || !strings.Contains(got, "charlie body") {
		t.Errorf("sent %q", got)
	}
}
