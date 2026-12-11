package memory

import (
	"context"
	"fmt"
	"math"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/labdrian-ai/memorycard/internal/embed"
)

// batchCounter records the size of every embedder request.
type batchCounter struct {
	inner      *fakeEmbedder
	max, texts int
}

func (b *batchCounter) Model() string { return b.inner.Model() }
func (b *batchCounter) Embed(ctx context.Context, texts []string, kind embed.Kind) ([][]float32, error) {
	if len(texts) > b.max {
		b.max = len(texts)
	}
	b.texts += len(texts)
	return b.inner.Embed(ctx, texts, kind)
}

// longBody is n runes of filler with marker placed at rune offset at.
func longBody(n, at int, marker string) string {
	r := []rune(strings.Repeat("x", n))
	if marker != "" {
		copy(r[at:], []rune(marker))
	}
	return string(r)
}

func chunkCount(t *testing.T, s *Service, id int64) int {
	t.Helper()
	return count(t, s, `select count(*) from vector_chunks where memory_id=?`, id)
}

// wantChunks is how many vectors a body of n runes gets: one window, then one
// more per step of EmbedBodyRunes-ChunkOverlapRunes until the end is covered.
func wantChunks(n int) int {
	if n <= EmbedBodyRunes {
		return 1
	}
	step := EmbedBodyRunes - ChunkOverlapRunes
	return 1 + (n-EmbedBodyRunes+step-1)/step
}

func TestDeferredLongMemoryGetsItsChunksInTheOneBatch(t *testing.T) {
	fe := &fakeEmbedder{fn: axis}
	s := withEmbedder(t, fe)
	n := 4000
	long := save(t, s, SaveInput{Project: "p", Title: "T", Body: longBody(n, 0, ""), DeferEmbed: true}).ID
	short := save(t, s, SaveInput{Project: "p", Title: "S", Body: "short", DeferEmbed: true}).ID
	got, err := s.EmbedMemories(context.Background(), []int64{long, short})
	if err != nil || got != 2 {
		t.Fatalf("EmbedMemories = %d, %v, want 2", got, err)
	}
	chunks := wantChunks(n)
	if len(fe.kinds) != 1 || len(fe.seen) != chunks+1 {
		t.Errorf("embed calls = %d texts = %d, want one call with %d texts", len(fe.kinds), len(fe.seen), chunks+1)
	}
	if c := chunkCount(t, s, long); c != chunks-1 {
		t.Errorf("long memory vector_chunks rows = %d, want %d", c, chunks-1)
	}
	if c := chunkCount(t, s, short); c != 0 {
		t.Errorf("short memory vector_chunks rows = %d, want 0", c)
	}
	if c := count(t, s, `select count(*) from vectors`); c != 2 {
		t.Errorf("vectors rows = %d, want 2", c)
	}
}

func TestDeferredBatchSplitsRequestsAtCaptureEmbedBatch(t *testing.T) {
	fe := &fakeEmbedder{fn: axis}
	calls := &batchCounter{inner: fe}
	s := withEmbedder(t, fe)
	s.SetEmbedder(calls)
	var ids []int64
	for i := 0; i < 3; i++ {
		ids = append(ids, save(t, s, SaveInput{Project: "p", Title: fmt.Sprintf("L%d", i), Body: longBody(16000, 0, ""), DeferEmbed: true}).ID)
	}
	got, err := s.EmbedMemories(context.Background(), ids)
	if err != nil || got != 3 {
		t.Fatalf("EmbedMemories = %d, %v, want 3", got, err)
	}
	if calls.max > CaptureEmbedBatch {
		t.Errorf("largest request = %d texts, want at most %d", calls.max, CaptureEmbedBatch)
	}
	for _, id := range ids {
		if c := chunkCount(t, s, id); c != wantChunks(16000)-1 {
			t.Errorf("memory %d vector_chunks rows = %d, want %d", id, c, wantChunks(16000)-1)
		}
	}
}

