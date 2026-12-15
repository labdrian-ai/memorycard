package memory

import (
	"bytes"
	"context"
	"fmt"
	"testing"

	"github.com/labdrian-ai/memorycard/internal/embed"
)

// modelEmbedder answers as the model it is given, with one fixed vector, and
// says whether it counts as hosted.
type modelEmbedder struct {
	*fakeEmbedder
	model  string
	hosted bool
}

func (m *modelEmbedder) Model() string { return m.model }
func (m *modelEmbedder) Hosted() bool  { return m.hosted }
func (m *modelEmbedder) Host() string  { return "embed.example" }

func asModel(model string, hosted bool, v []float32) *modelEmbedder {
	return &modelEmbedder{&fakeEmbedder{fn: func(string) []float32 { return v }}, model, hosted}
}

var (
	vecA = []float32{1, 0, 0}
	vecB = []float32{0, 1, 0}
	vecC = []float32{0, 0, 1}
)

const longN = 4000

// storedWith saves a long memory with embedder e, so it has a vector and its
// chunks of e's model, and returns its id.
func storedWith(t *testing.T, s *Service, e embed.Embedder, key string) int64 {
	t.Helper()
	s.SetEmbedder(e)
	id := save(t, s, SaveInput{Project: "p", Title: "T" + key, Body: longBody(longN, 0, key), TopicKey: key}).ID
	if n := chunkCount(t, s, id); n != wantChunks(longN)-1 {
		t.Fatalf("setup: %d chunks", n)
	}
	return id
}

// markFor gives memory id the mark of embedder e's destination.
func markFor(t *testing.T, s *Service, id int64, e *modelEmbedder) {
	t.Helper()
	if _, err := s.db.SQL().Exec(`insert or replace into embed_marks(memory_id, model, host) values (?,?,?)`, id, e.model, e.Host()); err != nil {
		t.Fatal(err)
	}
}

type vecState struct {
	model  string
	base   []byte
	chunks [][]byte
}

func stateOf(t *testing.T, s *Service, id int64) vecState {
	t.Helper()
	var st vecState
	s.db.SQL().QueryRow(`select model, vec from vectors where memory_id=?`, id).Scan(&st.model, &st.base)
	rows, err := s.db.SQL().Query(`select vec from vector_chunks where memory_id=? order by chunk`, id)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var b []byte
		rows.Scan(&b)
		st.chunks = append(st.chunks, b)
	}
	return st
}

func (a vecState) equal(b vecState) bool {
	if a.model != b.model || !bytes.Equal(a.base, b.base) || len(a.chunks) != len(b.chunks) {
		return false
	}
	for i := range a.chunks {
		if !bytes.Equal(a.chunks[i], b.chunks[i]) {
			return false
		}
	}
	return true
}

// onlyOf reports whether every vector of the state is v, of model.
func (a vecState) onlyOf(model string, v []float32) bool {
	if a.model != model || !bytes.Equal(a.base, encodeVec(unit(v))) {
		return false
	}
	for _, c := range a.chunks {
		if !bytes.Equal(c, encodeVec(unit(v))) {
			return false
		}
	}
	return true
}

type pairCase struct {
	stored, current *modelEmbedder
	protected       bool
	marked          bool // give the memory the mark of the current hosted destination
}

func pairCases() map[string]pairCase {
	return map[string]pairCase{
		"hosted then ollama":                   {asModel("openai:a", true, vecA), asModel("fake", false, vecB), true, false},
		"ollama then hosted":                   {asModel("fake", false, vecA), asModel("openai:b", true, vecB), true, true},
		"hosted then hosted":                   {asModel("openai:a", true, vecA), asModel("openai:b", true, vecB), true, true},
		"gemini then hosted":                   {asModel("gemini:g", true, vecA), asModel("openai:b", true, vecB), true, true},
		"loopback openai then loopback openai": {asModel("openai:a", false, vecA), asModel("openai:b", false, vecB), true, false},
		"loopback openai then ollama":          {asModel("openai:a", false, vecA), asModel("fake", false, vecB), true, false},
		"ollama then ollama":                   {asModel("fake", false, vecA), asModel("fake2", false, vecB), false, false},
		"ollama then loopback openai":          {asModel("fake", false, vecA), asModel("openai:b", false, vecB), false, false},
	}
}

