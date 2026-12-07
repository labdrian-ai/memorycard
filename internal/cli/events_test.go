package cli

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/labdrian-ai/memorycard/internal/store"
)

type loggedEvent struct {
	tool, project, query string
	ids                  []int64
	digest               int
}

// readEvents opens the database the CLI wrote and returns its usage log.
func readEvents(t *testing.T, path string) []loggedEvent {
	t.Helper()
	db, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	rows, err := db.SQL().Query(`select tool, project, query, ids, digest from events order by id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []loggedEvent
	for rows.Next() {
		var e loggedEvent
		var ids string
		if err := rows.Scan(&e.tool, &e.project, &e.query, &ids, &e.digest); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal([]byte(ids), &e.ids); err != nil {
			t.Fatal(err)
		}
		out = append(out, e)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestSearchGetAndContextEachWriteOneEvent(t *testing.T) {
	db := newDB(t)
	run(t, db, "", "save", "--title", "Rollout plan", "--body", "canary first, then region by region", "--type", "decision")
	run(t, db, "", "save", "--title", "Cache policy", "--body", "use LRU with a five minute TTL", "--type", "decision")
	if got := readEvents(t, db); len(got) != 0 {
		t.Fatalf("saves wrote %d events, want none", len(got))
	}

	if code, out, errOut := run(t, db, "", "search", "canary", "rollout"); code != 0 || !strings.Contains(out, "#1") || errOut != "" {
		t.Fatalf("search: code=%d out=%q err=%q", code, out, errOut)
	}
	got := readEvents(t, db)
	if len(got) != 1 || got[0].tool != "search" || got[0].project != "p" || got[0].query != "canary rollout" ||
		len(got[0].ids) == 0 || got[0].ids[0] != 1 {
		t.Fatalf("after search: %+v, want one search event for project p, query %q, first id 1", got, "canary rollout")
	}

	if code, _, _ := run(t, db, "", "get", "2"); code != 0 {
		t.Fatal("get failed")
	}
	got = readEvents(t, db)
	if len(got) != 2 || got[1].tool != "get" || got[1].project != "p" || got[1].query != "" ||
		len(got[1].ids) != 1 || got[1].ids[0] != 2 {
		t.Fatalf("after get: %+v, want a get event with the opened id 2", got)
	}

	if code, out, _ := run(t, db, "", "context", "--query", "canary"); code != 0 || !strings.Contains(out, "top hits") {
		t.Fatalf("context: code=%d out=%q", code, out)
	}
	got = readEvents(t, db)
	if len(got) != 3 || got[2].tool != "context" || got[2].project != "p" || got[2].query != "canary" || got[2].digest != 2 || len(got[2].ids) < 3 || got[2].ids[2] != 1 {
		t.Fatalf("after context: %+v, want a context event for query canary with the two digest ids, then the hit #1, and digest 2", got)
	}

	run(t, db, "", "context")
	got = readEvents(t, db)
	if len(got) != 4 || got[3].query != "" || len(got[3].ids) != 2 || got[3].digest != 2 {
		t.Errorf("context without a query: %+v, want an empty query and the two digest ids", got[len(got)-1])
	}
}

func TestSearchAcrossProjectsLogsAnEmptyProject(t *testing.T) {
	db := newDB(t)
	run(t, db, "", "save", "--title", "Rollout plan", "--body", "canary first")
	run(t, db, "", "search", "--project", "", "canary")
	got := readEvents(t, db)
	if len(got) != 1 || got[0].project != "" || len(got[0].ids) != 1 {
		t.Errorf("events = %+v, want one search over every project with one id", got)
	}
}

func TestFailedCommandsAndOtherVerbsWriteNoEvent(t *testing.T) {
	db := newDB(t)
	run(t, db, "", "save", "--title", "T", "--body", "B")
	if code, _, _ := run(t, db, "", "get", "99"); code == 0 {
		t.Fatal("get of a missing id did not fail")
	}
	if code, _, _ := run(t, db, "", "search", "  "); code == 0 {
		t.Fatal("search of a blank query did not fail")
	}
	run(t, db, "", "list", "--topic-prefix", "x")
	run(t, db, "", "stats")
	if got := readEvents(t, db); len(got) != 0 {
		t.Errorf("failed commands, list and stats wrote %d events, want none: %+v", len(got), got)
	}
}

func TestFailingLogWriteDoesNotFailTheCommand(t *testing.T) {
	db := newDB(t)
	run(t, db, "", "save", "--title", "Rollout plan", "--body", "canary first")
	handle, err := store.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := handle.SQL().Exec(`drop table events`); err != nil {
		t.Fatal(err)
	}
	handle.Close()
	for _, args := range [][]string{{"search", "canary"}, {"get", "1"}, {"context", "--query", "canary"}} {
		code, out, errOut := run(t, db, "", args...)
		if code != 0 || !strings.Contains(out, "Rollout plan") {
			t.Errorf("%v with the log table gone: code=%d out=%q, want the normal answer", args, code, out)
		}
		if !strings.Contains(errOut, "usage log") {
			t.Errorf("%v: stderr = %q, want a warning that the usage log failed", args, errOut)
		}
	}
}

// The ids are logged in the order the answer shows them, not sorted: here the
// best match has the highest id.
func TestSearchEventKeepsTheRankOrderShown(t *testing.T) {
	db := newDB(t)
	run(t, db, "", "save", "--title", "Rollout notes", "--body", "one mention of canary among many other words about regions and waves of traffic")
	run(t, db, "", "save", "--title", "Cache policy", "--body", "use LRU with a five minute TTL")
	run(t, db, "", "save", "--title", "Canary canary", "--body", "canary canary canary canary")
	code, out, errOut := run(t, db, "", "search", "canary")
	if code != 0 {
		t.Fatalf("search: code=%d err=%q", code, errOut)
	}
	var shown []int64
	for _, line := range strings.Split(out, "\n") {
		var id int64
		if strings.HasPrefix(line, "#") {
			if _, err := fmt.Sscanf(line, "#%d", &id); err == nil {
				shown = append(shown, id)
			}
		}
	}
	got := readEvents(t, db)
	if len(got) != 1 || len(shown) < 2 || len(got[0].ids) != len(shown) {
		t.Fatalf("logged %+v, shown %v, want one event with the same ids", got, shown)
	}
	for i := range shown {
		if got[0].ids[i] != shown[i] {
			t.Fatalf("logged ids %v, shown %v, want the same order", got[0].ids, shown)
		}
	}
	if shown[0] < shown[1] {
		t.Errorf("shown order %v is ascending by id: the test cannot tell rank order from id order", shown)
	}
}
