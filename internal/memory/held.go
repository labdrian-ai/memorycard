package memory

import (
	"context"
	"time"

	"github.com/labdrian-ai/memorycard/internal/embed"
)

// Memories stored before a hosted embedder was chosen are held: embedding
// them would send their text to a service nobody agreed to send it to. The
// first store opened with a hosted embedder records, per destination (the
// model and the host), the highest memory id and the time. A held memory is
// not sent until SendStored is called, not even by its id: a save that changes
// nothing returns the id of an old memory. New and edited memories, and
// queries, are sent.

// pendingSQL is the condition, over memories m left joined with vectors v, of
// a memory that has something left to embed for a model: no vector of it, or
// further chunks to store. Its two arguments are the model and EmbedBodyRunes.
const pendingSQL = `(v.memory_id is null or v.model != ?
	or ((length(m.body) > ? or instr(cast(m.body as blob), x'00') > 0)
	    and not exists (select 1 from vector_chunks c where c.memory_id = m.id)))`

// heldSQL is the condition, over memories m, of a memory that is held for the
// destination whose model and host are its arguments (twice each). It holds
// when the id is up to the recorded one, or when there is no record, and the
// memory has no edit after the record: a memory_versions row with a later
// stamp. Pinning or archiving leave no such row. The stamps are RFC3339Nano in
// UTC with trailing zeros trimmed: they sort as text once the final Z is gone.
const heldSQL = `(m.id <= coalesce((select d.max_id from embed_destinations d where d.model = ? and d.host = ?), 9223372036854775807)
	and not exists (select 1 from memory_versions mv join embed_destinations d on d.model = ? and d.host = ?
	                where mv.memory_id = m.id and rtrim(mv.saved_at, 'Z') > rtrim(d.recorded_at, 'Z')))`

// destination is the model and host the embedder sends text to, and whether
// that is a hosted service at all.
func destination(e embed.Embedder) (model, host string, hosted bool) {
	if e == nil || !embed.Hosted(e) {
		return "", "", false
	}
	return e.Model(), embed.Host(e), true
}

// notHeld is an " and not <held>" condition over memories m to add to a query
// of pending memories, with its arguments; empty when nothing is held back:
// no hosted embedder, or SendStored was called.
func (s *Service) notHeld() (string, []any) {
	model, host, hosted := destination(s.embedder)
	if !hosted || s.sendStored {
		return "", nil
	}
	return " and not " + heldSQL, []any{model, host, model, host}
}

// SendStored lifts the hold for this service: EmbedPendingIDs sends what was
// stored before the hosted embedder was chosen. It is the step
// "memorycard embed --send-stored" takes.
func (s *Service) SendStored() { s.sendStored = true }

// HoldStored records, for the destination of e, the highest memory id now and
// the time, unless the store has a record for it: what was stored before is
// held from then on. It does nothing when e is not hosted. The insert is one
// statement, so two processes opening the store together cannot both write, and
// the record never moves. Every hosted command calls it, so it looks for the
// record first: the insert takes the write lock even when it writes nothing. Call it before anything is saved, on an empty store it records 0.
func (s *Service) HoldStored(ctx context.Context, e embed.Embedder) error {
	model, host, hosted := destination(e)
	if !hosted {
		return nil
	}
	var recorded bool
	if err := s.db.SQL().QueryRowContext(ctx,
		`select exists (select 1 from embed_destinations where model = ? and host = ?)`,
		model, host).Scan(&recorded); err != nil || recorded {
		return err
	}
	_, err := s.db.SQL().ExecContext(ctx,
		`insert or ignore into embed_destinations(model, host, max_id, recorded_at)
		 select ?, ?, coalesce(max(id), 0), ? from memories`,
		model, host, s.now().UTC().Format(time.RFC3339Nano))
	return err
}

// HeldCount is how many memories the hosted embedder would send but for the
// hold: the held ones with something left to embed. 0 when it is not hosted.
// A store with no record for the destination holds every pending memory.
func (s *Service) HeldCount(ctx context.Context) (int, error) {
	model, host, hosted := destination(s.embedder)
	if !hosted {
		return 0, nil
	}
	var n int
	err := s.db.SQL().QueryRowContext(ctx,
		`select count(*) from memories m left join vectors v on v.memory_id = m.id
		 where `+pendingSQL+` and `+heldSQL,
		model, EmbedBodyRunes, model, host, model, host).Scan(&n)
	return n, err
}