func TestProtectedVectorsSurviveEveryEmbedPath(t *testing.T) {
	ctx := context.Background()
	ops := map[string]func(*Service, int64) error{
		"EmbedPending": func(s *Service, _ int64) error {
			for i := 0; i < 5; i++ {
				if n, err := s.EmbedPending(ctx, 10); err != nil || n == 0 {
					return err
				}
			}
			return fmt.Errorf("EmbedPending does not end")
		},
		"CatchUp": func(s *Service, _ int64) error { _, err := s.CatchUp(ctx); return err },
		"EmbedMemories": func(s *Service, id int64) error {
			_, err := s.EmbedMemories(ctx, []int64{id})
			return err
		},
		"EmbedFirstWindows": func(s *Service, id int64) error {
			_, err := s.EmbedFirstWindows(ctx, []int64{id})
			return err
		},
	}
	for name, c := range pairCases() {
		if !c.protected {
			continue
		}
		for opName, op := range ops {
			t.Run(name+"/"+opName, func(t *testing.T) {
				s := newSvc(t)
				id := storedWith(t, s, c.stored, "k")
				before := stateOf(t, s, id)
				if c.marked {
					markFor(t, s, id, c.current)
				}
				s.SetEmbedder(c.current)
				if err := op(s, id); err != nil {
					t.Fatal(err)
				}
				if got := stateOf(t, s, id); !got.equal(before) {
					t.Errorf("the vector was replaced: model %q, %d chunks", got.model, len(got.chunks))
				}
				if len(c.current.seen) != 0 {
					t.Errorf("the embedder received %d texts, want none", len(c.current.seen))
				}
			})
		}
	}
}

func TestSendStoredReplacesProtectedVectorsWithChunksOfTheNewModelOnly(t *testing.T) {
	ctx := context.Background()
	for name, c := range pairCases() {
		if !c.protected {
			continue
		}
		for opName, op := range map[string]func(*Service, int64) error{
			"EmbedPending": func(s *Service, _ int64) error { drain(t, s); return nil },
			"EmbedMemories": func(s *Service, id int64) error {
				_, err := s.EmbedMemories(ctx, []int64{id})
				return err
			},
			"CatchUp": func(s *Service, _ int64) error {
				_, err := s.CatchUp(ctx)
				if err == nil {
					drain(t, s)
				}
				return err
			},
		} {
			t.Run(name+"/"+opName, func(t *testing.T) {
				s := newSvc(t)
				id := storedWith(t, s, c.stored, "k")
				s.SetEmbedder(c.current)
				if err := s.SendStored(context.Background()); err != nil {
					t.Fatal(err)
				}
				if err := op(s, id); err != nil {
					t.Fatal(err)
				}
				got := stateOf(t, s, id)
				if !got.onlyOf(c.current.model, c.current.fn("")) {
					t.Errorf("model %q, %d chunks: not all of the new model", got.model, len(got.chunks))
				}
				if len(got.chunks) != wantChunks(longN)-1 {
					t.Errorf("chunks = %d", len(got.chunks))
				}
			})
		}
	}
}

func TestVectorsReplaceAsTodayBetweenOllamaModelsAndToLoopbackOpenAI(t *testing.T) {
	for name, c := range pairCases() {
		if c.protected {
			continue
		}
		t.Run(name, func(t *testing.T) {
			s := newSvc(t)
			id := storedWith(t, s, c.stored, "k")
			s.SetEmbedder(c.current)
			drain(t, s)
			got := stateOf(t, s, id)
			if !got.onlyOf(c.current.model, c.current.fn("")) || len(got.chunks) != wantChunks(longN)-1 {
				t.Errorf("model %q, %d chunks, want all of %q", got.model, len(got.chunks), c.current.model)
			}
		})
	}
}

