package memory

import (
	"context"
	"testing"
	"time"
)

// A hook or another backfill may save the session's memory, under any project,
// between a caller's TopicTaken and its SavePast.
func TestSavePastLeavesATopicKeyThatIsTakenAlone(t *testing.T) {
	ctx := context.Background()
	s := newSvc(t)
	if _, err := s.Save(ctx, SaveInput{Project: "a", Type: "session_summary", Title: "Session", Body: "saved by the hook", TopicKey: "session/s1"}); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	saved, err := s.SavePast(ctx, SaveInput{Project: "b", Type: "session_summary", Title: "Session", Body: "from the backfill", TopicKey: "session/s1"}, now.Add(-time.Hour), now)
	if err != nil || saved {
		t.Fatalf("saved=%v err=%v, want nothing saved and no error", saved, err)
	}
	var n int
	if err := s.db.SQL().QueryRow(`select count(*) from memories`).Scan(&n); err != nil || n != 1 {
		t.Errorf("memories = %d (err %v), want the hook's alone", n, err)
	}
}
