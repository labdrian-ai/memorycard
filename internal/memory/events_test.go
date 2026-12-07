package memory

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

type loggedEvent struct {
	at, tool, project, query string
	ids                      []int64
	digest                   int
	score                    *float64
}

func readEvents(t *testing.T, s *Service) []loggedEvent {
	t.Helper()
	rows, err := s.db.SQL().Query(`select at, tool, project, query, ids, digest, score from events order by id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []loggedEvent
	for rows.Next() {
		var e loggedEvent
		var ids string
		if err := rows.Scan(&e.at, &e.tool, &e.project, &e.query, &ids, &e.digest, &e.score); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal([]byte(ids), &e.ids); err != nil {
			t.Fatalf("ids %q: %v", ids, err)
		}
		out = append(out, e)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestLogEventStoresTheEvent(t *testing.T) {
	s := newSvc(t)
	ctx := context.Background()
	score := 0.97
	for _, e := range []Event{
		{Tool: EventSearch, Project: "p", Query: "¿qué canary?", IDs: []int64{7, 3, 9}},
		{Tool: EventGet, Project: "p", IDs: []int64{3}},
		{Tool: EventSearch, Project: "", Query: "nothing", IDs: nil},
		{Tool: "capture_skip", Project: "p", Query: "a skipped item", IDs: []int64{3}, Score: &score},
	} {
		if err := s.LogEvent(ctx, e); err != nil {
			t.Fatalf("LogEvent(%+v): %v", e, err)
		}
	}
	got := readEvents(t, s)
	if len(got) != 4 {
		t.Fatalf("%d events, want 4", len(got))
	}
	first := got[0]
	if first.tool != EventSearch || first.project != "p" || first.query != "¿qué canary?" ||
		len(first.ids) != 3 || first.ids[0] != 7 || first.ids[1] != 3 || first.ids[2] != 9 || first.score != nil {
		t.Errorf("first event = %+v, want the search with ids 7,3,9 in rank order and no score", first)
	}
	if first.at == "" || first.at >= got[1].at {
		t.Errorf("times %q then %q, want a time that grows", first.at, got[1].at)
	}
	if got[1].query != "" || len(got[1].ids) != 1 || got[1].ids[0] != 3 {
		t.Errorf("get event = %+v, want no query and the id 3", got[1])
	}
	if got[2].project != "" || got[2].ids == nil || len(got[2].ids) != 0 {
		t.Errorf("empty search event = %+v, want all projects and an empty id list", got[2])
	}
	if got[3].score == nil || *got[3].score != 0.97 {
		t.Errorf("skip event score = %v, want 0.97", got[3].score)
	}
}

func TestLogEventRejectsAnEventWithoutATool(t *testing.T) {
	s := newSvc(t)
	if err := s.LogEvent(context.Background(), Event{Project: "p"}); err == nil {
		t.Error("an event with no tool was accepted")
	}
	if got := readEvents(t, s); len(got) != 0 {
		t.Errorf("%d events stored, want none", len(got))
	}
}

// The benchmarks and the acceptance run call the service directly, so the
// service must never write the log: only an entry point does.
func TestServiceReadsWriteNoEvent(t *testing.T) {
	s := newSvc(t)
	ctx := context.Background()
	save(t, s, SaveInput{Project: "p", Title: "Rollout plan", Body: "canary first, then region by region"})
	if _, err := s.Search(ctx, SearchInput{Query: "canary", Project: "p"}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Get(ctx, 1); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Context(ctx, "p", ContextBudgetBytes); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ContextSearch(ctx, "p", "canary"); err != nil {
		t.Fatal(err)
	}
	if got := readEvents(t, s); len(got) != 0 {
		t.Errorf("service reads wrote %d events, want none: %+v", len(got), got)
	}
}

func TestLogEventKeepsTheDigestCount(t *testing.T) {
	s := newSvc(t)
	ctx := context.Background()
	if err := s.LogEvent(ctx, Event{Tool: EventContext, Project: "p", Query: "q", IDs: []int64{5, 4, 9, 2}, Digest: 2}); err != nil {
		t.Fatal(err)
	}
	if err := s.LogEvent(ctx, Event{Tool: EventSearch, Project: "p", Query: "q", IDs: []int64{1}}); err != nil {
		t.Fatal(err)
	}
	got := readEvents(t, s)
	if len(got) != 2 || got[0].digest != 2 || got[1].digest != 0 {
		t.Errorf("digest counts = %+v, want 2 for the context event and 0 for the search", got)
	}
	for _, e := range []Event{
		{Tool: EventContext, IDs: []int64{1}, Digest: 2},
		{Tool: EventContext, IDs: []int64{1}, Digest: -1},
	} {
		if err := s.LogEvent(ctx, e); err == nil {
			t.Errorf("LogEvent(%+v) accepted a digest count outside its ids", e)
		}
	}
	if got := readEvents(t, s); len(got) != 2 {
		t.Errorf("%d events stored, want 2", len(got))
	}
}

func TestLogEventRedactsPrivateBlocksInTheQuery(t *testing.T) {
	s := newSvc(t)
	if err := s.LogEvent(context.Background(), Event{Tool: EventSearch, Project: "p", Query: "deploy <private>hunter2</private> key"}); err != nil {
		t.Fatal(err)
	}
	got := readEvents(t, s)
	if len(got) != 1 || strings.Contains(got[0].query, "hunter2") || !strings.Contains(got[0].query, "deploy") {
		t.Errorf("stored query = %+v, want it without the private block", got)
	}
}

// Another process holding the write lock (an import) must not hold a search
// up for the store's 5 s busy timeout: the log gives up after logTimeout.
func TestLogEventGivesUpWhileAnotherWriterHoldsTheLock(t *testing.T) {
	s := newSvc(t)
	tx, err := s.db.SQL().Begin() // an immediate transaction: it holds the write lock
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	start := time.Now()
	err = s.LogEvent(context.Background(), Event{Tool: EventSearch, Project: "p", Query: "q"})
	took := time.Since(start)
	if err == nil {
		t.Fatal("LogEvent succeeded while another connection held the write lock")
	}
	if took > 3*time.Second {
		t.Errorf("LogEvent waited %v for the lock, want about %v", took, logTimeout)
	}
}