func TestAnEditUnderTheOtherConfigurationReplacesTheVector(t *testing.T) {
	for name, c := range pairCases() {
		if !c.protected {
			continue
		}
		t.Run(name, func(t *testing.T) {
			s := newSvc(t)
			id := storedWith(t, s, c.stored, "k")
			s.SetEmbedder(c.current)
			r := save(t, s, SaveInput{Project: "p", Title: "Tk", Body: longBody(longN, 0, "k") + " edited", TopicKey: "k"})
			if r.ID != id || r.Action != ActionUpdated {
				t.Fatalf("%+v", r)
			}
			got := stateOf(t, s, id)
			if !got.onlyOf(c.current.model, c.current.fn("")) {
				t.Errorf("model %q: the edit did not replace the vector", got.model)
			}
		})
	}
}

func TestASaveThatOnlyRestoresNeitherEmbedsNorReplacesAProtectedVector(t *testing.T) {
	ctx := context.Background()
	yes := true
	for name, c := range pairCases() {
		if !c.protected {
			continue
		}
		t.Run(name, func(t *testing.T) {
			s := newSvc(t)
			id := storedWith(t, s, c.stored, "k")
			if _, err := s.Update(ctx, id, UpdateInput{Archive: &yes}); err != nil {
				t.Fatal(err)
			}
			if c.marked {
				markFor(t, s, id, c.current)
			}
			before := stateOf(t, s, id)
			s.SetEmbedder(c.current)
			r := save(t, s, SaveInput{Project: "p", Title: "Tk", Body: longBody(longN, 0, "k"), TopicKey: "k"})
			if r.ID != id || r.Action != ActionUpdated {
				t.Fatalf("%+v, want a restore", r)
			}
			if got := stateOf(t, s, id); !got.equal(before) {
				t.Errorf("the vector was replaced: model %q", got.model)
			}
			if len(c.current.seen) != 0 {
				t.Errorf("the embedder received %d texts", len(c.current.seen))
			}
		})
	}
}

func TestAMarkedMemoryWithAnOllamaVectorIsNotEmbeddedByARestore(t *testing.T) {
	ctx := context.Background()
	yes := true
	s := newSvc(t)
	id := storedWith(t, s, asModel("fake", false, vecA), "k")
	hosted := asModel("openai:b", true, vecB)
	markFor(t, s, id, hosted)
	if _, err := s.Update(ctx, id, UpdateInput{Archive: &yes}); err != nil {
		t.Fatal(err)
	}
	s.SetEmbedder(hosted)
	save(t, s, SaveInput{Project: "p", Title: "Tk", Body: longBody(longN, 0, "k"), TopicKey: "k"})
	if len(hosted.seen) != 0 || stateOf(t, s, id).model != "fake" {
		t.Errorf("seen %d texts, model %q", len(hosted.seen), stateOf(t, s, id).model)
	}
}

// raceEmbedder stores a vector of another process, of model "openai:other"
// with a chunk, during its first embed call.
type raceEmbedder struct {
	*modelEmbedder
	s    *Service
	done bool
}

func (r *raceEmbedder) Embed(ctx context.Context, texts []string, kind embed.Kind) ([][]float32, error) {
	if !r.done {
		r.done = true
		plantOther(r.s)
	}
	return r.modelEmbedder.Embed(ctx, texts, kind)
}

// plantOther is what the other process stores.
func plantOther(s *Service) {
	_, err := s.db.SQL().Exec(`insert or replace into vectors(memory_id, model, dim, vec) select id, 'openai:other', 3, ? from memories`, encodeVec(vecC))
	if err == nil {
		_, err = s.db.SQL().Exec(`delete from vector_chunks`)
	}
	if err == nil {
		_, err = s.db.SQL().Exec(`insert into vector_chunks(memory_id, chunk, vec) select id, 1, ? from memories`, encodeVec(vecC))
	}
	if err != nil {
		panic(err)
	}
}

func nothingOverwritten(t *testing.T, s *Service, id int64) {
	t.Helper()
	st := stateOf(t, s, id)
	if st.model != "openai:other" || !bytes.Equal(st.base, encodeVec(vecC)) || len(st.chunks) != 1 || !bytes.Equal(st.chunks[0], encodeVec(vecC)) {
		t.Errorf("overwritten: model %q, %d chunks", st.model, len(st.chunks))
	}
}

