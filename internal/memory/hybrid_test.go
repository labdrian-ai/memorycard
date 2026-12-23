package memory

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"testing"
)

// hybridSeeded saves three topic memories and, last, one whose only distinctive
// words sit after the part of the body that is embedded.
func hybridSeeded(t *testing.T) (*Service, map[string]int64) {
	s, m := seeded(t)
	filler := strings.Repeat("notes about nothing in particular. ", 50)
	m["late"] = save(t, s, SaveInput{Project: "p", Title: "Old chat",
		Body: filler + "The zephyrine passcode is kept in the blue binder."}).ID
	return s, m
}

func TestHybridFindsWordsBeyondTheEmbedWindow(t *testing.T) {
	s, m := hybridSeeded(t)
	q := SearchInput{Query: "where is the zephyrine passcode", Project: "p"}

	dense := search(t, s, q)
	if dense.Mode != ModeDense || (len(dense.Hits) > 0 && dense.Hits[0].ID == m["late"]) {
		t.Fatalf("dense-only search: mode %q, hits %v; the late words must be invisible to it", dense.Mode, ids(dense))
	}

	s.SetHybrid(true)
	r := search(t, s, q)
	if r.Mode != ModeHybrid {
		t.Fatalf("mode = %q, want hybrid", r.Mode)
	}
	if len(r.Hits) == 0 || r.Hits[0].ID != m["late"] {
		t.Fatalf("hybrid hits = %v, want the late memory (%d) first", ids(r), m["late"])
	}
}

func TestHybridKeepsDenseRankingAndCosineConfidence(t *testing.T) {
	s, m := hybridSeeded(t)
	s.SetHybrid(true)
	r := search(t, s, SearchInput{Query: "how does the cache expire", Project: "p"})
	if len(r.Hits) == 0 || r.Hits[0].ID != m["cache"] || r.Confidence != ConfidenceOK {
		t.Fatalf("hits %v confidence %q, want cache (%d) first with ok", ids(r), r.Confidence, m["cache"])
	}
	off := search(t, s, SearchInput{Query: "weather forecast", Project: "p"})
	if off.Confidence != ConfidenceLow {
		t.Fatalf("off-topic confidence = %q, want low as in dense mode", off.Confidence)
	}
	if got := search(t, s, SearchInput{Query: "cache", Project: "p", K: 2}); len(got.Hits) != 2 {
		t.Fatalf("k=2 returned %d hits", len(got.Hits))
	}
}

// "authorization" shares no indexed word with any memory, so only the dense
// list can surface the auth memory: fusion must keep it.
func TestHybridKeepsMemoriesOnlyTheDenseListFinds(t *testing.T) {
	s, m := hybridSeeded(t)
	s.SetHybrid(true)
	r := search(t, s, SearchInput{Query: "authorization", Project: "p"})
	if len(r.Hits) == 0 || r.Hits[0].ID != m["auth"] {
		t.Fatalf("hits = %v, want the auth memory (%d) first from the dense list", ids(r), m["auth"])
	}
}

// Every text embeds to the same vector, so dense order is save order. The long
// note holds all three query words but never within one embed window; the short
// one holds them together. Counting overlap over the whole body would tie them
// and keep the long note first.
func TestHybridOverlapCountsTheBestBodyWindow(t *testing.T) {
	s := withEmbedder(t, &fakeEmbedder{fn: func(string) []float32 { return []float32{1, 0, 0} }})
	gap := strings.Repeat("notes about nothing in particular. ", 60)
	long := save(t, s, SaveInput{Project: "p", Title: "Plant log", Body: "quartz " + gap + "relay " + gap + "heater"}).ID
	short := save(t, s, SaveInput{Project: "p", Title: "Spare parts", Body: "The quartz relay heater is in bay two."}).ID
	s.SetHybrid(true)
	r := search(t, s, SearchInput{Query: "quartz relay heater", Project: "p"})
	if len(r.Hits) < 2 || r.Hits[0].ID != short || r.Hits[1].ID != long {
		t.Fatalf("hits = %v, want the short note (%d) before the long one (%d)", ids(r), short, long)
	}
}

