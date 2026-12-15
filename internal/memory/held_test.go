package memory

import (
	"context"
	"net/url"
	"strings"
	"testing"

	"github.com/labdrian-ai/memorycard/internal/embed"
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

// storedBefore saves the memories alpha, bravo and charlie while no hosted
// embedder is configured: they carry no mark.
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

func marks(t *testing.T, s *Service) int {
	t.Helper()
	return count(t, s, `select count(*) from embed_marks`)
}

func TestMemoriesSavedWithoutTheProviderAreHeld(t *testing.T) {
	ctx := context.Background()
	rs := newRecordingServer()
	defer rs.Close()
	s := newSvc(t)
	storedBefore(t, s)
	s.SetEmbedder(hostedAt(t, rs, "m", "embed.example"))

	// A save with the provider configured is sent, at once and when deferred.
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
			t.Errorf("%s was stored without the provider and was sent", w)
		}
	}
	if n := held(t, s); n != 3 {
		t.Errorf("held = %d, want 3", n)
	}

	// With the explicit step they go out, nothing is held after, and no mark
	// was written: an interrupted run would have left the rest held.
	if err := s.SendStored(context.Background()); err != nil {
		t.Fatal(err)
	}
	drain(t, s)
	for _, w := range []string{"alpha", "bravo", "charlie"} {
		if !strings.Contains(sentText(rs), w) {
			t.Errorf("%s was not sent with SendStored", w)
		}
	}
	if n := held(t, s); n != 0 {
		t.Errorf("held after sending = %d, want 0", n)
	}
	if n := marks(t, s); n != 2 {
		t.Errorf("marks = %d, want only the 2 of the saves", n)
	}
}

func TestCatchUpSendsOnlyWhatWasSavedWithTheProvider(t *testing.T) {
	ctx := context.Background()
	rs := newRecordingServer()
	defer rs.Close()
	s := newSvc(t)
	storedBefore(t, s)
	s.SetEmbedder(hostedAt(t, rs, "m", "embed.example"))
	save(t, s, SaveInput{Project: "p", Title: "delta title", Body: "delta body", DeferEmbed: true})
	if n, err := s.CatchUp(ctx); err != nil || n != 1 {
		t.Fatalf("CatchUp = %d, %v, want the one saved with the provider", n, err)
	}
	if got := sentText(rs); strings.Contains(got, "alpha") || !strings.Contains(got, "delta") {
		t.Errorf("sent %q", got)
	}
}

func TestAMissingMarkHolds(t *testing.T) {
	ctx := context.Background()
	rs := newRecordingServer()
	defer rs.Close()
	s := newSvc(t)
	s.SetEmbedder(hostedAt(t, rs, "m", "embed.example"))
	save(t, s, SaveInput{Project: "p", Title: "delta title", Body: "delta body", DeferEmbed: true})
	if _, err := s.db.SQL().Exec(`delete from embed_marks`); err != nil {
		t.Fatal(err)
	}
	drain(t, s)
	if n, err := s.CatchUp(ctx); err != nil || n != 0 {
		t.Fatalf("CatchUp = %d, %v", n, err)
	}
	if len(rs.bodies) != 0 {
		t.Errorf("requests with no mark: %q", rs.bodies)
	}
	if n := held(t, s); n != 1 {
		t.Errorf("held = %d, want 1", n)
	}
}

func TestOnlyAnEditOfTheTextMarks(t *testing.T) {
	ctx := context.Background()
	rs := newRecordingServer()
	defer rs.Close()
	s := newSvc(t)
	ids := storedBefore(t, s)
	s.SetEmbedder(hostedAt(t, rs, "m", "embed.example"))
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
	if n := marks(t, s); n != 0 {
		t.Fatalf("pin, archive and restore wrote %d marks", n)
	}
	// An edit with mem_update, and an edit by topic key, mark the memory.
	body := "alpha body, edited"
	if _, err := s.Update(ctx, ids[0], UpdateInput{Body: &body}); err != nil {
		t.Fatal(err)
	}
	if n := marks(t, s); n != 1 {
		t.Fatalf("marks after an edit = %d, want 1", n)
	}
	if n := held(t, s); n != 2 {
		t.Errorf("held = %d, want 2 (bravo and charlie)", n)
	}
	drain(t, s)
	got := sentText(rs)
	if !strings.Contains(got, "alpha body, edited") || strings.Contains(got, "bravo") || strings.Contains(got, "charlie") {
		t.Errorf("sent %q", got)
	}
}