func TestLongMemoryGetsOneVectorPerChunk(t *testing.T) {
	fe := &fakeEmbedder{fn: axis}
	s := withEmbedder(t, fe)
	n := 4000
	body := longBody(n, n-10, "TAIL")
	id := save(t, s, SaveInput{Project: "p", Title: "T", Body: body}).ID

	chunks := wantChunks(n)
	if chunks < 3 {
		t.Fatalf("test body too short: %d chunks", chunks)
	}
	if len(fe.seen) != chunks {
		t.Fatalf("embedded %d texts, want %d chunks", len(fe.seen), chunks)
	}
	for i, text := range fe.seen {
		if !strings.HasPrefix(text, "T\n") {
			t.Errorf("chunk %d not prefixed with the title: %q", i, text[:10])
		}
		if r := utf8.RuneCountInString(text) - 2; r > EmbedBodyRunes {
			t.Errorf("chunk %d has %d body runes, window is %d", i, r, EmbedBodyRunes)
		}
	}
	// Chunk 0 is exactly what the single vector always embedded.
	if fe.seen[0] != embedText("T", body) {
		t.Error("first chunk differs from the single-vector embed text")
	}
	if !strings.HasSuffix(fe.seen[chunks-1], "TAIL"+strings.Repeat("x", 6)) {
		t.Error("last chunk does not reach the end of the body")
	}
	// Consecutive chunks overlap by ChunkOverlapRunes.
	b := []rune(body)
	step := EmbedBodyRunes - ChunkOverlapRunes
	if want := "T\n" + string(b[step:step+EmbedBodyRunes]); fe.seen[1] != want {
		t.Error("second chunk does not start ChunkOverlapRunes before the end of the first")
	}

	if c := count(t, s, `select count(*) from vectors where memory_id=?`, id); c != 1 {
		t.Errorf("vectors rows = %d, want 1 (chunk 0)", c)
	}
	if c := chunkCount(t, s, id); c != chunks-1 {
		t.Errorf("vector_chunks rows = %d, want %d", c, chunks-1)
	}
}

// Previous behaviour: a memory that fits the window gets one vector, no chunks.
func TestShortMemoryKeepsOneVectorAndNoChunks(t *testing.T) {
	fe := &fakeEmbedder{fn: axis}
	s := withEmbedder(t, fe)
	id := save(t, s, SaveInput{Project: "p", Title: "T", Body: longBody(EmbedBodyRunes, 0, "")}).ID
	if len(fe.seen) != 1 || fe.seen[0] != embedText("T", longBody(EmbedBodyRunes, 0, "")) {
		t.Fatalf("embedded %d texts, want 1 whole-memory text", len(fe.seen))
	}
	if c := count(t, s, `select count(*) from vectors where memory_id=?`, id); c != 1 {
		t.Errorf("vectors rows = %d, want 1", c)
	}
	if c := chunkCount(t, s, id); c != 0 {
		t.Errorf("vector_chunks rows = %d, want 0", c)
	}
}

func TestDenseLiftsAMemoryByItsBestChunk(t *testing.T) {
	fe := &fakeEmbedder{fn: axis}
	s := withEmbedder(t, fe)
	s.SetHybrid(false)
	// The answer sits past the first window; only a later chunk carries it.
	deep := save(t, s, SaveInput{Project: "p", Title: "deep", Body: longBody(3000, 2500, "NEAR")}).ID
	plain := save(t, s, SaveInput{Project: "p", Title: "plain", Body: "nothing"}).ID

	r := search(t, s, SearchInput{Project: "p", Query: "ALPHA"})
	if r.Mode != ModeDense {
		t.Fatalf("mode = %s, want dense", r.Mode)
	}
	if got := ids(r); len(got) != 2 || got[0] != deep {
		t.Fatalf("ranking = %v, want %d (lifted by its best chunk) before %d", got, deep, plain)
	}
	// First window cosine 0, best chunk cosine ~0.995: the score moves a
	// ChunkLift share of the way from the first to the best.
	best := 1 / math.Sqrt(1.01)
	if want := ChunkLift * best; math.Abs(r.Hits[0].Score-want) > 1e-6 {
		t.Errorf("top score = %f, want %f (first window + ChunkLift x the gap to the best chunk)", r.Hits[0].Score, want)
	}
	if r.Hits[1].Score != 0 {
		t.Errorf("plain score = %f, want its own cosine 0", r.Hits[1].Score)
	}
	// The score stays on the first-window scale the confidence threshold was
	// calibrated on, so a match that only a late chunk carries is low confidence.
	if r.Confidence != ConfidenceLow {
		t.Errorf("confidence = %s, want low", r.Confidence)
	}
}