// The auth memory is the clear dense winner but holds no query word, while a
// weaker dense match is also the lexical first: fusion must not demote the
// dense winner.
func TestHybridKeepsTheDenseWinnerFirst(t *testing.T) {
	s, m := seeded(t)
	other := save(t, s, SaveInput{Project: "p", Title: "Deploy checklist", Body: "authorization before every deploy"}).ID
	s.SetHybrid(true)
	r := search(t, s, SearchInput{Query: "authorization", Project: "p"})
	if len(r.Hits) < 2 || r.Hits[0].ID != m["auth"] || r.Hits[1].ID != other {
		t.Fatalf("hits = %v, want auth (%d) then the checklist (%d)", ids(r), m["auth"], other)
	}
}

// Forty memories in a known dense order; only the last holds the query's word,
// so it is also the lexical first. Its keyword match brings it into the top
// five, but not above a memory 38 dense ranks closer to the query.
func TestHybridKeywordMatchDoesNotPassAFarBetterDenseRank(t *testing.T) {
	s := withEmbedder(t, &fakeEmbedder{fn: func(text string) []float32 {
		c := 1.0 // the query
		var rank int
		if i := strings.Index(text, "Note "); i >= 0 {
			if _, err := fmt.Sscanf(text[i:], "Note %d", &rank); err != nil {
				t.Errorf("no rank in %q: %v", text, err)
			}
			c = 0.95 - 0.003*float64(rank)
		}
		if rank == 40 {
			c = 0.5 // low enough that the overlap boost leaves it last
		}
		return []float32{float32(c), float32(math.Sqrt(1 - c*c)), 0}
	}})
	id := map[int]int64{}
	for rank := 1; rank <= 40; rank++ {
		body := fmt.Sprintf("plain text number %d", rank)
		if rank == 40 {
			body = "the zephyrine is here"
		}
		id[rank] = save(t, s, SaveInput{Project: "p", Title: fmt.Sprintf("Note %d", rank), Body: body}).ID
	}
	q := SearchInput{Query: "zephyrine", Project: "p"}
	s.SetHybrid(true)
	got := ids(search(t, s, q))
	if len(got) != 5 || got[0] != id[1] || got[1] != id[2] {
		t.Fatalf("hits = %v, want dense ranks 1 and 2 (%d, %d) first", got, id[1], id[2])
	}
	if !slices.Contains(got, id[40]) {
		t.Fatalf("hits = %v, want the keyword match (%d) among them", got, id[40])
	}
}

// "qué" folds to the stopword "que", so it no longer matches every Spanish
// memory; "configuración" still matches "configuracion".
func TestLexicalFoldsAccentsBeforeStopwords(t *testing.T) {
	s := newSvc(t)
	save(t, s, SaveInput{Project: "p", Title: "Nota", Body: "lo que dijimos y lo que hicimos"})
	cfg := save(t, s, SaveInput{Project: "p", Title: "Ajustes", Body: "la configuracion del embedder"}).ID
	r := search(t, s, SearchInput{Query: "qué configuración", Project: "p"})
	if r.Mode != ModeLexical || len(r.Hits) != 1 || r.Hits[0].ID != cfg {
		t.Fatalf("mode %q hits %v, want only the settings note (%d)", r.Mode, ids(r), cfg)
	}
}

func TestHybridFallsBackToLexicalWhenEmbedderDown(t *testing.T) {
	fe := &fakeEmbedder{fn: topicVec}
	s := withEmbedder(t, fe)
	save(t, s, SaveInput{Project: "p", Title: "Cache policy", Body: "LRU cache"})
	s.SetHybrid(true)
	fe.fail = true
	if r := search(t, s, SearchInput{Query: "cache", Project: "p"}); r.Mode != ModeLexical || len(r.Hits) != 1 {
		t.Fatalf("mode %q hits %v, want lexical with 1 hit", r.Mode, ids(r))
	}
}
