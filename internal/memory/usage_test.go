package memory

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"
)

// at makes the next writes happen on the given day.
func at(s *Service, month time.Month, day int) {
	tick := time.Date(2026, month, day, 12, 0, 0, 0, time.UTC)
	s.now = func() time.Time { tick = tick.Add(time.Second); return tick }
}

func logAll(t *testing.T, s *Service, events ...Event) {
	t.Helper()
	for _, e := range events {
		if err := s.LogEvent(context.Background(), e); err != nil {
			t.Fatal(err)
		}
	}
}

func usageOf(t *testing.T, s *Service, in UsageInput) UsageReport {
	t.Helper()
	r, err := s.Usage(context.Background(), in)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func unreturnedIDs(r UsageReport) []int64 {
	var ids []int64
	for _, m := range r.NeverReturned {
		ids = append(ids, m.ID)
	}
	return ids
}

func learn(t *testing.T, s *Service, project, title string) int64 {
	t.Helper()
	return save(t, s, SaveInput{Project: project, Type: "learning", Title: title, Body: "body of " + title}).ID
}

func TestUsageCountsHitsAndOpensButNotDigestLines(t *testing.T) {
	s := newSvc(t)
	hit := learn(t, s, "p", "hit")
	digestOnly := learn(t, s, "p", "digest only")
	openedOnly := learn(t, s, "p", "opened only")
	archived := learn(t, s, "p", "archived")
	decision := save(t, s, SaveInput{Project: "p", Type: "decision", Title: "decision", Body: "b"}).ID
	if _, err := s.db.SQL().Exec(`update memories set status = 'archived' where id = ?`, archived); err != nil {
		t.Fatal(err)
	}
	logAll(t, s,
		Event{Tool: EventSearch, Project: "p", Query: "q", IDs: []int64{decision, hit}},
		Event{Tool: EventContext, Project: "p", Query: "q", IDs: []int64{digestOnly, hit, decision}, Digest: 2},
		Event{Tool: EventContext, Project: "p", IDs: []int64{digestOnly}, Digest: 1},
		Event{Tool: EventGet, Project: "p", IDs: []int64{openedOnly}},
		// A row of another tool is counted as an event, not as a return.
		Event{Tool: "capture", Project: "p", IDs: []int64{digestOnly}},
	)

	r := usageOf(t, s, UsageInput{Project: "p"})
	wantTools := []ToolCount{{"capture", 1}, {"context", 2}, {"get", 1}, {"search", 1}}
	if !reflect.DeepEqual(r.Tools, wantTools) {
		t.Errorf("tools = %+v, want %+v", r.Tools, wantTools)
	}
	// hit is in the search and in the digest of the context; the decision is a
	// search result and a context query hit; digestOnly was only ever listed.
	wantMemories := []MemoryUsage{
		{ID: decision, Type: "decision", Title: "decision", Returned: 2},
		{ID: hit, Type: "learning", Title: "hit", Returned: 1},
		{ID: openedOnly, Type: "learning", Title: "opened only", Opened: 1},
	}
	if !reflect.DeepEqual(r.Memories, wantMemories) {
		t.Errorf("memories = %+v, want %+v", r.Memories, wantMemories)
	}
	if want := []int64{digestOnly, openedOnly}; !reflect.DeepEqual(unreturnedIDs(r), want) {
		t.Errorf("never returned = %v, want %v", unreturnedIDs(r), want)
	}
	if r.Learnings != 3 {
		t.Errorf("learnings = %d, want the 3 active ones", r.Learnings)
	}
}

func TestUsageKeepsToThePeriod(t *testing.T) {
	s := newSvc(t)
	at(s, time.November, 1)
	early := learn(t, s, "p", "early")
	logAll(t, s, Event{Tool: EventSearch, Project: "p", IDs: []int64{early}})
	at(s, time.November, 10)
	logAll(t, s, Event{Tool: EventGet, Project: "p", IDs: []int64{early}})
	at(s, time.November, 20)
	late := learn(t, s, "p", "late")
	logAll(t, s, Event{Tool: EventSearch, Project: "p", IDs: []int64{late}})

	r := usageOf(t, s, UsageInput{Project: "p", Since: "2026-11-10", Until: "2026-11-10"})
	if r.First[:10] != "2026-11-10" || r.Last[:10] != "2026-11-10" {
		t.Errorf("log from %q to %q, want only the 10th", r.First, r.Last)
	}
	if want := []ToolCount{{"get", 1}}; !reflect.DeepEqual(r.Tools, want) {
		t.Errorf("tools = %+v, want %+v", r.Tools, want)
	}
	// The search of the 1st is outside the period, so early was not returned in
	// it; late did not exist yet.
	if want := []int64{early}; !reflect.DeepEqual(unreturnedIDs(r), want) || r.Learnings != 1 {
		t.Errorf("never returned = %v of %d, want %v of 1", unreturnedIDs(r), r.Learnings, want)
	}

	all := usageOf(t, s, UsageInput{Project: "p"})
	if len(all.NeverReturned) != 0 || all.Learnings != 2 {
		t.Errorf("whole log: never returned = %v of %d, want none of 2", unreturnedIDs(all), all.Learnings)
	}
}

func TestUsageOfAProjectCountsItsMemoriesWhoeverAsked(t *testing.T) {
	s := newSvc(t)
	mine := learn(t, s, "p", "mine")
	other := learn(t, s, "q", "other")
	logAll(t, s,
		Event{Tool: EventSearch, Project: "", IDs: []int64{mine, other}},
		Event{Tool: EventSearch, Project: "q", IDs: []int64{other}},
	)

	r := usageOf(t, s, UsageInput{Project: "p"})
	if len(r.Tools) != 0 {
		t.Errorf("tools = %+v, want none: no call was made for p", r.Tools)
	}
	if len(r.Memories) != 1 || r.Memories[0].ID != mine || r.Memories[0].Returned != 1 {
		t.Errorf("memories = %+v, want only #%d returned once", r.Memories, mine)
	}
	if len(r.NeverReturned) != 0 || r.Learnings != 1 {
		t.Errorf("never returned = %v of %d, want none of 1", unreturnedIDs(r), r.Learnings)
	}

	all := usageOf(t, s, UsageInput{})
	if want := []ToolCount{{"search", 2}}; !reflect.DeepEqual(all.Tools, want) || len(all.Memories) != 2 || all.Learnings != 2 {
		t.Errorf("every project: %+v, want 2 searches, 2 memories, 2 learnings", all)
	}
}

func TestUsageSaysWhyANeverReturnedLearningMayStillMatter(t *testing.T) {
	s := newSvc(t)
	opened := learn(t, s, "p", "opened")
	pinned := learn(t, s, "p", "pinned")
	embedded := learn(t, s, "p", "embedded")
	for _, q := range []string{
		`update memories set pinned = 1 where id = ?2`,
		`insert into vectors(memory_id, model, dim, vec) values (?3, 'm', 1, x'00000000')`,
	} {
		if _, err := s.db.SQL().Exec(q, opened, pinned, embedded); err != nil {
			t.Fatal(err)
		}
	}
	logAll(t, s,
		Event{Tool: EventGet, Project: "p", IDs: []int64{opened}},
		Event{Tool: EventGet, Project: "p", IDs: []int64{opened}},
		Event{Tool: EventContext, Project: "p"},
	)

	r := usageOf(t, s, UsageInput{Project: "p"})
	if r.Queries != 0 {
		t.Errorf("queries = %d, want 0: a get and a context without a query can return nothing", r.Queries)
	}
	var got []Unreturned
	for _, m := range r.NeverReturned {
		m.CreatedAt = ""
		got = append(got, m)
	}
	want := []Unreturned{
		{ID: opened, Title: "opened", Opened: 2, NoVector: true},
		{ID: pinned, Title: "pinned", Pinned: true, NoVector: true},
		{ID: embedded, Title: "embedded"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("never returned = %+v, want %+v", got, want)
	}

	logAll(t, s,
		Event{Tool: EventSearch, Project: "p", Query: "a"},
		Event{Tool: EventContext, Project: "p", Query: "b"},
		Event{Tool: EventSearch, Project: "", Query: "c"},
		Event{Tool: EventSearch, Project: "q", Query: "d"},
	)
	if got := usageOf(t, s, UsageInput{Project: "p"}).Queries; got != 3 {
		t.Errorf("queries for p = %d, want 3: its own two and the one over every project", got)
	}
	if got := usageOf(t, s, UsageInput{}).Queries; got != 4 {
		t.Errorf("queries for every project = %d, want 4", got)
	}
}

func TestUsageListsWhatCaptureSkippedNewestFirst(t *testing.T) {
	s := newSvc(t)
	low, high := 0.9, 0.99
	at(s, time.November, 1)
	logAll(t, s, Event{Tool: EventCapture, Project: "p", Query: "older", IDs: []int64{7}, Score: &low})
	at(s, time.November, 2)
	logAll(t, s,
		Event{Tool: EventCapture, Project: "p", Query: "newer", IDs: []int64{8}, Score: &high},
		Event{Tool: EventCapture, Project: "q", Query: "elsewhere", IDs: []int64{9}, Score: &high},
		Event{Tool: EventSearch, Project: "p", Query: "a search"},
	)
	skips := func(in UsageInput) []Skip {
		got := usageOf(t, s, in).Skipped
		for i := range got {
			got[i].At = got[i].At[:10]
		}
		return got
	}

	newer := Skip{At: "2026-11-02", Match: 8, Score: high, Text: "newer"}
	older := Skip{At: "2026-11-01", Match: 7, Score: low, Text: "older"}
	if got, want := skips(UsageInput{Project: "p"}), []Skip{newer, older}; !reflect.DeepEqual(got, want) {
		t.Errorf("skipped = %+v, want %+v", got, want)
	}
	if got, want := skips(UsageInput{Project: "p", Until: "2026-11-01"}), []Skip{older}; !reflect.DeepEqual(got, want) {
		t.Errorf("skipped until the 1st = %+v, want %+v", got, want)
	}
	if got := skips(UsageInput{}); len(got) != 3 {
		t.Errorf("skipped in every project = %+v, want all 3", got)
	}
}

// After a model change a search by meaning reads only the new model's vectors,
// so a learning that holds an old one cannot be reached by it.
func TestUsageCountsAVectorOfAnotherModelAsNotEmbedded(t *testing.T) {
	s := newSvc(t)
	old := learn(t, s, "p", "old model")
	current := learn(t, s, "p", "current model")
	s.SetEmbedder(&fakeEmbedder{model: "fake"})
	if _, err := s.db.SQL().Exec(`insert into vectors(memory_id, model, dim, vec)
		values (?, 'm', 1, x'00000000'), (?, 'fake', 1, x'00000000')`, old, current); err != nil {
		t.Fatal(err)
	}

	got := map[int64]bool{}
	for _, m := range usageOf(t, s, UsageInput{Project: "p"}).NeverReturned {
		got[m.ID] = m.NoVector
	}
	if want := map[int64]bool{old: true, current: false}; !reflect.DeepEqual(got, want) {
		t.Errorf("not embedded = %v, want %v", got, want)
	}
}

func TestUsageWritesNothingAndRejectsABadDate(t *testing.T) {
	s := newSvc(t)
	id := learn(t, s, "p", "one")
	logAll(t, s, Event{Tool: EventGet, Project: "p", IDs: []int64{id}})
	usageOf(t, s, UsageInput{Project: "p"})
	var uses, events int
	if err := s.db.SQL().QueryRow(`select (select use_count from memories where id = ?), (select count(*) from events)`, id).Scan(&uses, &events); err != nil {
		t.Fatal(err)
	}
	if uses != 0 || events != 1 {
		t.Errorf("after usage: use_count %d, %d events, want 0 and 1", uses, events)
	}

	_, err := s.Usage(context.Background(), UsageInput{Until: "yesterday"})
	var de *DateError
	if !errors.As(err, &de) || de.Field != "until" {
		t.Errorf("err = %v, want a DateError for until", err)
	}
}

// An about event is counted as an event of its own, but what it printed is not
// a return and not an open: the memory stays never-returned.
func TestUsageDoesNotCountAboutAsReturnedOrOpened(t *testing.T) {
	s := newSvc(t)
	shown := learn(t, s, "p", "shown by about")
	logAll(t, s, Event{Tool: "about", Project: "p", Query: "somename", IDs: []int64{shown}})
	r := usageOf(t, s, UsageInput{Project: "p"})
	if want := []ToolCount{{"about", 1}}; !reflect.DeepEqual(r.Tools, want) {
		t.Errorf("tools = %+v, want %+v", r.Tools, want)
	}
	if len(r.Memories) != 0 {
		t.Errorf("memories = %+v, want none: about is neither a return nor an open", r.Memories)
	}
	if want := []int64{shown}; !reflect.DeepEqual(unreturnedIDs(r), want) {
		t.Errorf("never returned = %v, want %v", unreturnedIDs(r), want)
	}
}

// usage prints the skipped learnings from the log, which holds a credential as
// it was captured: the report redacts it and the log keeps it.
func TestUsageRedactsCredentialsInSkippedLearnings(t *testing.T) {
	const text = "the runner uses glpat-AbCdEfGhIjKlMnOpQrSt to deploy"
	s := newSvc(t)
	at(s, 12, 1)
	logAll(t, s, skipped("p", text, 7))
	got := usageOf(t, s, UsageInput{Project: "p"}).Skipped
	if len(got) != 1 || got[0].Text != "the runner uses [REDACTED] to deploy" {
		t.Errorf("skipped = %+v", got)
	}
	var stored string
	if err := s.db.SQL().QueryRow(`select query from events`).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if stored != text {
		t.Errorf("the log changed: %q", stored)
	}
}