// halfAxis extends axis with HALF, a text half-way between the ALPHA query and
// filler (cosine ~0.707 to ALPHA).
func halfAxis(text string) []float32 {
	if strings.Contains(text, "HALF") {
		return []float32{1, 1, 0}
	}
	return axis(text)
}

// Regression for the T6 benchmark loss: scored by the plain maximum over its
// chunks, a long note with one strong late chunk overtook a short note that
// answers the query as a whole. A late chunk may lift a long note above other
// long notes, never past a note matched better by its first window.
func TestLateChunkDoesNotOvertakeABetterFirstWindow(t *testing.T) {
	s := withEmbedder(t, &fakeEmbedder{fn: halfAxis})
	s.SetHybrid(false)
	short := save(t, s, SaveInput{Project: "p", Title: "short", Body: "HALF"}).ID
	deep := save(t, s, SaveInput{Project: "p", Title: "deep", Body: longBody(3000, 2500, "NEAR")}).ID
	other := save(t, s, SaveInput{Project: "p", Title: "other", Body: longBody(3000, 0, "")}).ID

	r := search(t, s, SearchInput{Project: "p", Query: "ALPHA"})
	if got := ids(r); len(got) != 3 || got[0] != short || got[1] != deep || got[2] != other {
		t.Fatalf("ranking = %v, want short %d, deep %d, other %d", got, short, deep, other)
	}
	// A memory without chunks keeps exactly its single-vector cosine.
	if want := 1 / math.Sqrt2; math.Abs(r.Hits[0].Score-want) > 1e-6 {
		t.Errorf("short score = %f, want its cosine %f", r.Hits[0].Score, want)
	}
	if r.Hits[2].Score != 0 {
		t.Errorf("other score = %f, want 0: none of its chunks match", r.Hits[2].Score)
	}
}

func TestEditReplacesAllChunks(t *testing.T) {
	ctx := context.Background()
	s := withEmbedder(t, &fakeEmbedder{fn: axis})
	id := save(t, s, SaveInput{Project: "p", Title: "T", Body: longBody(5000, 0, ""), TopicKey: "k"}).ID
	if c := chunkCount(t, s, id); c != wantChunks(5000)-1 {
		t.Fatalf("chunks = %d, want %d", c, wantChunks(5000)-1)
	}

	// Shorter but still long: exactly the new number of chunks remains.
	save(t, s, SaveInput{Project: "p", Title: "T", Body: longBody(2000, 0, ""), TopicKey: "k"})
	if c := chunkCount(t, s, id); c != wantChunks(2000)-1 {
		t.Errorf("chunks after shrinking = %d, want %d", c, wantChunks(2000)-1)
	}

	// Short: no chunk is left behind.
	body := "short now"
	if _, err := s.Update(ctx, id, UpdateInput{Body: &body}); err != nil {
		t.Fatal(err)
	}
	if c := chunkCount(t, s, id); c != 0 {
		t.Errorf("chunks after the body became short = %d, want 0", c)
	}
	if c := count(t, s, `select count(*) from vectors where memory_id=?`, id); c != 1 {
		t.Errorf("vectors rows = %d, want 1", c)
	}
}

// A failed re-embed after an edit leaves neither the old vector nor its chunks.
func TestFailedReembedDropsChunksAndPendingRestoresThem(t *testing.T) {
	ctx := context.Background()
	fe := &fakeEmbedder{fn: axis}
	s := withEmbedder(t, fe)
	id := save(t, s, SaveInput{Project: "p", Title: "T", Body: longBody(3000, 0, "")}).ID

	fe.fail = true
	body := longBody(4000, 0, "")
	r, err := s.Update(ctx, id, UpdateInput{Body: &body})
	if err != nil || len(r.Warnings) == 0 {
		t.Fatalf("update = %+v, %v; want an embedding-pending warning", r, err)
	}
	if c := chunkCount(t, s, id); c != 0 {
		t.Errorf("stale chunks kept after a failed re-embed: %d", c)
	}

	fe.fail = false
	// One call for the first window, one for the further chunks.
	for call := 1; call <= 2; call++ {
		if n, err := s.EmbedPending(ctx, 10); err != nil || n != 1 {
			t.Fatalf("EmbedPending call %d = %d, %v; want 1", call, n, err)
		}
	}
	if c := chunkCount(t, s, id); c != wantChunks(4000)-1 {
		t.Errorf("chunks after EmbedPending = %d, want %d", c, wantChunks(4000)-1)
	}
}

