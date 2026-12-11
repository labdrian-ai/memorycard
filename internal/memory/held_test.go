package memory

import (
	"context"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/labdrian-ai/memorycard/internal/embed"
	"github.com/labdrian-ai/memorycard/internal/store"
)

// hostedAt is a real OpenAI client for model at the remote URL
// https://host/v1, whose requests all go to rs.
func hostedAt(t *testing.T, rs *recordingServer, model, host string) embed.Embedder {
	t.Helper()
	e, err := embed.Config{Provider: "openai", Model: model, URL: "https://" + host + "/v1", APIKey: "FAKE-API-KEY-0000"}.New()
	if err != nil {
		t.Fatal(err)
	}
	target, _ := url.Parse(rs.URL)
	e.(*embed.OpenAI).HTTP.Transport = toServer{target}
	return e
}

// sentText is every text the server has received so far.
func sentText(rs *recordingServer) string { return strings.Join(rs.bodies, "\n") }

// storedBefore saves the memories alpha, bravo and charlie without an embedder.
func storedBefore(t *testing.T, s *Service) []int64 {
	t.Helper()
	var ids []int64
	for _, w := range []string{"alpha", "bravo", "charlie"} {
		ids = append(ids, save(t, s, SaveInput{Project: "p", Title: w + " title", Body: w + " body"}).ID)
	}
	return ids
}

func drain(t *testing.T, s *Service) {
	t.Helper()
	for i := 0; i < 20; i++ {
		n, err := s.EmbedPending(context.Background(), 10)
		if err != nil {
			t.Fatal(err)
		}
		if n == 0 {
			return
		}
	}
	t.Fatal("EmbedPending does not reach 0")
}

