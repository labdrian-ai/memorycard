package mcpserver

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/labdrian-ai/memorycard/internal/memory"
	"github.com/labdrian-ai/memorycard/internal/store"
)

// connectDB is connect with the store handle, to read the usage log back.
func connectDB(t *testing.T, project string) (*mcp.ClientSession, *store.DB) {
	t.Helper()
	db, err := store.Open(filepath.Join(t.TempDir(), "memory.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	ctx := context.Background()
	st, ct := mcp.NewInMemoryTransports()
	ss, err := New(memory.New(db), project).Connect(ctx, st, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ss.Close() })
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "v0"}, nil).Connect(ctx, ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cs.Close() })
	return cs, db
}

type logged struct {
	tool, project, query string
	ids                  []int64
	digest               int
}

func events(t *testing.T, db *store.DB) []logged {
	t.Helper()
	rows, err := db.SQL().Query(`select tool, project, query, ids, digest from events order by id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []logged
	for rows.Next() {
		var e logged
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

func sameIDs(a []int64, b ...int64) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestSearchGetAndContextEachWriteOneEvent(t *testing.T) {
	cs, db := connectDB(t, "p")
	call(t, cs, "mem_save", map[string]any{"title": "Rollout plan", "body": "canary first, then region by region", "type": "decision"})
	call(t, cs, "mem_save", map[string]any{"title": "Cache policy", "body": "use LRU with a five minute TTL", "type": "decision"})
	if got := events(t, db); len(got) != 0 {
		t.Fatalf("saves wrote %d events, want none", len(got))
	}

	out, isErr := call(t, cs, "mem_search", map[string]any{"query": "canary"})
	if isErr || !strings.Contains(out, "#1") {
		t.Fatalf("search = %q (error=%v)", out, isErr)
	}
	got := events(t, db)
	if len(got) != 1 || got[0].tool != "search" || got[0].project != "p" || got[0].query != "canary" || len(got[0].ids) == 0 || got[0].ids[0] != 1 {
		t.Fatalf("after search: %+v, want one search event for project p, query canary, first id 1", got)
	}

	if _, isErr := call(t, cs, "mem_get", map[string]any{"id": 2}); isErr {
		t.Fatal("get failed")
	}
	got = events(t, db)
	if len(got) != 2 || got[1].tool != "get" || got[1].project != "p" || got[1].query != "" || !sameIDs(got[1].ids, 2) {
		t.Fatalf("after get: %+v, want a get event with the opened id 2", got)
	}

	out, isErr = call(t, cs, "mem_context", map[string]any{"query": "  canary  "})
	if isErr || !strings.Contains(out, "top hits") {
		t.Fatalf("context = %q (error=%v)", out, isErr)
	}
	got = events(t, db)
	if len(got) != 3 || got[2].tool != "context" || got[2].project != "p" || got[2].query != "canary" {
		t.Fatalf("after context: %+v, want a context event for query canary", got)
	}
	// The digest names both memories; the hits for the query follow them, and
	// the count says where the digest ends.
	if got[2].digest != 2 || len(got[2].ids) < 3 || (!sameIDs(got[2].ids[:2], 2, 1) && !sameIDs(got[2].ids[:2], 1, 2)) {
		t.Errorf("context ids = %v digest = %d, want the two digest lines first, then the hits, with digest 2", got[2].ids, got[2].digest)
	}
	if got[2].ids[2] != 1 {
		t.Errorf("context hits = %v, want the canary memory #1 as the first hit", got[2].ids[2:])
	}

	call(t, cs, "mem_context", map[string]any{})
	got = events(t, db)
	if len(got) != 4 || got[3].query != "" || len(got[3].ids) != 2 || got[3].digest != 2 {
		t.Errorf("context without a query: %+v, want an empty query and the two digest ids", got[len(got)-1])
	}
}

func TestFailedCallsAndOtherToolsWriteNoEvent(t *testing.T) {
	cs, db := connectDB(t, "p")
	call(t, cs, "mem_save", map[string]any{"title": "T", "body": "B"})
	if _, isErr := call(t, cs, "mem_get", map[string]any{"id": 99}); !isErr {
		t.Fatal("get of a missing id did not fail")
	}
	if _, isErr := call(t, cs, "mem_search", map[string]any{"query": "  "}); !isErr {
		t.Fatal("search of a blank query did not fail")
	}
	call(t, cs, "mem_update", map[string]any{"id": 1, "pinned": true})
	call(t, cs, "mem_session", map[string]any{"action": "start", "id": "s1"})
	if got := events(t, db); len(got) != 0 {
		t.Errorf("failed calls, update and session wrote %d events, want none: %+v", len(got), got)
	}
}

func TestFailingLogWriteDoesNotFailTheCall(t *testing.T) {
	cs, db := connectDB(t, "p")
	call(t, cs, "mem_save", map[string]any{"title": "Rollout plan", "body": "canary first"})
	if _, err := db.SQL().Exec(`drop table events`); err != nil {
		t.Fatal(err)
	}
	for name, args := range map[string]map[string]any{
		"mem_search":  {"query": "canary"},
		"mem_get":     {"id": 1},
		"mem_context": {"query": "canary"},
	} {
		out, isErr := call(t, cs, name, args)
		if isErr || !strings.Contains(out, "Rollout plan") {
			t.Errorf("%s with the log table gone = %q (error=%v), want the normal answer", name, out, isErr)
		}
	}
}

// The ids are logged in the order the answer shows them, not sorted: here the
// best match has the highest id.
func TestSearchEventKeepsTheRankOrderShown(t *testing.T) {
	cs, db := connectDB(t, "p")
	call(t, cs, "mem_save", map[string]any{"title": "Rollout notes", "body": "one mention of canary among many other words about regions and waves of traffic"})
	call(t, cs, "mem_save", map[string]any{"title": "Cache policy", "body": "use LRU with a five minute TTL"})
	call(t, cs, "mem_save", map[string]any{"title": "Canary canary", "body": "canary canary canary canary"})
	out, isErr := call(t, cs, "mem_search", map[string]any{"query": "canary"})
	if isErr {
		t.Fatalf("search = %q", out)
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
	got := events(t, db)
	if len(got) != 1 || len(shown) < 2 || !sameIDs(got[0].ids, shown...) {
		t.Fatalf("logged ids %+v, shown %v, want the same ids in the same order", got, shown)
	}
	if shown[0] < shown[1] {
		t.Errorf("shown order %v is ascending by id: the test cannot tell rank order from id order", shown)
	}
}
