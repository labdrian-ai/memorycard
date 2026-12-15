package memory

import (
	"context"
	"strings"
	"testing"
)

// The text of a memory edited with the embedder off after SendStored is not
// the text that was consented to.
func TestSendStoredDoesNotSendAMemoryEditedAfterIt(t *testing.T) {
	ctx := context.Background()
	rs := newRecordingServer()
	defer rs.Close()
	s := newSvc(t)
	ids := storedBefore(t, s)
	hosted := hostedAt(t, rs, "m", "embed.example")
	s.SetEmbedder(hosted)
	if err := s.SendStored(ctx); err != nil {
		t.Fatal(err)
	}
	s.SetEmbedder(nil)
	body := "edited afterwards"
	if _, err := s.Update(ctx, ids[0], UpdateInput{Body: &body}); err != nil {
		t.Fatal(err)
	}
	s.SetEmbedder(hosted)
	drain(t, s)
	if got := sentText(rs); strings.Contains(got, "edited afterwards") || !strings.Contains(got, "bravo body") {
		t.Errorf("sent %q", got)
	}
}

// A process of an older build that is still running edits the text without
// knowing about the marks.
func TestAnEditByAnOlderBuildTakesTheMarkOff(t *testing.T) {
	rs := newRecordingServer()
	defer rs.Close()
	s := newSvc(t)
	s.SetEmbedder(hostedAt(t, rs, "m", "embed.example"))
	id := save(t, s, SaveInput{Project: "p", Title: "delta title", Body: "delta body", DeferEmbed: true}).ID
	for _, q := range []string{
		`update memories set body = 'edited by an older build' where id = ?`,
		`delete from vectors where memory_id = ?`,
	} {
		if _, err := s.db.SQL().Exec(q, id); err != nil {
			t.Fatal(err)
		}
	}
	drain(t, s)
	if got := sentText(rs); got != "" {
		t.Errorf("sent %q", got)
	}
}

// Search reads only active memories, so a hosted provider is sent only those:
// an archived memory is the owner's delete, and it must not leave the machine.
func TestAHostedProviderIsSentOnlyActiveMemories(t *testing.T) {
	ctx := context.Background()
	rs := newRecordingServer()
	defer rs.Close()
	s := newSvc(t)
	ids := storedBefore(t, s) // alpha, bravo, charlie, held
	hosted := hostedAt(t, rs, "m", "embed.example")
	s.SetEmbedder(hosted)
	late := save(t, s, SaveInput{Project: "p", Title: "delta title", Body: "delta body", DeferEmbed: true}).ID
	yes := true
	for _, id := range []int64{ids[0], late} {
		if _, err := s.Update(ctx, id, UpdateInput{Archive: &yes}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.db.SQL().Exec(`update memories set status = 'superseded' where id = ?`, ids[1]); err != nil {
		t.Fatal(err)
	}
	if n := held(t, s); n != 1 {
		t.Errorf("held = %d, want only the active charlie", n)
	}
	if err := s.SendStored(ctx); err != nil {
		t.Fatal(err)
	}
	drain(t, s)
	got := sentText(rs)
	for _, w := range []string{"alpha", "bravo", "delta"} {
		if strings.Contains(got, w) {
			t.Errorf("%s is not active and was sent", w)
		}
	}
	if !strings.Contains(got, "charlie") {
		t.Errorf("the active memory was not sent: %q", got)
	}

	// Restored, a memory that was marked is sent again.
	no := false
	if _, err := s.Update(ctx, late, UpdateInput{Archive: &no}); err != nil {
		t.Fatal(err)
	}
	drain(t, s)
	if !strings.Contains(sentText(rs), "delta") {
		t.Errorf("a restored marked memory was not sent: %q", sentText(rs))
	}
}
