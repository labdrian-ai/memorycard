package memory

import (
	"context"
	"encoding/json"
	"errors"
	"time"
)

// logTimeout bounds how long LogEvent waits for the store's write lock.
const logTimeout = time.Second

// The tools an Event can name.
const (
	EventSearch  = "search"
	EventContext = "context"
	EventGet     = "get"
	EventCapture = "capture" // a learning capture skipped as a near-duplicate
	EventAbout   = "about"   // the memories whose title holds a name of a text; Query is those names
)

// Event is one row of the usage log: what an entry point showed an agent
// (EventSearch, EventContext), what it opened (EventGet), or what capture
// did not save (EventCapture), or the memories whose titles hold the names of
// a text (EventAbout).
type Event struct {
	Tool    string
	Project string // the project searched, "" for every project; the memory's own for EventGet; where capture filed for EventCapture
	// Query is the text asked, as given; empty for get and for a context
	// without a query. For EventCapture it is the learning skipped.
	Query string
	// IDs are the memories returned, in the order shown, or the one memory
	// opened, or the memory a skipped learning repeats. For EventContext they are the digest lines, then the hits for
	// Query in rank order.
	IDs []int64
	// Digest is how many of the first IDs are digest lines rather than hits
	// (EventContext only). A digest line is shown whether or not the query
	// matches it, so it is not evidence that a search found the memory.
	Digest int
	Score  *float64 // a similarity, when the event has one
}

// IDs returns the ids of the hits in rank order.
func (r SearchResult) IDs() []int64 {
	ids := make([]int64, 0, len(r.Hits))
	for _, h := range r.Hits {
		ids = append(ids, h.ID)
	}
	return ids
}

// LogEvent appends e to the usage log. Only an entry point writes it, never
// Search, Get or Context, so the benchmarks and acceptance runs, which call
// those directly, leave the log alone. Callers treat a failure as a warning:
// a call must not fail because its log row did.
//
// The write waits for a lock at most logTimeout, not the store's 5 s busy
// timeout, so a long write by another process (an import) cannot hold up a
// search or a context for long. The query is stored as given, except that
// <private> blocks are redacted as Save does.
func (s *Service) LogEvent(ctx context.Context, e Event) error {
	if e.Tool == "" {
		return errors.New("event has no tool")
	}
	if e.Digest < 0 || e.Digest > len(e.IDs) {
		return errors.New("event digest count is outside its ids")
	}
	ctx, cancel := context.WithTimeout(ctx, logTimeout)
	defer cancel()
	if e.IDs == nil {
		e.IDs = []int64{}
	}
	ids, err := json.Marshal(e.IDs)
	if err != nil {
		return err
	}
	_, err = s.db.SQL().ExecContext(ctx,
		`insert into events(at, tool, project, query, ids, digest, score) values (?, ?, ?, ?, ?, ?, ?)`,
		s.now().UTC().Format(time.RFC3339Nano), e.Tool, e.Project, redact(e.Query), string(ids), e.Digest, e.Score)
	return err
}