func held(t *testing.T, s *Service) int {
	t.Helper()
	n, err := s.HeldCount(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func TestStoredMemoriesAreHeldFromAHostedEmbedder(t *testing.T) {
	ctx := context.Background()
	rs := newRecordingServer()
	defer rs.Close()
	s := newSvc(t)
	storedBefore(t, s)
	emb := hostedAt(t, rs, "m", "embed.example")
	if err := s.HoldStored(ctx, emb); err != nil {
		t.Fatal(err)
	}
	s.SetEmbedder(emb)

	// A save after the record is sent, at once and when deferred.
	save(t, s, SaveInput{Project: "p", Title: "delta title", Body: "delta body"})
	save(t, s, SaveInput{Project: "p", Title: "echo title", Body: "echo body", DeferEmbed: true})
	drain(t, s)
	if n, err := s.CatchUp(ctx); err != nil || n != 0 {
		t.Fatalf("CatchUp = %d, %v", n, err)
	}
	got := sentText(rs)
	for _, w := range []string{"delta", "echo"} {
		if !strings.Contains(got, w) {
			t.Errorf("%s was not sent", w)
		}
	}
	for _, w := range []string{"alpha", "bravo", "charlie"} {
		if strings.Contains(got, w) {
			t.Errorf("%s was stored before the record and was sent", w)
		}
	}
	if n := held(t, s); n != 3 {
		t.Errorf("held = %d, want 3", n)
	}

	// With the explicit step they go out, and nothing is held after.
	s.SendStored()
	drain(t, s)
	for _, w := range []string{"alpha", "bravo", "charlie"} {
		if !strings.Contains(sentText(rs), w) {
			t.Errorf("%s was not sent with SendStored", w)
		}
	}
	if n := held(t, s); n != 0 {
		t.Errorf("held after sending = %d, want 0", n)
	}
}

func TestCatchUpSendsNothingStoredBefore(t *testing.T) {
	ctx := context.Background()
	rs := newRecordingServer()
	defer rs.Close()
	s := newSvc(t)
	storedBefore(t, s)
	emb := hostedAt(t, rs, "m", "embed.example")
	if err := s.HoldStored(ctx, emb); err != nil {
		t.Fatal(err)
	}
	s.SetEmbedder(emb)
	save(t, s, SaveInput{Project: "p", Title: "delta title", Body: "delta body", DeferEmbed: true})
	if n, err := s.CatchUp(ctx); err != nil || n != 1 {
		t.Fatalf("CatchUp = %d, %v, want the one saved after the record", n, err)
	}
	if got := sentText(rs); strings.Contains(got, "alpha") || !strings.Contains(got, "delta") {
		t.Errorf("sent %q", got)
	}
}

func TestNoRecordHoldsEverything(t *testing.T) {
	ctx := context.Background()
	rs := newRecordingServer()
	defer rs.Close()
	s := newSvc(t)
	storedBefore(t, s)
	s.SetEmbedder(hostedAt(t, rs, "m", "embed.example"))
	save(t, s, SaveInput{Project: "p", Title: "delta title", Body: "delta body", DeferEmbed: true})
	drain(t, s)
	if n, err := s.CatchUp(ctx); err != nil || n != 0 {
		t.Fatalf("CatchUp = %d, %v", n, err)
	}
	if len(rs.bodies) != 0 {
		t.Errorf("requests with no record: %q", rs.bodies)
	}
	if n := held(t, s); n != 4 {
		t.Errorf("held = %d, want all 4", n)
	}
}

func TestEditedAfterTheRecordIsSentButPinningIsNot(t *testing.T) {
	ctx := context.Background()
	rs := newRecordingServer()
	defer rs.Close()
	s := newSvc(t)
	ids := storedBefore(t, s)
	emb := hostedAt(t, rs, "m", "embed.example")
	if err := s.HoldStored(ctx, emb); err != nil {
		t.Fatal(err)
	}
	// Edited with no embedder (as when its embedding failed): the vector is
	// dropped and the version row is later than the record.
	body := "alpha body, edited"
	if _, err := s.Update(ctx, ids[0], UpdateInput{Body: &body}); err != nil {
		t.Fatal(err)
	}
	yes, no := true, false
	if _, err := s.Update(ctx, ids[1], UpdateInput{Pinned: &yes}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Update(ctx, ids[2], UpdateInput{Archive: &yes}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Update(ctx, ids[2], UpdateInput{Archive: &no}); err != nil {
		t.Fatal(err)
	}
	s.SetEmbedder(emb)
	if n := held(t, s); n != 2 {
		t.Errorf("held = %d, want 2 (bravo and charlie)", n)
	}
	drain(t, s)
	got := sentText(rs)
	if !strings.Contains(got, "alpha body, edited") {
		t.Errorf("the edited memory was not sent: %q", got)
	}
	if strings.Contains(got, "bravo") || strings.Contains(got, "charlie") {
		t.Errorf("a memory only pinned or restored was sent: %q", got)
	}
}

// The first hosted command writes the record and then edits, within the same
// second: the edit is still after the record. One at the very instant is not.
func TestAnEditIsAfterTheRecordWithinTheSameSecond(t *testing.T) {
	ctx := context.Background()
	rs := newRecordingServer()
	defer rs.Close()
	for name, c := range map[string]struct {
		record, edit time.Duration // after a whole second
		held         int
	}{
		"later, record on the second":   {0, time.Millisecond, 2},
		"later, more digits":            {100 * time.Millisecond, 120 * time.Millisecond, 2},
		"later, fewer digits":           {120 * time.Millisecond, 200 * time.Millisecond, 2},
		"same instant":                  {120 * time.Millisecond, 120 * time.Millisecond, 3},
		"earlier, edit on the second":   {time.Millisecond, 0, 3},
		"earlier, the edit more digits": {200 * time.Millisecond, 120 * time.Millisecond, 3},
	} {
		s := newSvc(t)
		ids := storedBefore(t, s)
		second := time.Date(2026, 12, 11, 10, 0, 5, 0, time.UTC)
		emb := hostedAt(t, rs, "m", "embed.example")
		s.now = func() time.Time { return second.Add(c.record) }
		if err := s.HoldStored(ctx, emb); err != nil {
			t.Fatal(err)
		}
		s.now = func() time.Time { return second.Add(c.edit) }
		body := "alpha body, edited"
		if _, err := s.Update(ctx, ids[0], UpdateInput{Body: &body}); err != nil {
			t.Fatal(err)
		}
		s.SetEmbedder(emb)
		if n := held(t, s); n != c.held {
			t.Errorf("%s: held = %d, want %d", name, n, c.held)
		}
	}
}

// A save that changes nothing returns the id of an old memory, and its caller
// passes that id to be embedded: it is still held.
func TestEmbeddingByIDLeavesAHeldMemoryOut(t *testing.T) {
	ctx := context.Background()
	rs := newRecordingServer()
	defer rs.Close()
	s := newSvc(t)
	ids := storedBefore(t, s)
	emb := hostedAt(t, rs, "m", "embed.example")
	if err := s.HoldStored(ctx, emb); err != nil {
		t.Fatal(err)
	}
	s.SetEmbedder(emb)
	if n, err := s.EmbedFirstWindows(ctx, ids); err != nil || n != 0 {
		t.Errorf("EmbedFirstWindows = %d, %v, want 0", n, err)
	}
	if n, err := s.EmbedMemories(ctx, ids); err != nil || n != 0 {
		t.Errorf("EmbedMemories = %d, %v, want 0", n, err)
	}
	if len(rs.bodies) != 0 {
		t.Errorf("held memories were sent: %q", rs.bodies)
	}
}

// Every hosted command calls HoldStored: with the record there, it must not
// wait for another process that is writing.
func TestARecordedDestinationNeedsNoWriteLock(t *testing.T) {
	ctx := context.Background()
	rs := newRecordingServer()
	defer rs.Close()
	path := filepath.Join(t.TempDir(), "memory.db")
	var svcs []*Service
	for range 2 {
		db, err := store.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		svcs = append(svcs, New(db))
	}
	emb := hostedAt(t, rs, "m", "embed.example")
	if err := svcs[0].HoldStored(ctx, emb); err != nil {
		t.Fatal(err)
	}
	tx, err := svcs[1].db.SQL().Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`insert into events(at, tool, project) values ('', '', '')`); err != nil {
		t.Fatal(err)
	}
	if err := svcs[0].HoldStored(ctx, emb); err != nil {
		t.Errorf("HoldStored while another process writes: %v", err)
	}
}

func TestAnotherModelOrHostHoldsAgain(t *testing.T) {
	ctx := context.Background()
	rs := newRecordingServer()
	defer rs.Close()
	s := newSvc(t)
	storedBefore(t, s)
	first := hostedAt(t, rs, "m", "embed.example")
	if err := s.HoldStored(ctx, first); err != nil {
		t.Fatal(err)
	}
	s.SetEmbedder(first)
	s.SendStored()
	drain(t, s)
	s.sendStored = false // the step is per process; the next destinations start held
	if n := held(t, s); n != 0 {
		t.Fatalf("held after sending = %d", n)
	}
	save(t, s, SaveInput{Project: "p", Title: "delta title", Body: "delta body"})
	before := len(rs.bodies)

	for name, emb := range map[string]embed.Embedder{
		"another model": hostedAt(t, rs, "m2", "embed.example"),
		"another host":  hostedAt(t, rs, "m", "other.example"),
	} {
		// What the first destination embedded is gone, as if the store
		// came from another machine: all four are pending again.
		if _, err := s.db.SQL().Exec(`delete from vectors`); err != nil {
			t.Fatal(err)
		}
		if err := s.HoldStored(ctx, emb); err != nil {
			t.Fatal(err)
		}
		s.SetEmbedder(emb)
		if n := held(t, s); n != 4 {
			t.Errorf("%s: held = %d, want all 4", name, n)
		}
		drain(t, s)
		if len(rs.bodies) != before {
			t.Errorf("%s: %d requests were sent for held memories", name, len(rs.bodies)-before)
		}
	}
	// The record never moves: a second call keeps the first id.
	if err := s.HoldStored(ctx, first); err != nil {
		t.Fatal(err)
	}
	if n := count(t, s, `select max_id from embed_destinations where model = 'openai:m' and host = 'embed.example'`); n != 3 {
		t.Errorf("recorded id = %d, want 3", n)
	}
	if n := count(t, s, `select count(*) from embed_destinations`); n != 3 {
		t.Errorf("records = %d, want 3", n)
	}
}

func TestEmptyStoreRecordsZero(t *testing.T) {
	rs := newRecordingServer()
	defer rs.Close()
	s := newSvc(t)
	if err := s.HoldStored(context.Background(), hostedAt(t, rs, "m", "embed.example")); err != nil {
		t.Fatal(err)
	}
	if n := count(t, s, `select count(*) from embed_destinations where max_id = 0`); n != 1 {
		t.Errorf("records of 0 = %d, want 1", n)
	}
}

func TestNothingIsHeldOrRecordedWithoutAHostedEmbedder(t *testing.T) {
	ctx := context.Background()
	rs := newRecordingServer()
	defer rs.Close()
	local, err := embed.Config{Provider: "openai", Model: "m", URL: rs.URL + "/v1"}.New()
	if err != nil {
		t.Fatal(err)
	}
	ollama, err := embed.Config{Provider: "ollama", Model: "bge-m3", URL: "https://remote.example"}.New()
	if err != nil {
		t.Fatal(err)
	}
	for name, emb := range map[string]embed.Embedder{"loopback": local, "ollama": ollama, "none": nil} {
		s := newSvc(t)
		storedBefore(t, s)
		if err := s.HoldStored(ctx, emb); err != nil {
			t.Fatal(err)
		}
		s.SetEmbedder(emb)
		if n := count(t, s, `select count(*) from embed_destinations`); n != 0 {
			t.Errorf("%s: records = %d, want 0", name, n)
		}
		if n := held(t, s); n != 0 {
			t.Errorf("%s: held = %d, want 0", name, n)
		}
	}
}
