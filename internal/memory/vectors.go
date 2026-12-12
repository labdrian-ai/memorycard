package memory

import (
	"context"
	"encoding/binary"
	"fmt"
	"math"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/labdrian-ai/memorycard/internal/embed"
	"github.com/labdrian-ai/memorycard/internal/redaction"
)

const (
	// EmbedBodyRunes is how much of the body is embedded along with the title.
	EmbedBodyRunes = 1500
	// ChunkOverlapRunes is how much of the body two consecutive chunks of a
	// long memory share, so a sentence cut by one window is whole in the next.
	ChunkOverlapRunes = 200
	// ChunkLift is the share of the gap between a long memory's first window
	// and its best chunk that dense search adds to the memory's score.
	// Measured on the gold sets (T6): 1.0, the plain maximum, lost 2-7
	// points; 0.15 regressed none and gained slightly; 0.25 and above
	// lost hit@5 on gold2.
	ChunkLift = 0.15
	// DuplicateHintCosine is the similarity at which Save hints at a duplicate.
	// The starting value is calibrated later on held-out data.
	DuplicateHintCosine = 0.97
	// NearDuplicateCosine is the similarity from which a learning repeats an
	// older one: the default of the duplicates list and the gate of capture.
	// Chosen on a store copy
	// (2026-12-07): all 32 learnings with an older memory at this value or
	// above stated the same fact; from 0.85 to 0.87 some stated different ones.
	NearDuplicateCosine = 0.89
)

// Hint points at an existing memory that looks like the one just saved.
type Hint struct {
	ID    int64
	Title string
	Score float64
}

// SetEmbedder enables vector indexing. Without one, Save stores text only.
func (s *Service) SetEmbedder(e embed.Embedder) { s.embedder = e }

// SetEmbedderError records why there is no embedder: its configuration is
// invalid. The service then works as with the embedder off, but a save that
// would have embedded warns with the reason and Duplicates fails with it.
func (s *Service) SetEmbedderError(err error) { s.embedErr = err }

// EmbedderError is the reason set by SetEmbedderError, or nil.
func (s *Service) EmbedderError() error { return s.embedErr }

// warnPending adds the warning of a write that would have been embedded, once.
func (s *Service) warnPending(res *SaveResult) {
	if s.embedder == nil && s.embedErr != nil {
		res.Warnings = append(res.Warnings, fmt.Sprintf("embedding pending: %v", s.embedErr))
	}
}

// SetHybrid makes Search fuse the dense ranking with the lexical one, so words
// beyond the embedded part of a memory still count. It needs an embedder;
// without one, search stays lexical.
func (s *Service) SetHybrid(on bool) { s.hybrid = on }

// embedText is the text of chunk 0: the title and the first window of the body.
func embedText(title, body string) string {
	return embedChunks(title, body)[0]
}

// embedChunks splits a memory into the texts it is embedded as. A body that
// fits the window is one text; a longer one is cut into windows of
// EmbedBodyRunes that overlap by ChunkOverlapRunes, each prefixed with the
// title, until the end of the body is covered.
func embedChunks(title, body string) []string {
	r := []rune(body)
	if len(r) <= EmbedBodyRunes {
		return []string{title + "\n" + body}
	}
	var out []string
	for start := 0; ; start += EmbedBodyRunes - ChunkOverlapRunes {
		end := min(start+EmbedBodyRunes, len(r))
		out = append(out, title+"\n"+string(r[start:end]))
		if end == len(r) {
			return out
		}
	}
}

// windows returns the texts a memory is embedded as with the current embedder.
// For a hosted one the memory is redacted whole, before it is cut: a credential
// split by a window boundary would match no pattern. A body that fits the
// window stays one text even when the marker makes it longer, because
// EmbedPendingIDs picks what needs further chunks by the stored length. The
// stored memory does not change, and putVectors still compares the original
// title and body.
func (s *Service) windows(title, body string) []string {
	if !embed.Hosted(s.embedder) {
		return embedChunks(title, body)
	}
	t, b := redactMemory(title, body)
	if utf8.RuneCountInString(body) <= EmbedBodyRunes {
		return []string{t + "\n" + b}
	}
	return embedChunks(t, b)
}

