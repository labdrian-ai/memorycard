package memory

import (
	"context"
	"database/sql"
	"fmt"
	"regexp"
)

// numberToken is a number as a learning writes it: 5, 16, 0.89, 1.26.5.
var numberToken = regexp.MustCompile(`\d+(?:\.\d+)*`)

// nearDuplicate is how write tells Save that the memory it was about to create
// only repeats match.
type nearDuplicate struct{ match Hint }

func (e *nearDuplicate) Error() string { return fmt.Sprintf("near-duplicate of #%d", e.match.ID) }

// EmbedInputs embeds the memory each input would create, in requests of at
// most CaptureEmbedBatch texts, and keeps the vectors in the input. A Save with
// DeferEmbed then stores them instead of embedding again, and can compare them
// first (SkipNearDuplicate). The texts are the ones Save would store, so
// <private> blocks never reach the embedder. An input Save would reject or
// split into parts is left as it is. On error no input is changed. Without an
// embedder it does nothing.
func (s *Service) EmbedInputs(ctx context.Context, ins []SaveInput) error {
	if s.embedder == nil {
		return nil
	}
	var texts []string
	counts := make([]int, len(ins)) // chunks of each input, 0 when left out
	for i, in := range ins {
		n, err := normalize(in)
		if err != nil {
			continue
		}
		chunks := embedChunks(n.Title, n.Body)
		counts[i] = len(chunks)
		texts = append(texts, chunks...)
	}
	if len(texts) == 0 {
		return nil
	}
	vecs, err := s.embedAll(ctx, texts, CaptureEmbedBatch)
	if err != nil {
		return err
	}
	for i, n := range counts {
		if n > 0 {
			chunks := vecs[:n]
			ins[i].vecs, vecs = &chunks, vecs[n:]
		}
	}
	return nil
}

// repeated returns the memory that already says what in says, or nil: the
// closest active memory of its project, of any type, that is at least
// NearDuplicateCosine similar and holds every number in holds. The numbers
// matter because the cosine does not tell "the limit is 16 KB" from "the limit
// is 64 KB": a learning with a number the older memory lacks may correct it, so
// it is not taken for a repeat. A correction whose numbers the memory all holds
// is still skipped: one that changes none, that swaps two, or whose new number
// appears there for something else (the 5 of "v5").
func (s *Service) repeated(ctx context.Context, tx *sql.Tx, in SaveInput) (*Hint, error) {
	rows, err := tx.QueryContext(ctx,
		`select m.id, m.title, m.body, v.vec from vectors v join memories m on m.id = v.memory_id
		 where m.project = ? and m.status = 'active' and v.model = ?
		 order by m.id`,
		in.Project, s.embedder.Model())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	v := (*in.vecs)[0]
	numbers := numberToken.FindAllString(in.Title+"\n"+in.Body, -1)
	var best *Hint
	for rows.Next() {
		var h Hint
		var body string
		var blob []byte
		if err := rows.Scan(&h.ID, &h.Title, &body, &blob); err != nil {
			return nil, err
		}
		other := decodeVec(blob)
		if len(other) != len(v) {
			continue
		}
		h.Score = dot(v, other)
		if h.Score < NearDuplicateCosine || (best != nil && h.Score <= best.Score) {
			continue
		}
		if holdsNumbers(h.Title+"\n"+body, numbers) {
			best = &h
		}
	}
	return best, rows.Err()
}

// holdsNumbers reports whether text holds every one of numbers.
func holdsNumbers(text string, numbers []string) bool {
	have := map[string]bool{}
	for _, n := range numberToken.FindAllString(text, -1) {
		have[n] = true
	}
	for _, n := range numbers {
		if !have[n] {
			return false
		}
	}
	return true
}
