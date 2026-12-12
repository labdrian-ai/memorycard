package memory

import (
	"context"
	"database/sql"
	"strings"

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
//
// A vector of another model is protected too: when the current embedder is
// hosted, or the stored model is a hosted identity ("openai:" or "gemini:",
// also when a loopback server made it), no embed path replaces it, since that
// would send text to be thrown away, or overwrite what another provider paid
// for. Only SendStored, or an edit of the text (which drops the vector), does.
// Between two ollama models, or from ollama to a loopback openai server,
// nothing is protected.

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

// protectedSQL is the condition, over vectors v, of a vector that is protected
// against the current embedder (see the top of this file), with its
// arguments. It is the only predicate of the protection, and holds even after
// SendStored; notProtected is the one that does not.
func (s *Service) protectedSQL() (string, []any) {
	cond, args := `(v.memory_id is not null and v.model != ?`, []any{s.embedder.Model()}
	if !embed.Hosted(s.embedder) {
		var alts []string
		for _, p := range embed.HostedPrefixes() {
			alts = append(alts, `substr(v.model, 1, ?) = ?`)
			args = append(args, len(p), p)
		}
		cond += ` and (` + strings.Join(alts, ` or `) + `)`
	}
	return cond + `)`, args
}

// notProtected is an " and not <protected>" condition over vectors v to add to
// a query of pending memories, with its arguments; empty after SendStored.
func (s *Service) notProtected() (string, []any) {
	if s.sendStored {
		return "", nil
	}
	cond, args := s.protectedSQL()
	return " and not " + cond, args
}

// hasProtected reports whether memory id has a protected vector, and none
// after SendStored. q is the transaction or the database it is asked in.
func (s *Service) hasProtected(ctx context.Context, q interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, id int64) (bool, error) {
	if s.sendStored {
		return false, nil
	}
	cond, args := s.protectedSQL()
	var yes bool
	err := q.QueryRowContext(ctx, `select exists (select 1 from vectors v where v.memory_id = ? and `+cond+`)`,
		append([]any{id}, args...)...).Scan(&yes)
	return yes, err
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

// SendStored lifts the hold and the protection of vectors for this service:
// the embed calls send the held memories too and replace the vectors of other
// models. It is the step "memorycard embed --send-stored" takes. It writes no
// mark, so an interrupted run leaves the rest held.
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

// HeldCount is how many memories plain embed leaves out and SendStored would
// send: something is pending, and the memory is not marked for the hosted
// embedder or has a protected vector. 0 when it is not hosted.
func (s *Service) HeldCount(ctx context.Context) (int, error) {
	model, host, hosted := destination(s.embedder)
	if !hosted {
		return 0, nil
	}
	prot, protArgs := s.protectedSQL()
	var n int
	err := s.db.SQL().QueryRowContext(ctx,
		`select count(*) from memories m left join vectors v on v.memory_id = m.id
		 where `+pendingSQL+` and (not `+markedSQL+` or `+prot+`)`,
		append([]any{model, EmbedBodyRunes, model, host}, protArgs...)...).Scan(&n)
	return n, err
}

// ProtectedCount is how many memories have a protected vector: plain embed
// leaves them out, and SendStored would replace them. It counts with any
// embedder, hosted or not; 0 without one.
func (s *Service) ProtectedCount(ctx context.Context) (int, error) {
	if s.embedder == nil {
		return 0, nil
	}
	prot, args := s.protectedSQL()
	var n int
	err := s.db.SQL().QueryRowContext(ctx,
		`select count(*) from memories m join vectors v on v.memory_id = m.id where `+prot, args...).Scan(&n)
	return n, err
}
