package memory

import (
	"context"
	"database/sql"

	"github.com/labdrian-ai/memorycard/internal/embed"
)

// A memory saved or edited while a hosted embedder is configured is marked
// for its destination, the model and the host (table embed_marks, written in
// the transaction of the text). One without the mark of the current
// destination is held: embedding it would send its text to a service nobody
// agreed to send it to. That covers what was stored before the provider was
// chosen, with ollama or no embedder between two uses, for another model or
// server, and what an import brought in. A held memory is not sent until
// SendStored is called, not even by its id: a save that changes nothing
// returns the id of an old memory. New and edited memories, and queries, are
// sent. A missing mark holds, so a failure to write one fails closed.

// pendingSQL is the condition, over memories m left joined with vectors v, of
// a memory that has something left to embed for a model: no vector of it, or
// further chunks to store. Its two arguments are the model and EmbedBodyRunes.
const pendingSQL = `(v.memory_id is null or v.model != ?
	or ((length(m.body) > ? or instr(cast(m.body as blob), x'00') > 0)
	    and not exists (select 1 from vector_chunks c where c.memory_id = m.id)))`

// markedSQL is the condition, over memories m, of a memory marked for the
// destination whose model and host are its two arguments. It is the only
// predicate of the hold: the memories not marked are the held ones.
const markedSQL = `exists (select 1 from embed_marks k where k.memory_id = m.id and k.model = ? and k.host = ?)`

// destination is the model and host the embedder sends text to, and whether
// that is a hosted service at all.
func destination(e embed.Embedder) (model, host string, hosted bool) {
	if e == nil || !embed.Hosted(e) {
		return "", "", false
	}
	return e.Model(), embed.Host(e), true
}

// notHeld is an " and <marked>" condition over memories m to add to a query
// of pending memories, with its arguments; empty when nothing is held back:
// no hosted embedder, or SendStored was called.
func (s *Service) notHeld() (string, []any) {
	model, host, hosted := destination(s.embedder)
	if !hosted || s.sendStored {
		return "", nil
	}
	return " and " + markedSQL, []any{model, host}
}

// maySend reports whether memory id may be embedded: it is not held.
func (s *Service) maySend(ctx context.Context, id int64) (bool, error) {
	hold, args := s.notHeld()
	if hold == "" {
		return true, nil
	}
	var ok bool
	err := s.db.SQL().QueryRowContext(ctx,
		`select exists (select 1 from memories m where m.id = ?`+hold+`)`, append([]any{id}, args...)...).Scan(&ok)
	return ok, err
}

// SendStored lifts the hold for this service: the embed calls send the held
// memories too. It is the step "memorycard embed --send-stored" takes. It
// writes no mark, so an interrupted run leaves the rest held.
func (s *Service) SendStored() { s.sendStored = true }

// mark records, in tx, that the text of memory id was written under the
// current configuration: with a hosted embedder the memory gets the mark of
// its destination, replacing any other; otherwise it loses its mark. It is
// called for a created or an edited text, never for a pin, an archive, a
// restore or a save that changes nothing.
func (s *Service) mark(ctx context.Context, tx *sql.Tx, id int64) error {
	model, host, hosted := destination(s.embedder)
	if !hosted {
		_, err := tx.ExecContext(ctx, `delete from embed_marks where memory_id = ?`, id)
		return err
	}
	_, err := tx.ExecContext(ctx,
		`insert or replace into embed_marks(memory_id, model, host) values (?,?,?)`, id, model, host)
	return err
}

// HeldCount is how many memories the hosted embedder would send but for the
// hold: the held ones with something left to embed. 0 when it is not hosted.
func (s *Service) HeldCount(ctx context.Context) (int, error) {
	model, host, hosted := destination(s.embedder)
	if !hosted {
		return 0, nil
	}
	var n int
	err := s.db.SQL().QueryRowContext(ctx,
		`select count(*) from memories m left join vectors v on v.memory_id = m.id
		 where `+pendingSQL+` and not `+markedSQL,
		model, EmbedBodyRunes, model, host).Scan(&n)
	return n, err
}
