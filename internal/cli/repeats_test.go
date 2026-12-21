package cli

import (
	"strings"
	"testing"

	"github.com/labdrian-ai/memorycard/internal/store"
)

func TestRepeatsListsTheTopicAndWritesNoEvent(t *testing.T) {
	db := newDB(t)
	run(t, db, "", "save", "--title", "Seed", "--body", "b", "--type", "learning")
	s, err := store.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	for i, q := range []struct{ at, text string }{
		{"2026-12-11T10:00:00Z", "alpha beta gamma"},
		{"2026-12-11T11:00:00Z", "alpha beta delta"},
		{"2026-12-12T10:00:00Z", "alpha beta kappa"},
	} {
		ids := "[]"
		if i == 0 {
			ids = "[1]"
		}
		if _, err := s.SQL().Exec(`insert into events(at, tool, project, query, ids, digest) values (?, 'search', 'p', ?, ?, 0)`, q.at, q.text, ids); err != nil {
			t.Fatal(err)
		}
	}
	s.Close()
	before := len(readEvents(t, db))

	code, out, errOut := run(t, db, "", "repeats")
	if code != 0 || errOut != "" {
		t.Fatalf("repeats: code=%d err=%q", code, errOut)
	}
	for _, want := range []string{"project: p\nquestion topics: 1\n", "q1: 3 questions on 2 days; most share: alpha, beta\n",
		"  2026-12-12 alpha beta kappa\n", "    #1 learning, by 1: Seed\n"} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
	if code, out, _ = run(t, db, "", "repeats", "--project", "", "--limit", "0"); code != 0 || !strings.HasPrefix(out, "every project\n") || !strings.Contains(out, "q1 [p]: ") {
		t.Errorf("every project: code=%d out=%q", code, out)
	}
	if got := len(readEvents(t, db)); got != before {
		t.Errorf("repeats wrote events: %d, want %d", got, before)
	}
}

func TestRepeatsBadArguments(t *testing.T) {
	db := newDB(t)
	for _, args := range [][]string{{"repeats", "--limit", "-1"}, {"repeats", "extra"}, {"repeats", "--nope"}} {
		code, out, errOut := run(t, db, "", args...)
		if code != 2 || out != "" || errOut == "" {
			t.Errorf("%v: code=%d out=%q err=%q", args, code, out, errOut)
		}
	}
}

func TestRepeatsListsFactTopicsAfterQuestionTopics(t *testing.T) {
	db := newDB(t)
	for _, title := range []string{"alpha beta gamma one", "alpha beta gamma two"} {
		run(t, db, "", "save", "--title", title, "--body", "b", "--type", "learning", "--project", "p")
	}
	s, err := store.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.SQL().Exec(`update memories set created_at = '2026-12-11T10:00:00Z' where id = 1`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SQL().Exec(`update memories set created_at = '2026-12-12T10:00:00Z' where id = 2`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SQL().Exec(`insert into events(at, tool, project, query, ids, digest) values ('2026-12-13T10:00:00Z', 'capture', 'p', 'same\nthing', '[2]', 0)`); err != nil {
		t.Fatal(err)
	}
	s.Close()
	before := len(readEvents(t, db))

	code, out, errOut := run(t, db, "", "repeats", "--project", "p")
	if code != 0 || errOut != "" {
		t.Fatalf("repeats: code=%d err=%q", code, errOut)
	}
	want := "project: p\nquestion topics: none\nfact topics: 1\n\nf1: 3 times on 3 days\n" +
		"  #1 2026-12-11 alpha beta gamma one\n  #2 2026-12-12 alpha beta gamma two\n  skipped 2026-12-13 same\\nthing\n"
	if out != want {
		t.Errorf("got:\n%s\nwant:\n%s", out, want)
	}
	if got := len(readEvents(t, db)); got != before {
		t.Errorf("repeats wrote events: %d, want %d", got, before)
	}
}
