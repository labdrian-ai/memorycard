package memory

import (
	"context"
	"database/sql"
	"errors"
)

// Holder is the memory that holds a topic key.
type Holder struct {
	ID      int64
	Project string
	Status  string
	Title   string
	Body    string
	// Held is set when the memory is active and may not be sent to the hosted
	// embedder. An edit marks the whole new text, so a caller that would keep
	// any of this text in an edit of its own must leave the memory alone.
	Held bool
}

// TopicHolder returns the memory that holds key in a scope. A memory of project
// comes first: the one a save under the key would write to, archived or not,
// or, when every memory with the key was superseded, the newest of those. With
// none there, it is the holder of another project: a session's key is its own,
// and its memory may have been filed from another directory. found is false
// when no memory holds it. It reads only.
func (s *Service) TopicHolder(ctx context.Context, project, scope, key string) (h Holder, found bool, err error) {
	err = s.db.SQL().QueryRowContext(ctx,
		`select id, project, status, title, body from memories
		 where scope = ? and topic_key = ?
		 order by project = ? desc, status = 'superseded', id desc limit 1`,
		scope, topicKey(key), project).Scan(&h.ID, &h.Project, &h.Status, &h.Title, &h.Body)
	if errors.Is(err, sql.ErrNoRows) {
		return Holder{}, false, nil
	}
	if err != nil {
		return Holder{}, false, err
	}
	if h.Status == "active" {
		ok, err := s.maySend(ctx, h.ID)
		if err != nil {
			return Holder{}, false, err
		}
		h.Held = !ok
	}
	return h, true, nil
}
