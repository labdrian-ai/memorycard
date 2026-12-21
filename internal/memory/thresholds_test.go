package memory

import (
	"context"
	"testing"
)

func TestThresholdsFor(t *testing.T) {
	bge := Thresholds{DuplicateHint: 0.97, NearDuplicate: 0.89, Neighbour: 0.75, Confidence: 0.48}
	small := Thresholds{DuplicateHint: 0.94, NearDuplicate: 0.86, Neighbour: 0.61, Confidence: 0.39}
	for model, want := range map[string]Thresholds{
		"bge-m3":                             bge,
		"bge-m3:latest":                      bge,
		"openai:bge-m3":                      {},
		"bge-m3:q8_0":                        {},
		"bge-m3@512":                         {},
		"openai:bge-m3@512":                  {},
		"nomic-embed-text":                   {},
		"":                                   {},
		"openai:text-embedding-3-small":      small,
		"openai:text-embedding-3-small@512":  {},
		"openai:text-embedding-3-small@1536": {},
		"openai:text-embedding-3-large":      {},
		"text-embedding-3-small":             {},
		"gemini:gemini-embedding-2":          {},
	} {
		if got := ThresholdsFor(model); got != want {
			t.Errorf("ThresholdsFor(%q) = %+v, want %+v", model, got, want)
		}
	}
}

// unmeasured is a model with no thresholds.
func unmeasured(fn func(string) []float32) *fakeEmbedder {
	return &fakeEmbedder{fn: fn, model: "unmeasured"}
}

func same(string) []float32 { return []float32{1, 0, 0} }

func TestSaveWithoutThresholdsHintsAndNamesNothing(t *testing.T) {
	for model, measured := range map[string]bool{"bge-m3": true, "unmeasured": false} {
		s := withEmbedder(t, &fakeEmbedder{fn: same, model: model})
		first := save(t, s, SaveInput{Project: "p", Type: "learning", Title: "one", Body: "same text"})
		second := save(t, s, SaveInput{Project: "p", Type: "learning", Title: "two", Body: "same text again"})
		if measured {
			if second.Hint == nil || second.Hint.ID != first.ID || len(second.Neighbours) != 0 {
				t.Errorf("%s: hint=%+v neighbours=%+v, want a hint at #%d", model, second.Hint, second.Neighbours, first.ID)
			}
			third := save(t, s, SaveInput{Project: "p", Type: "learning", Title: "three", Body: "x"})
			if third.Hint == nil || len(third.Neighbours) == 0 {
				t.Errorf("%s: third hint=%+v neighbours=%+v, want both", model, third.Hint, third.Neighbours)
			}
		} else if second.Hint != nil || second.Neighbours != nil {
			t.Errorf("%s: hint=%+v neighbours=%+v, want none", model, second.Hint, second.Neighbours)
		}
	}
}

func TestFinishDeferredWithoutThresholdsHintsAndNamesNothing(t *testing.T) {
	for model, measured := range map[string]bool{"bge-m3": true, "unmeasured": false} {
		s := withEmbedder(t, &fakeEmbedder{fn: same, model: model})
		old := save(t, s, SaveInput{Project: "p", Type: "learning", Title: "old", Body: "b"}).ID
		save(t, s, SaveInput{Project: "p", Type: "learning", Title: "older", Body: "c"})
		r := save(t, s, SaveInput{Project: "p", Type: "learning", Title: "new", Body: "d", DeferEmbed: true})
		if err := s.FinishDeferred(context.Background(), []*SaveResult{&r}); err != nil {
			t.Fatal(err)
		}
		if measured {
			if r.Hint == nil || r.Hint.ID != old || len(r.Neighbours) == 0 {
				t.Errorf("%s: hint=%+v neighbours=%+v, want both", model, r.Hint, r.Neighbours)
			}
		} else if r.Hint != nil || r.Neighbours != nil {
			t.Errorf("%s: hint=%+v neighbours=%+v, want none", model, r.Hint, r.Neighbours)
		}
	}
}

func TestGateWithoutThresholdsSkipsNothing(t *testing.T) {
	for model, measured := range map[string]bool{"bge-m3": true, "unmeasured": false} {
		ctx := context.Background()
		s := withEmbedder(t, &fakeEmbedder{fn: same, model: model})
		save(t, s, SaveInput{Project: "p", Type: "learning", Title: "old", Body: "b"})
		ins := []SaveInput{{Project: "p", Type: "learning", Title: "new", Body: "d", DeferEmbed: true, SkipNearDuplicate: true}}
		if err := s.EmbedInputs(ctx, ins); err != nil {
			t.Fatal(err)
		}
		r := save(t, s, ins[0])
		if measured && r.Action != ActionNearDuplicate {
			t.Errorf("%s: action = %q, want a skip", model, r.Action)
		}
		if !measured && r.Action != ActionCreated {
			t.Errorf("%s: action = %q, want created even at cosine 1", model, r.Action)
		}
	}
}

func TestConfidenceWithoutThresholdsIsUnknownAndNeverWidens(t *testing.T) {
	for _, hybrid := range []bool{false, true} {
		for model, measured := range map[string]bool{"bge-m3": true, "unmeasured": false} {
			s := withEmbedder(t, &fakeEmbedder{fn: topicVec, model: model})
			s.SetHybrid(hybrid)
			save(t, s, SaveInput{Project: "p", Title: "Auth model", Body: "auth tokens"})
			other := save(t, s, SaveInput{Project: "q", Title: "Cache policy", Body: "cache with LRU"}).ID
			r := search(t, s, SearchInput{Query: "cache", Project: "p"})
			if measured {
				if !r.Widened || len(r.Hits) == 0 || r.Hits[0].ID != other || r.Confidence != ConfidenceOK {
					t.Errorf("%s hybrid=%v: widened=%v conf=%q hits=%v, want widened to #%d", model, hybrid, r.Widened, r.Confidence, ids(r), other)
				}
				continue
			}
			if r.Widened || r.Confidence != ConfidenceUnknown || len(r.Hits) == 0 {
				t.Errorf("%s hybrid=%v: widened=%v conf=%q hits=%v, want unknown, not widened, with hits", model, hybrid, r.Widened, r.Confidence, ids(r))
			}
			if none := search(t, s, SearchInput{Query: "weather forecast", Project: "zzz", Type: "nothing"}); none.Confidence != ConfidenceLow {
				t.Errorf("%s hybrid=%v: no hits gave %q, want low", model, hybrid, none.Confidence)
			}
		}
	}
}
