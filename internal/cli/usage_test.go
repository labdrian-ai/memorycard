package cli

import (
	"strings"
	"testing"
)

func TestUsageReportsTheLogAndWritesNoEvent(t *testing.T) {
	db := newDB(t)
	run(t, db, "", "save", "--title", "Rollout plan", "--body", "canary first", "--type", "learning")
	run(t, db, "", "save", "--title", "Cache policy", "--body", "use LRU", "--type", "learning")
	run(t, db, "", "save", "--title", "Retry budget", "--body", "three tries", "--type", "learning")
	run(t, db, "", "search", "canary")
	run(t, db, "", "get", "1")
	before := len(readEvents(t, db))

	code, out, errOut := run(t, db, "", "usage", "--limit", "1")
	if code != 0 || errOut != "" {
		t.Fatalf("usage: code=%d err=%q", code, errOut)
	}
	for _, want := range []string{
		"project: p\n",
		"events: get 1, search 1\n",
		"queries for the project or every project: 1\n",
		"memories returned or opened: 1\n#1 learning: returned 1, opened 1: Rollout plan\n",
		"learnings never returned: 2 of 3 active (oldest 1 shown)\n#2 ",
		": Cache policy [not embedded]\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("usage output lacks %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "Retry budget") {
		t.Errorf("--limit 1 printed a second line:\n%s", out)
	}
	if code, out, _ = run(t, db, "", "usage", "--limit", "0"); code != 0 || !strings.Contains(out, "Retry budget") {
		t.Errorf("--limit 0: code=%d out=%q, want the whole list", code, out)
	}
	if got := len(readEvents(t, db)); got != before {
		t.Errorf("usage wrote events: %d, want %d", got, before)
	}
}

func TestUsageOfAnEmptyLog(t *testing.T) {
	db := newDB(t)
	code, out, errOut := run(t, db, "", "usage", "--project", "")
	want := "every project\nlog: no events in the period\nevents: none\nqueries for the project or every project: 0\n\n" +
		"memories returned or opened: 0\n\nlearnings never returned: 0 of 0 active\n" +
		"\nlearnings capture skipped: 0\n"
	if code != 0 || out != want || errOut != "" {
		t.Errorf("code=%d err=%q out=%q, want %q", code, errOut, out, want)
	}
}

func TestUsageRejectsBadArguments(t *testing.T) {
	db := newDB(t)
	for _, args := range [][]string{
		{"usage", "extra"},
		{"usage", "--limit", "-1"},
		{"usage", "--since", "yesterday"},
		{"usage", "--nope"},
	} {
		if code, out, errOut := run(t, db, "", args...); code != 2 || out != "" || errOut == "" {
			t.Errorf("%v: code=%d out=%q err=%q, want 2 and a message on stderr", args, code, out, errOut)
		}
	}
}