// A memory migrated with only its single vector gets its remaining chunks from
// EmbedPending, without re-embedding the window it already has.
func TestEmbedPendingAddsChunksToSingleVectorMemories(t *testing.T) {
	ctx := context.Background()
	fe := &fakeEmbedder{fn: axis}
	s := withEmbedder(t, fe)
	long := save(t, s, SaveInput{Project: "p", Title: "T", Body: longBody(3000, 0, "")}).ID
	save(t, s, SaveInput{Project: "p", Title: "short", Body: "b"})
	if _, err := s.db.SQL().Exec(`delete from vector_chunks`); err != nil {
		t.Fatal(err)
	}
	var before []byte
	if err := s.db.SQL().QueryRow(`select vec from vectors where memory_id=?`, long).Scan(&before); err != nil {
		t.Fatal(err)
	}

	fe.seen = nil
	if n, err := s.EmbedPending(ctx, 10); err != nil || n != 1 {
		t.Fatalf("EmbedPending = %d, %v; want 1", n, err)
	}
	if len(fe.seen) != wantChunks(3000)-1 {
		t.Errorf("embedded %d texts, want only the %d missing chunks", len(fe.seen), wantChunks(3000)-1)
	}
	if c := chunkCount(t, s, long); c != wantChunks(3000)-1 {
		t.Errorf("chunks = %d, want %d", c, wantChunks(3000)-1)
	}
	var after []byte
	if err := s.db.SQL().QueryRow(`select vec from vectors where memory_id=?`, long).Scan(&after); err != nil || string(after) != string(before) {
		t.Errorf("single vector changed by chunk backfill (%v)", err)
	}
	if n, err := s.EmbedPending(ctx, 10); err != nil || n != 0 {
		t.Errorf("second EmbedPending = %d, %v; want 0", n, err)
	}
}

// EmbedPending never sends more than limit texts in one embedder request.
func TestEmbedPendingBatchesChunksByLimit(t *testing.T) {
	ctx := context.Background()
	fe := &fakeEmbedder{fn: axis, fail: true}
	s := withEmbedder(t, fe)
	save(t, s, SaveInput{Project: "p", Title: "T", Body: longBody(6000, 0, "")})
	fe.fail = false
	calls := &batchCounter{inner: fe}
	s.SetEmbedder(calls)
	for call := 1; call <= 2; call++ {
		if n, err := s.EmbedPending(ctx, 2); err != nil || n != 1 {
			t.Fatalf("EmbedPending call %d = %d, %v; want 1", call, n, err)
		}
	}
	if calls.max > 2 {
		t.Errorf("largest embedder request = %d texts, limit is 2", calls.max)
	}
	if calls.texts != wantChunks(6000) {
		t.Errorf("embedded %d texts, want %d", calls.texts, wantChunks(6000))
	}
}

// editDuring runs edit once, inside the first embedder request it sees.
type editDuring struct {
	inner *fakeEmbedder
	edit  func()
}

func (e *editDuring) Model() string { return e.inner.Model() }
func (e *editDuring) Embed(ctx context.Context, texts []string, kind embed.Kind) ([][]float32, error) {
	if f := e.edit; f != nil {
		e.edit = nil
		f()
	}
	return e.inner.Embed(ctx, texts, kind)
}

// An edit that lands while the chunk backfill embeds the old body keeps its
// own chunks: the backfill does not write chunks of a body that is gone.
func TestChunkBackfillDoesNotOverwriteAConcurrentEdit(t *testing.T) {
	ctx := context.Background()
	fe := &fakeEmbedder{fn: axis}
	s := withEmbedder(t, fe)
	id := save(t, s, SaveInput{Project: "p", Title: "T", Body: longBody(3000, 0, "")}).ID
	if _, err := s.db.SQL().Exec(`delete from vector_chunks`); err != nil {
		t.Fatal(err)
	}
	newBody := longBody(6000, 0, "")
	s.SetEmbedder(&editDuring{inner: fe, edit: func() {
		if _, err := s.Update(ctx, id, UpdateInput{Body: &newBody}); err != nil {
			t.Errorf("concurrent update: %v", err)
		}
	}})
	if _, err := s.EmbedPending(ctx, 10); err != nil {
		t.Fatalf("EmbedPending: %v", err)
	}
	if c := chunkCount(t, s, id); c != wantChunks(6000)-1 {
		t.Errorf("chunks = %d, want %d (the edited body's), not %d (the old body's)",
			c, wantChunks(6000)-1, wantChunks(3000)-1)
	}
	if n, err := s.EmbedPending(ctx, 10); err != nil || n != 0 {
		t.Errorf("second EmbedPending = %d, %v; want 0", n, err)
	}
}

