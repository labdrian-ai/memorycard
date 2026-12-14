package cli

import (
	"strings"
	"testing"

	"github.com/labdrian-ai/memorycard/internal/store"
)

type eventRow struct{ tool, project, query, ids string }

func eventRows(t *testing.T, path string) []eventRow {
	t.Helper()
	db, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	rows, err := db.SQL().Query(`select tool, project, query, ids from events order by id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []eventRow
	for rows.Next() {
		var e eventRow
		if err := rows.Scan(&e.tool, &e.project, &e.query, &e.ids); err != nil {
			t.Fatal(err)
		}
		out = append(out, e)
	}
	return out
}

func saveAbout(t *testing.T, db, project, typ, title string) {
	t.Helper()
	if code, _, errOut := run(t, db, "", "save", "--project", project, "--type", typ, "--title", title, "--body", "b"); code != 0 {
		t.Fatalf("save: %s", errOut)
	}
}

func TestAboutPrintsTitleLinesAndLogsOneEvent(t *testing.T) {
	db := newDB(t)
	saveAbout(t, db, "p", "learning", "`alpha-one` old")        // 1
	saveAbout(t, db, "p", "decision", "`alpha-one` `beta-two`") // 2
	saveAbout(t, db, "p", "learning", "unrelated")              // 3
	saveAbout(t, db, "q", "learning", "`alpha-one` elsewhere")  // 4
	before := memoryRows(t, db)

	code, out, errOut := run(t, db, "", "about", "see", "`beta-two`", "and", "`alpha-one`")
	if code != 0 || errOut != "" {
		t.Fatalf("about: code=%d err=%q", code, errOut)
	}
	if want := "#2 decision: `alpha-one` `beta-two`\n#1 learning: `alpha-one` old\n"; out != want {
		t.Errorf("out = %q, want %q", out, want)
	}
	ev := eventRows(t, db)
	if len(ev) != 1 || ev[0] != (eventRow{"about", "p", "alpha-one beta-two", "[2,1]"}) {
		t.Errorf("events = %+v", ev)
	}
	if after := memoryRows(t, db); after != before {
		t.Errorf("memories changed:\n%s\nvs\n%s", before, after)
	}
}

func TestAboutNoMatchPrintsNothingAndLogsEvent(t *testing.T) {
	db := newDB(t)
	saveAbout(t, db, "p", "learning", "plain")
	code, out, errOut := run(t, db, "", "about", "`nothing-here`")
	if code != 0 || out != "" || errOut != "" {
		t.Fatalf("code=%d out=%q err=%q", code, out, errOut)
	}
	ev := eventRows(t, db)
	if len(ev) != 1 || ev[0] != (eventRow{"about", "p", "", "[]"}) {
		t.Errorf("events = %+v", ev)
	}
}

func TestAboutReadsStdinAndRejectsEmptyText(t *testing.T) {
	db := newDB(t)
	saveAbout(t, db, "p", "learning", "`alpha-one` x")
	code, out, _ := run(t, db, "work on `alpha-one`\n", "about")
	if code != 0 || out != "#1 learning: `alpha-one` x\n" {
		t.Errorf("stdin: code=%d out=%q", code, out)
	}
	for _, in := range []string{"", "  \n"} {
		code, out, errOut := run(t, db, in, "about")
		if code != 2 || out != "" || !strings.Contains(errOut, "usage: memorycard about [--project P] [<text>]") {
			t.Errorf("empty %q: code=%d out=%q err=%q", in, code, out, errOut)
		}
	}
	if code, _, _ := run(t, db, "", "about", "  "); code != 2 {
		t.Errorf("blank argument: code=%d, want 2", code)
	}
	if n := len(eventRows(t, db)); n != 1 {
		t.Errorf("%d events, want 1 (the empty calls log nothing)", n)
	}
}

func TestAboutProjectFlagAndEveryProject(t *testing.T) {
	db := newDB(t)
	saveAbout(t, db, "p", "learning", "`alpha-one` p")
	saveAbout(t, db, "q", "learning", "`alpha-one` q")
	_, out, _ := run(t, db, "", "about", "--project", "q", "`alpha-one`")
	if out != "#2 learning: `alpha-one` q\n" {
		t.Errorf("project q: %q", out)
	}
	_, out, _ = run(t, db, "", "about", "--project", "", "`alpha-one`")
	if out != "#2 learning: `alpha-one` q\n#1 learning: `alpha-one` p\n" {
		t.Errorf("every project: %q", out)
	}
	ev := eventRows(t, db)
	if len(ev) != 2 || ev[0].project != "q" || ev[1].project != "" {
		t.Errorf("events = %+v", ev)
	}
}

func TestAboutPrintsTenLines(t *testing.T) {
	db := newDB(t)
	for i := 0; i < 13; i++ {
		saveAbout(t, db, "p", "learning", "`shared-name` n"+strings.Repeat("x", i))
	}
	_, out, _ := run(t, db, "", "about", "`shared-name`")
	if n := strings.Count(out, "\n"); n != 10 {
		t.Errorf("%d lines, want 10", n)
	}
}