func TestAnEditWithoutTheProviderTakesTheMarkOff(t *testing.T) {
	ctx := context.Background()
	rs := newRecordingServer()
	defer rs.Close()
	s := newSvc(t)
	hosted := hostedAt(t, rs, "m", "embed.example")
	s.SetEmbedder(hosted)
	id := save(t, s, SaveInput{Project: "p", Title: "keyed", Body: "first", TopicKey: "k", DeferEmbed: true}).ID
	if n := held(t, s); n != 0 {
		t.Fatalf("held = %d, want 0 for a memory saved with the provider", n)
	}
	// Edited while ollama (or nothing) is configured.
	s.SetEmbedder(nil)
	body := "second"
	if _, err := s.Update(ctx, id, UpdateInput{Body: &body}); err != nil {
		t.Fatal(err)
	}
	s.SetEmbedder(hosted)
	if n := held(t, s); n != 1 {
		t.Errorf("held = %d, want 1: the edit was not made with the provider", n)
	}
	drain(t, s)
	if len(rs.bodies) != 0 {
		t.Errorf("sent %q", rs.bodies)
	}
	// The same through a save by topic key, under an ollama embedder.
	ollama, err := embed.Config{Provider: "ollama", Model: "bge-m3", URL: rs.URL}.New()
	if err != nil {
		t.Fatal(err)
	}
	s.SetEmbedder(hosted)
	save(t, s, SaveInput{Project: "p", Title: "keyed", Body: "third", TopicKey: "k", DeferEmbed: true})
	if n := held(t, s); n != 0 {
		t.Fatalf("held = %d, want 0 after an edit with the provider", n)
	}
	s.SetEmbedder(ollama)
	save(t, s, SaveInput{Project: "p", Title: "keyed", Body: "fourth", TopicKey: "k", DeferEmbed: true})
	s.SetEmbedder(hosted)
	if n := held(t, s); n != 1 {
		t.Errorf("held = %d, want 1 after an edit with ollama", n)
	}
}

func TestAMarkOfAnotherModelOrHostDoesNotCount(t *testing.T) {
	rs := newRecordingServer()
	defer rs.Close()
	s := newSvc(t)
	s.SetEmbedder(hostedAt(t, rs, "m", "embed.example"))
	save(t, s, SaveInput{Project: "p", Title: "delta title", Body: "delta body", DeferEmbed: true})
	for name, emb := range map[string]embed.Embedder{
		"another model": hostedAt(t, rs, "m2", "embed.example"),
		"another host":  hostedAt(t, rs, "m", "other.example"),
	} {
		s.SetEmbedder(emb)
		if n := held(t, s); n != 1 {
			t.Errorf("%s: held = %d, want 1", name, n)
		}
		drain(t, s)
		if len(rs.bodies) != 0 {
			t.Errorf("%s: sent %q", name, rs.bodies)
		}
	}
	// A save for the other destination replaces the mark.
	save(t, s, SaveInput{Project: "p", Title: "delta title", Body: "delta body 2", TopicKey: "x", DeferEmbed: true})
	if n := marks(t, s); n != 2 {
		t.Errorf("marks = %d, want one per memory", n)
	}
}

func TestNothingIsMarkedOrHeldWithoutAHostedEmbedder(t *testing.T) {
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
		s.SetEmbedder(emb)
		save(t, s, SaveInput{Project: "p", Title: "delta title", Body: "delta body", DeferEmbed: true})
		if n := marks(t, s); n != 0 {
			t.Errorf("%s: marks = %d, want 0", name, n)
		}
		if n := held(t, s); n != 0 {
			t.Errorf("%s: held = %d, want 0", name, n)
		}
	}
}

// A save that changes nothing, or repeats a duplicate, leaves the mark as it was
// and sends nothing, though its caller passes the id to be embedded.
func TestASaveThatChangesNothingDoesNotMarkOrSend(t *testing.T) {
	ctx := context.Background()
	rs := newRecordingServer()
	defer rs.Close()
	s := newSvc(t)
	first := save(t, s, SaveInput{Project: "p", Title: "alpha title", Body: "alpha body", TopicKey: "k"})
	s.SetEmbedder(hostedAt(t, rs, "m", "embed.example"))
	for name, in := range map[string]SaveInput{
		"same topic key": {Project: "p", Title: "alpha title", Body: "alpha body", TopicKey: "k"},
		"duplicate":      {Project: "p", Title: "alpha title", Body: "alpha body"},
	} {
		in.DeferEmbed = true
		r := save(t, s, in)
		if r.Action != ActionUnchanged && r.Action != ActionDuplicate || r.ID != first.ID {
			t.Fatalf("%s: %+v", name, r)
		}
		if _, err := s.EmbedFirstWindows(ctx, []int64{r.ID}); err != nil {
			t.Fatal(err)
		}
		if _, err := s.EmbedMemories(ctx, []int64{r.ID}); err != nil {
			t.Fatal(err)
		}
	}
	if n := marks(t, s); n != 0 || len(rs.bodies) != 0 {
		t.Errorf("marks = %d, requests = %q, want none", n, rs.bodies)
	}
	if n := held(t, s); n != 1 {
		t.Errorf("held = %d, want 1", n)
	}
}