// A title-only edit that lands during the chunk backfill keeps its own
// vectors too: every chunk carries the title, so chunks of the old title are
// stale.
func TestChunkBackfillDoesNotOverwriteAConcurrentTitleEdit(t *testing.T) {
	ctx := context.Background()
	fe := &fakeEmbedder{fn: axis}
	s := withEmbedder(t, fe)
	body := longBody(3000, 0, "")
	id := save(t, s, SaveInput{Project: "p", Title: "Old ALPHA", Body: body}).ID
	if _, err := s.db.SQL().Exec(`delete from vector_chunks`); err != nil {
		t.Fatal(err)
	}
	newTitle := "New NEAR"
	s.SetEmbedder(&editDuring{inner: fe, edit: func() {
		if _, err := s.Update(ctx, id, UpdateInput{Title: &newTitle}); err != nil {
			t.Errorf("concurrent update: %v", err)
		}
	}})
	fe.seen = nil
	if _, err := s.EmbedPending(ctx, 10); err != nil {
		t.Fatalf("EmbedPending: %v", err)
	}
	var stored []byte
	if err := s.db.SQL().QueryRow(
		`select vec from vector_chunks where memory_id=? and chunk=1`, id).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	want := unit(axis(embedChunks(newTitle, body)[1]))
	if string(stored) != string(encodeVec(want)) {
		t.Errorf("chunk 1 holds the vector of the old title, want the edited title's")
	}
}

// A long body with a NUL character gets its chunks from the backfill too.
func TestChunkBackfillPicksALongBodyWithANul(t *testing.T) {
	ctx := context.Background()
	fe := &fakeEmbedder{fn: axis}
	s := withEmbedder(t, fe)
	body := "a\x00" + longBody(3000, 0, "")
	id := save(t, s, SaveInput{Project: "p", Title: "T", Body: body}).ID
	if _, err := s.db.SQL().Exec(`delete from vector_chunks`); err != nil {
		t.Fatal(err)
	}
	if n, err := s.EmbedPending(ctx, 10); err != nil || n != 1 {
		t.Fatalf("EmbedPending = %d, %v; want 1", n, err)
	}
	if c, want := chunkCount(t, s, id), wantChunks(utf8.RuneCountInString(body))-1; c != want {
		t.Errorf("chunks = %d, want %d", c, want)
	}
}

func TestFirstWindowsOfEveryPartLeaveTheFurtherChunksPending(t *testing.T) {
	ctx := context.Background()
	fe := &fakeEmbedder{fn: axis}
	s := withEmbedder(t, fe)
	r := save(t, s, SaveInput{Project: "p", Title: "T", Body: longBody(HardCapBytes+1000, 0, ""), DeferEmbed: true})
	if len(r.Parts) < 2 {
		t.Fatalf("test body too short: parts %v", r.Parts)
	}
	got, err := s.EmbedFirstWindows(ctx, r.Parts)
	if err != nil || got != len(r.Parts) {
		t.Fatalf("EmbedFirstWindows = %d, %v, want %d", got, err, len(r.Parts))
	}
	if len(fe.kinds) != 1 || len(fe.seen) != len(r.Parts) {
		t.Errorf("embed calls = %d texts = %d, want one call with %d texts", len(fe.kinds), len(fe.seen), len(r.Parts))
	}
	if c := count(t, s, `select count(*) from vectors`); c != len(r.Parts) {
		t.Errorf("vectors rows = %d, want %d", c, len(r.Parts))
	}
	if c := count(t, s, `select count(*) from vector_chunks`); c != 0 {
		t.Errorf("vector_chunks rows = %d, want 0", c)
	}
	if n, err := s.EmbedPending(ctx, 100); err != nil || n != len(r.Parts) {
		t.Fatalf("EmbedPending = %d, %v, want the %d long parts", n, err, len(r.Parts))
	}
	for _, id := range r.Parts {
		if chunkCount(t, s, id) == 0 {
			t.Errorf("part #%d got no further chunks", id)
		}
	}
}

