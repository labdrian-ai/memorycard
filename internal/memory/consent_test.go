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