// A save of the text an archived memory already has restores it, and reports
// an update, but edits nothing.
func TestASaveThatOnlyRestoresDoesNotSend(t *testing.T) {
	ctx := context.Background()
	for name, key := range map[string]string{"topic key": "k", "same content": ""} {
		rs := newRecordingServer()
		defer rs.Close()
		s := newSvc(t)
		in := SaveInput{Project: "p", Title: "alpha title", Body: "alpha body", TopicKey: key}
		first := save(t, s, in)
		yes := true
		if _, err := s.Update(ctx, first.ID, UpdateInput{Archive: &yes}); err != nil {
			t.Fatal(err)
		}
		s.SetEmbedder(hostedAt(t, rs, "m", "embed.example"))
		if r := save(t, s, in); r.Action != ActionUpdated || r.ID != first.ID {
			t.Fatalf("%s: %+v, want a restore", name, r)
		}
		if n := marks(t, s); n != 0 || len(rs.bodies) != 0 {
			t.Errorf("%s: marks = %d, requests = %q, want none", name, n, rs.bodies)
		}
		if n := held(t, s); n != 1 {
			t.Errorf("%s: held = %d, want 1", name, n)
		}
	}
}

func TestASplitSaveMarksEveryPartItWrote(t *testing.T) {
	rs := newRecordingServer()
	defer rs.Close()
	s := newSvc(t)
	s.SetEmbedder(hostedAt(t, rs, "m", "embed.example"))
	r := save(t, s, SaveInput{Project: "p", Title: "long", Body: strings.Repeat("word ", 30000), TopicKey: "long", DeferEmbed: true})
	if len(r.Parts) < 2 {
		t.Fatalf("parts = %v, want a split save", r.Parts)
	}
	if n := marks(t, s); n != len(r.Parts) {
		t.Errorf("marks = %d, want %d", n, len(r.Parts))
	}
	if n := held(t, s); n != 0 {
		t.Errorf("held = %d, want 0", n)
	}
}

func TestAFailedSaveLeavesNoMark(t *testing.T) {
	rs := newRecordingServer()
	defer rs.Close()
	s := newSvc(t)
	id := save(t, s, SaveInput{Project: "p", Title: "keyed", Body: "first", TopicKey: "k"}).ID
	s.SetEmbedder(hostedAt(t, rs, "m", "embed.example"))
	// The save edits #id, which it then fails to supersede: nothing stays.
	if _, err := s.Save(context.Background(), SaveInput{Project: "p", Title: "keyed", Body: "second", TopicKey: "k", Supersedes: id, DeferEmbed: true}); err == nil {
		t.Fatal("the save should fail")
	}
	if n := marks(t, s); n != 0 {
		t.Errorf("marks = %d after a failed save, want 0", n)
	}
	var body string
	if err := s.db.SQL().QueryRow(`select body from memories where id = ?`, id).Scan(&body); err != nil || body != "first" {
		t.Errorf("body = %q, %v: the failed save changed the text", body, err)
	}
}

func TestEmbedInputsDoesNotSendWhatIsAlreadyStored(t *testing.T) {
	ctx := context.Background()
	rs := newRecordingServer()
	defer rs.Close()
	s := newSvc(t)
	storedBefore(t, s) // duplicates by content, with no topic key
	save(t, s, SaveInput{Project: "p", Title: "delta title", Body: "delta body", TopicKey: "k/delta"})
	edited := save(t, s, SaveInput{Project: "p", Title: "foxtrot title", Body: "foxtrot body", TopicKey: "k/foxtrot"})
	body := "edited since"
	if _, err := s.Update(ctx, edited.ID, UpdateInput{Body: &body}); err != nil {
		t.Fatal(err)
	}
	for key, title := range map[string]string{"k/golf": "golf", "k/other": "hotel"} {
		r := save(t, s, SaveInput{Project: "p", Title: title + " title", Body: title + " body", TopicKey: key})
		archive := true
		if _, err := s.Update(ctx, r.ID, UpdateInput{Archive: &archive}); err != nil {
			t.Fatal(err)
		}
	}
	s.SetEmbedder(hostedAt(t, rs, "m", "embed.example"))

	in := func(w, key string) SaveInput {
		return SaveInput{Project: "p", Title: w + " title", Body: w + " body", TopicKey: key,
			KeepExisting: true, DeferEmbed: true} // no near-duplicate gate: the server's vectors are all equal
	}
	ins := []SaveInput{
		in("alpha", "k/alpha"),     // same content, another key: a duplicate
		in("delta", "k/delta"),     // same key and content
		in("foxtrot", "k/foxtrot"), // same key, edited since, kept as it is
		in("golf", "k/golf"),       // archived: the save restores it
		in("hotel", "k/hotel"),     // archived under another key: the save creates
		in("echo", "k/echo"),       // new
	}
	if err := s.EmbedInputs(ctx, ins); err != nil {
		t.Fatal(err)
	}
	var res []*SaveResult
	for _, i := range ins {
		r := save(t, s, i)
		res = append(res, &r)
	}
	if err := s.FinishDeferred(ctx, res); err != nil {
		t.Fatal(err)
	}
	got := sentText(rs)
	for _, w := range []string{"alpha", "delta", "foxtrot", "golf"} {
		if strings.Contains(got, w) {
			t.Errorf("%s was already stored and was sent", w)
		}
	}
	for i, w := range map[int]string{4: "hotel", 5: "echo"} {
		if res[i].Action != ActionCreated || !strings.Contains(got, w) {
			t.Errorf("%s: action %s, want it created and sent", w, res[i].Action)
		}
	}
}