// Another process may embed a memory whole while a first-window write of it
// waits for the embedder. That later, smaller write keeps what is stored.
func TestFirstWindowWriteKeepsTheChunksStoredMeanwhile(t *testing.T) {
	ctx := context.Background()
	for name, write := range map[string]func(*Service, int64) error{
		"EmbedFirstWindows": func(s *Service, id int64) error {
			_, err := s.EmbedFirstWindows(ctx, []int64{id})
			return err
		},
		"EmbedPending": func(s *Service, _ int64) error {
			_, err := s.EmbedPending(ctx, 10)
			return err
		},
	} {
		t.Run(name, func(t *testing.T) {
			fe := &fakeEmbedder{fn: axis}
			s := withEmbedder(t, fe)
			id := save(t, s, SaveInput{Project: "p", Title: "T", Body: longBody(4000, 0, ""), DeferEmbed: true}).ID
			s.SetEmbedder(&editDuring{inner: fe, edit: func() {
				if _, err := s.EmbedMemories(ctx, []int64{id}); err != nil {
					t.Errorf("concurrent embed: %v", err)
				}
			}})
			if err := write(s, id); err != nil {
				t.Fatal(err)
			}
			if c, want := chunkCount(t, s, id), wantChunks(4000)-1; c != want {
				t.Errorf("chunks = %d, want %d", c, want)
			}
		})
	}
}

// otherModel is a fakeEmbedder that answers as a second model.
type otherModel struct{ *fakeEmbedder }

func (otherModel) Model() string { return "other" }

// Another process may store the first window of a memory with its own model
// while the chunk backfill waits for the embedder. The backfill then writes
// nothing: its chunks would sit under the vector of a different model.
func TestChunkBackfillStoresNothingUnderAnotherModelsFirstWindow(t *testing.T) {
	ctx := context.Background()
	for name, tc := range map[string]struct {
		meanwhile func(*Service, int64) error
		vectors   int // rows of vectors left
		chunks    int // rows of vector_chunks left
	}{
		"first window only": {func(o *Service, _ int64) error {
			_, err := o.EmbedPending(ctx, 10)
			return err
		}, 1, 0},
		"every chunk": {func(o *Service, id int64) error {
			_, err := o.EmbedMemories(ctx, []int64{id})
			return err
		}, 1, wantChunks(4000) - 1},
		"vector gone": {func(o *Service, id int64) error {
			_, err := o.db.SQL().Exec(`delete from vectors where memory_id=?`, id)
			return err
		}, 0, 0},
	} {
		t.Run(name, func(t *testing.T) {
			fe := &fakeEmbedder{fn: axis}
			s := withEmbedder(t, fe)
			id := save(t, s, SaveInput{Project: "p", Title: "T", Body: longBody(4000, 0, "")}).ID
			if _, err := s.db.SQL().Exec(`delete from vector_chunks`); err != nil {
				t.Fatal(err)
			}
			other := New(s.db)
			other.SetEmbedder(otherModel{&fakeEmbedder{fn: func(string) []float32 { return []float32{0, 0, 1} }}})
			s.SetEmbedder(&editDuring{inner: fe, edit: func() {
				if err := tc.meanwhile(other, id); err != nil {
					t.Errorf("concurrent write: %v", err)
				}
			}})
			if _, err := s.EmbedPending(ctx, 10); err != nil {
				t.Fatalf("EmbedPending: %v", err)
			}
			if c := count(t, s, `select count(*) from vectors where memory_id=?`, id); c != tc.vectors {
				t.Errorf("vectors rows = %d, want %d", c, tc.vectors)
			}
			if c := chunkCount(t, s, id); c != tc.chunks {
				t.Errorf("chunks = %d, want %d", c, tc.chunks)
			}
			if c := count(t, s, `select count(*) from vector_chunks where vec != ?`, encodeVec([]float32{0, 0, 1})); c != 0 {
				t.Errorf("%d chunks of the first model are stored, want none", c)
			}
		})
	}
}
