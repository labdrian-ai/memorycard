package memory

import (
	"context"
	"time"
)

// TopicTaken reports whether any memory has the topic key, whatever its
// project, scope or status. It reads only.
func (s *Service) TopicTaken(ctx context.Context, key string) (bool, error) {
	var taken bool
	err := s.db.SQL().QueryRowContext(ctx,
		`select exists (select 1 from memories where topic_key = ?)`, topicKey(key)).Scan(&taken)
	return taken, err
}

// SavePast stores the memory of something that ended in the past, dated
// created and last changed at updated. It only creates: saved is false, and
// nothing is written, when a memory already has in's topic key, whatever its
// project, scope or status, or when a memory of the project has the same text.
// Like an import it writes no mark, so a hosted embedder holds the memory until
// SendStored (held.go), and it never calls the embedder.
func (s *Service) SavePast(ctx context.Context, in SaveInput, created, updated time.Time) (saved bool, err error) {
	in, err = normalize(in)
	if err != nil {
		return false, err
	}
	if updated.Before(created) {
		updated = created
	}
	tx, err := s.db.SQL().BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()

	if in.TopicKey != "" {
		var taken bool
		if err := tx.QueryRowContext(ctx,
			`select exists (select 1 from memories where topic_key = ?)`, in.TopicKey).Scan(&taken); err != nil || taken {
			return false, err
		}
	}
	_, fresh, err := importRow(ctx, tx, in, false, stampOf(created, s.now), stampOf(updated, s.now))
	if err != nil || !fresh {
		return false, err
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	return true, nil
}
