package memory

// Thresholds are the similarity values measured for one embedding model. A
// value of 0 is unmeasured, and each one can be unset on its own: the rule
// that needs it does not act (see each field). A 0 never means "everything
// passes".
type Thresholds struct {
	// DuplicateHint is the similarity at which Save hints at a duplicate. The
	// starting value is calibrated later on held-out data. Unset: no hint.
	DuplicateHint float64
	// NearDuplicate is the similarity from which a learning repeats an
	// older one: the default of the duplicates list and the gate of capture.
	// Chosen on a store copy (2026-12-07): all 32 learnings with an older
	// memory at this value or above stated the same fact; from 0.85 to 0.87
	// some stated different ones. Unset: capture skips nothing, and
	// duplicates needs --min.
	NearDuplicate float64
	// Neighbour is the similarity from which Save names an active memory of
	// the same project and type, so the agent can supersede it when the new
	// one makes it outdated. On the 2026-11-04 snapshot about half of all
	// saves name at least one at this value. Unset: none is named.
	Neighbour float64
	// Confidence is the top similarity below which a dense answer is flagged
	// low confidence. Calibrated (T9) between the best score of 20 off-topic
	// questions (max 0.469) and the worst of 100 answerable ones (min 0.499).
	//
	// It only separates off-topic questions. A question about a known subject
	// whose specific fact is not stored scores like an answerable one (40
	// near-topic negatives: top cosine p50 0.597 vs 0.605 for 190 answerable
	// questions; margins and lexical coverage overlap too), so "ok" means
	// related memories were found, not that they contain the answer. Judging
	// that is left to the caller, who reads the excerpts anyway. Unset: a
	// search with hits has confidence unknown.
	Confidence float64
}

// bgeM3 holds the values measured with bge-m3 (ollama).
var bgeM3 = Thresholds{DuplicateHint: 0.97, NearDuplicate: 0.89, Neighbour: 0.75, Confidence: 0.48}

// textEmbedding3Small holds the values measured with OpenAI's
// text-embedding-3-small at its default dimension, on a copy of a store of
// 1,910 active memories (2026-12-17): NearDuplicate is the lowest band where
// all 45 pairs read stated the same fact (0.83 to 0.85 had one that did not
// in each band); DuplicateHint the lowest of 14 near-verbatim pairs; Neighbour
// the median best cosine against older memories of the same project and type;
// Confidence the midpoint between 20 off-topic questions (max 0.244) and 100
// answerable ones (min 0.531).
var textEmbedding3Small = Thresholds{DuplicateHint: 0.94, NearDuplicate: 0.86, Neighbour: 0.61, Confidence: 0.39}

// ThresholdsFor returns the thresholds measured for a model, as the embedder
// names it. Only bge-m3 (and its default tag) and OpenAI's
// text-embedding-3-small have them; any other model, and a model with an
// @<dim> suffix, has none.
func ThresholdsFor(model string) Thresholds {
	switch model {
	case "bge-m3", "bge-m3:latest":
		return bgeM3
	case "openai:text-embedding-3-small":
		return textEmbedding3Small
	}
	return Thresholds{}
}

// Thresholds returns those of the configured embedder's model; none without one.
func (s *Service) Thresholds() Thresholds {
	if s.embedder == nil {
		return Thresholds{}
	}
	return ThresholdsFor(s.embedder.Model())
}
