package cli

import (
	"strconv"
	"strings"
	"testing"

	"github.com/labdrian-ai/memorycard/internal/store"
)

// memoryRows dumps the memories table, to see that a command left it alone.
func memoryRows(t *testing.T, path string) string {
	t.Helper()
	db, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	rows, err := db.SQL().Query(`select id, project, type, title, body, coalesce(topic_key,''), status, use_count, updated_at from memories order by id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var b strings.Builder
	for rows.Next() {
		var id, use int
		var project, typ, title, body, key, status, upd string
		if err := rows.Scan(&id, &project, &typ, &title, &body, &key, &status, &use, &upd); err != nil {
			t.Fatal(err)
		}
		b.WriteString(strings.Join([]string{project, typ, title, body, key, status, upd, strconv.Itoa(use)}, "|"))
		b.WriteString("\n")
	}
	return b.String()
}

func TestNamesPrintsCountsOnlyAndWritesNothing(t *testing.T) {
	db := newDB(t)
	for _, args := range [][]string{
		{"--title", "Secrettitle `zorbname`", "--body", "see `hidden_body_name`", "--topic", "secretarea/secretkey/x"},
		{"--title", "Another `zorbname`", "--body", "text"},
	} {
		if code, _, errOut := run(t, db, "", append([]string{"save", "--type", "learning"}, args...)...); code != 0 {
			t.Fatalf("save: %s", errOut)
		}
	}
	if code, _, errOut := run(t, db, "", "save", "--project", "other", "--type", "learning", "--title", "Elsewhere `zorbname`", "--body", "b"); code != 0 {
		t.Fatalf("save: %s", errOut)
	}
	before := memoryRows(t, db)

	code, out, errOut := run(t, db, "", "names") // MEMORYCARD_EMBED=off
	if code != 0 || errOut != "" {
		t.Fatalf("names: code=%d err=%q", code, errOut)
	}
	for _, want := range []string{"project: p\nmemories: 2 (0 session summaries left out)\n", "names: 3\n", "held by 2 memories or more: 1, in 2 memories (100%)\n", "share 1%\n", "share 10%\n", "\ndecided link rule: ", "  pairs 1, linked memories 2, median 1\n  groups 1, memories in them 2, largest 2\n"} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
	_, all, _ := run(t, db, "", "names", "--project", "")
	if !strings.Contains(all, "  pairs 1, linked memories 2, median 1\n  groups 1, memories in them 2, largest 2\n") {
		t.Errorf("every project lacks its decided counts:\n%s", all)
	}
	if !strings.HasPrefix(all, "every project: 2 projects\nmemories: 3 ") {
		t.Errorf("every project:\n%s", all)
	}
	for _, o := range []string{out, all} {
		for _, secret := range []string{"Secret", "secret", "zorb", "hidden", "Another", "Elsewhere"} {
			if strings.Contains(o, secret) {
				t.Errorf("output holds %q:\n%s", secret, o)
			}
		}
	}
	if got := len(readEvents(t, db)); got != 0 {
		t.Errorf("names wrote %d events", got)
	}
	if after := memoryRows(t, db); after != before {
		t.Errorf("memories changed:\nbefore %q\nafter  %q", before, after)
	}
}

func TestNamesRejectsBadArguments(t *testing.T) {
	db := newDB(t)
	for _, args := range [][]string{{"names", "extra"}, {"names", "--project", "p", "extra"}, {"names", "--nope"}} {
		if code, out, errOut := run(t, db, "", args...); code != 2 || out != "" || errOut == "" {
			t.Errorf("%v: code=%d out=%q err=%q, want 2 and a message on stderr", args, code, out, errOut)
		}
	}
	if _, _, errOut := run(t, db, "", "names", "extra"); !strings.Contains(errOut, "usage: memorycard names [--project P]") {
		t.Errorf("stderr lacks the usage line: %q", errOut)
	}
}

func TestNamesOnAnEmptyStore(t *testing.T) {
	code, out, errOut := run(t, newDB(t), "", "names")
	if code != 0 || errOut != "" || out != "project: p\nmemories: 0 (0 session summaries left out)\n" {
		t.Errorf("code=%d out=%q err=%q", code, out, errOut)
	}
}