// redactMemory redacts a title and its body, each alone and then as one text, so
// a credential that starts in the title and goes on in the body is found. The
// body goes first: next to a title such as "SECRETS:", the name of its first
// value would be taken for the value, and the value left with no name.
func redactMemory(title, body string) (string, string) {
	t := redaction.Redact(title)
	all := redaction.Redact(title + "\n" + redaction.Redact(body))
	b := strings.TrimPrefix(all[commonPrefix(all, t):], "\n")
	// A title made by cutting the body (a captured learning, an import) may end
	// inside a credential and hold too little of it to match. Redacting the
	// body from the same place shows whether it does.
	if cut := strings.TrimSuffix(title, "..."); cut != "" {
		if i := strings.Index(body, cut); i >= 0 {
			short, whole := redaction.Redact(cut), redaction.Redact(body[i:])
			if n := commonPrefix(short, whole); n < len(short) {
				t = short[:n] + redaction.Marker
			}
		}
	}
	// Nor does a cut title hold the end of a <private> block it opens.
	if i := strings.Index(t, "<private>"); i >= 0 {
		t = t[:i] + redaction.Marker
	}
	return t, b
}

// commonPrefix is the length in bytes of the longest common prefix of a and b
// that ends between two runes.
func commonPrefix(a, b string) int {
	n := 0
	for n < len(a) && n < len(b) && a[n] == b[n] {
		n++
	}
	for n > 0 && n < len(a) && !utf8.RuneStart(a[n]) {
		n--
	}
	return n
}

// index embeds every chunk of one memory, replaces all its stored vectors,
// and returns the vector of chunk 0.
func (s *Service) index(ctx context.Context, id int64, title, body string) ([]float32, error) {
	vecs, err := s.embedAll(ctx, s.windows(title, body), 0)
	if err != nil {
		return nil, err
	}
	if err := s.putVectors(ctx, id, title, body, vecs[0], vecs[1:]); err != nil {
		return nil, err
	}
	return vecs[0], nil
}

// embedAll embeds texts as documents in requests of at most batch texts and
// returns them as unit vectors.
func (s *Service) embedAll(ctx context.Context, texts []string, batch int) ([][]float32, error) {
	if batch <= 0 {
		batch = len(texts)
	}
	out := make([][]float32, 0, len(texts))
	for i := 0; i < len(texts); i += batch {
		part := texts[i:min(i+batch, len(texts))]
		vecs, err := s.embedder.Embed(ctx, part, embed.KindDocument)
		if err != nil {
			return nil, err
		}
		if len(vecs) != len(part) {
			return nil, fmt.Errorf("embedder returned %d vectors for %d texts", len(vecs), len(part))
		}
		for _, v := range vecs {
			out = append(out, unit(v))
		}
	}
	return out, nil
}

// putVectors replaces the vectors of memory id in one transaction: base, when
// not nil, becomes its chunk-0 row, and extra its chunks 1..n. All earlier
// chunks are dropped, so a memory never mixes vectors of two texts. The
// vectors were embedded from title and body: when the memory no longer holds
// that text (an edit landed during the embed call, and that edit stores its
// own vectors), nothing is written. Nor is it when base is nil and the stored
// chunk 0 is gone or of another model: another process replaced it meanwhile,
// and a memory never mixes vectors of two models. Nor is it when the memory
// has a protected vector (see held.go), which only SendStored replaces.
func (s *Service) putVectors(ctx context.Context, id int64, title, body string, base []float32, extra [][]float32) error {
	return s.writeVectors(ctx, id, title, body, base, extra, false)
}

// putFirstWindow stores the chunk-0 vector of a memory whose further chunks are
// left for later. It writes nothing when the memory has a vector of this model
// by now: another process stored it during the embed call, maybe with all its
// chunks, which this smaller write would drop.
func (s *Service) putFirstWindow(ctx context.Context, id int64, title, body string, vec []float32) error {
	return s.writeVectors(ctx, id, title, body, vec, nil, true)
}