func TestAProtectedVectorStoredDuringTheEmbedCallIsNotOverwritten(t *testing.T) {
	ctx := context.Background()
	long := longBody(longN, 0, "")
	t.Run("index", func(t *testing.T) {
		s := newSvc(t)
		s.SetEmbedder(&raceEmbedder{modelEmbedder: asModel("fake", false, vecA), s: s})
		id := save(t, s, SaveInput{Project: "p", Title: "T", Body: long}).ID
		nothingOverwritten(t, s, id)
	})
	t.Run("EmbedMemories", func(t *testing.T) {
		s := newSvc(t)
		id := save(t, s, SaveInput{Project: "p", Title: "T", Body: long, DeferEmbed: true}).ID
		s.SetEmbedder(&raceEmbedder{modelEmbedder: asModel("fake", false, vecA), s: s})
		if _, err := s.EmbedMemories(ctx, []int64{id}); err != nil {
			t.Fatal(err)
		}
		nothingOverwritten(t, s, id)
	})
	t.Run("EmbedPending first window and loop ends", func(t *testing.T) {
		s := newSvc(t)
		id := save(t, s, SaveInput{Project: "p", Title: "T", Body: long, DeferEmbed: true}).ID
		fe := &raceEmbedder{modelEmbedder: asModel("fake", false, vecA), s: s}
		s.SetEmbedder(fe)
		for i := 0; ; i++ {
			if i > 3 {
				t.Fatal("the EmbedPendingIDs loop does not end")
			}
			ids, err := s.EmbedPendingIDs(ctx, 10)
			if err != nil {
				t.Fatal(err)
			}
			if len(ids) == 0 {
				break
			}
		}
		nothingOverwritten(t, s, id)
	})
	// putVectors with vectors precomputed (the capture gate) and putFirstWindow,
	// called as the code does once its embed call returns.
	for name, put := range map[string]func(*Service, int64) error{
		"putVectors with a base": func(s *Service, id int64) error {
			return s.putVectors(ctx, id, "T", long, vecA, [][]float32{vecA, vecA})
		},
		"putVectors with chunks only": func(s *Service, id int64) error {
			return s.putVectors(ctx, id, "T", long, nil, [][]float32{vecA, vecA})
		},
		"putFirstWindow": func(s *Service, id int64) error {
			return s.putFirstWindow(ctx, id, "T", long, vecA)
		},
	} {
		t.Run(name, func(t *testing.T) {
			s := newSvc(t)
			s.SetEmbedder(asModel("fake", false, vecA))
			id := save(t, s, SaveInput{Project: "p", Title: "T", Body: long, DeferEmbed: true}).ID
			plantOther(s)
			if err := put(s, id); err != nil {
				t.Fatal(err)
			}
			nothingOverwritten(t, s, id)
		})
	}
}

func TestHeldCountCountsWhatPlainEmbedLeavesOutAndSendStoredWouldSend(t *testing.T) {
	ctx := context.Background()
	hosted := asModel("openai:b", true, vecB)
	s := newSvc(t)
	mk := func(key string, with *modelEmbedder, marked bool) int64 {
		var id int64
		if with == nil {
			s.SetEmbedder(nil)
			id = save(t, s, SaveInput{Project: "p", Title: "T" + key, Body: "body " + key}).ID
		} else {
			id = storedWith(t, s, with, key)
		}
		if marked {
			markFor(t, s, id, hosted)
		}
		return id
	}
	mk("unmarked-none", nil, false)                                  // held: not marked
	mk("marked-none", nil, true)                                     // sent by plain embed: not held
	mk("marked-ollama", asModel("fake", false, vecA), true)          // held: protected vector
	mk("unmarked-ollama", asModel("fake", false, vecA), false)       // held, counted once
	mk("marked-hosted-other", asModel("openai:a", true, vecA), true) // held: protected
	mk("marked-current", hosted, true)                               // complete, not pending
	s.SetEmbedder(hosted)
	if n := held(t, s); n != 4 {
		t.Errorf("HeldCount = %d, want 4", n)
	}
	if n, err := s.ProtectedCount(ctx); err != nil || n != 3 {
		t.Errorf("ProtectedCount = %d, %v, want 3", n, err)
	}
	s.SetEmbedder(asModel("fake", false, vecA))
	if n, err := s.ProtectedCount(ctx); err != nil || n != 2 {
		t.Errorf("ProtectedCount with ollama = %d, %v, want 2 (the openai:a and the openai:b one)", n, err)
	}
}