func (s *Service) writeVectors(ctx context.Context, id int64, title, body string, base []float32, extra [][]float32, onlyMissing bool) error {
	tx, err := s.db.SQL().BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var curTitle, curBody string
	if err := tx.QueryRowContext(ctx,
		`select title, body from memories where id=?`, id).Scan(&curTitle, &curBody); err != nil {
		return err
	}
	if curTitle != title || curBody != body {
		return nil
	}
	// Another process may have stored a protected vector during the embed call.
	if prot, err := s.hasProtected(ctx, tx, id); err != nil || prot {
		return err
	}
	if onlyMissing || base == nil {
		var n int
		if err := tx.QueryRowContext(ctx,
			`select count(*) from vectors where memory_id=? and model=?`, id, s.embedder.Model()).Scan(&n); err != nil {
			return err
		}
		if stored := n > 0; stored == onlyMissing {
			return nil
		}
	}
	if base != nil {
		if _, err := tx.ExecContext(ctx,
			`insert or replace into vectors(memory_id, model, dim, vec) values (?,?,?,?)`,
			id, s.embedder.Model(), len(base), encodeVec(base)); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, `delete from vector_chunks where memory_id=?`, id); err != nil {
		return err
	}
	for i, v := range extra {
		if _, err := tx.ExecContext(ctx,
			`insert into vector_chunks(memory_id, chunk, vec) values (?,?,?)`, id, i+1, encodeVec(v)); err != nil {
			return err
		}
	}
	if base == nil && len(extra) == 0 {
		// Picked for chunking by SQL's character count, yet one window in Go's
		// rune count (invalid UTF-8). Mark it done with a copy of chunk 0 so
		// EmbedPending does not pick it again.
		if _, err := tx.ExecContext(ctx,
			`insert into vector_chunks(memory_id, chunk, vec) select memory_id, 0, vec from vectors where memory_id=?`, id); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// EmbedPending is EmbedPendingIDs for callers that only count: it returns how
// many memories the call handled.
func (s *Service) EmbedPending(ctx context.Context, limit int) (int, error) {
	ids, err := s.EmbedPendingIDs(ctx, limit)
	return len(ids), err
}

// EmbedPendingIDs works through what is not embedded yet, up to limit memories
// per call: first the first window of every memory that has no vector for the
// current model, then the further chunks of long memories that only have that
// one. So a long memory is returned by two calls, and no further chunk is
// embedded while a memory is still without a vector. Embedder requests carry at
// most limit texts. It returns the ids it handled, also one whose write was
// skipped because another process changed it meanwhile; none means nothing is
// pending. It leaves out the memories with a protected vector of another
// model, and with a hosted embedder the ones held back (see held.go), unless
// SendStored was called.
func (s *Service) EmbedPendingIDs(ctx context.Context, limit int) ([]int64, error) {
	if s.embedder == nil {
		return nil, nil
	}
	hold, holdArgs := s.notHeld()
	keep, keepArgs := s.notProtected()
	args := append([]any{s.embedder.Model(), s.embedder.Model(), EmbedBodyRunes}, holdArgs...)
	args = append(append(args, keepArgs...), s.embedder.Model(), limit)
	rows, err := s.db.SQL().QueryContext(ctx,
		`select m.id, m.title, m.body, (v.memory_id is null or v.model != ?) from memories m
		 left join vectors v on v.memory_id = m.id
		 where `+pendingSQL+hold+keep+`
		 order by (v.memory_id is null or v.model != ?) desc, m.id limit ?`, args...)
	if err != nil {
		return nil, err
	}
	type item struct {
		id          int64
		title, body string
		first       bool // no usable chunk-0 vector: embed that one only
		texts       []string
	}
	var items []item
	for rows.Next() {
		var it item
		if err := rows.Scan(&it.id, &it.title, &it.body, &it.first); err != nil {
			rows.Close()
			return nil, err
		}
		items = append(items, it)
	}
	rows.Close()
	if err := rows.Err(); err != nil || len(items) == 0 {
		return nil, err
	}
	// Nothing is stored until the whole batch is embedded, so a batch holds
	// first windows or further chunks, never both. The first ones sort ahead.
	if n := slices.IndexFunc(items, func(it item) bool { return !it.first }); n > 0 {
		items = items[:n]
	}
	var texts []string
	for i := range items {
		it := &items[i]
		if cs := s.windows(it.title, it.body); it.first {
			it.texts = cs[:1]
		} else {
			it.texts = cs[1:]
		}
		texts = append(texts, it.texts...)
	}
	vecs, err := s.embedAll(ctx, texts, limit)
	if err != nil {
		return nil, err
	}
	var done []int64
	for _, it := range items {
		mine := vecs[:len(it.texts)]
		vecs = vecs[len(it.texts):]
		if it.first {
			err = s.putFirstWindow(ctx, it.id, it.title, it.body, mine[0])
		} else {
			err = s.putVectors(ctx, it.id, it.title, it.body, nil, mine)
		}
		if err != nil {
			return done, err
		}
		done = append(done, it.id)
	}
	return done, nil
}

// nearest returns the most similar active memory of the same project, other
// than id, whose cosine to v is at least min.
func (s *Service) nearest(ctx context.Context, id int64, project string, v []float32, min float64) (*Hint, error) {
	rows, err := s.db.SQL().QueryContext(ctx,
		`select m.id, m.title, v.vec from vectors v join memories m on m.id = v.memory_id
		 where m.project = ? and m.status = 'active' and v.model = ? and m.id != ?`,
		project, s.embedder.Model(), id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var best *Hint
	for rows.Next() {
		var h Hint
		var blob []byte
		if err := rows.Scan(&h.ID, &h.Title, &blob); err != nil {
			return nil, err
		}
		other := decodeVec(blob)
		if len(other) != len(v) {
			continue
		}
		h.Score = dot(v, other)
		if h.Score >= min && (best == nil || h.Score > best.Score) {
			c := h
			best = &c
		}
	}
	return best, rows.Err()
}

func (s *Service) afterWrite(ctx context.Context, id int64, project, title, body, action string, res *SaveResult) {
	if s.embedder == nil || (action != ActionCreated && action != ActionUpdated) {
		return
	}
	// A save that only restores an archived memory counts as an update too, but
	// edits no text, so a held memory stays held and a protected vector stays.
	if prot, err := s.hasProtected(ctx, s.db.SQL(), id); err != nil {
		res.Warnings = append(res.Warnings, fmt.Sprintf("embedding pending: %v", err))
		return
	} else if prot {
		return
	}
	if ok, err := s.maySend(ctx, id); err != nil {
		res.Warnings = append(res.Warnings, fmt.Sprintf("embedding pending: %v", err))
		return
	} else if !ok {
		return
	}
	v, err := s.index(ctx, id, title, body)
	if err != nil {
		res.Warnings = append(res.Warnings, fmt.Sprintf("embedding pending: %v", err))
		return
	}
	if action == ActionCreated {
		if h, err := s.nearest(ctx, id, project, v, DuplicateHintCosine); err == nil {
			res.Hint = h
		}
	}
}

func unit(v []float32) []float32 {
	var n float64
	for _, x := range v {
		n += float64(x) * float64(x)
	}
	n = math.Sqrt(n)
	out := make([]float32, len(v))
	if n == 0 {
		return out
	}
	for i, x := range v {
		out[i] = float32(float64(x) / n)
	}
	return out
}

func dot(a, b []float32) float64 {
	var s float64
	for i := range a {
		s += float64(a[i]) * float64(b[i])
	}
	return s
}

func encodeVec(v []float32) []byte {
	b := make([]byte, 4*len(v))
	for i, x := range v {
		binary.LittleEndian.PutUint32(b[4*i:], math.Float32bits(x))
	}
	return b
}

func decodeVec(b []byte) []float32 {
	v := make([]float32, len(b)/4)
	for i := range v {
		v[i] = math.Float32frombits(binary.LittleEndian.Uint32(b[4*i:]))
	}
	return v
}
