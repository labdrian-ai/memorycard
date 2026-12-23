package memory

import (
	"context"
	"errors"
	"math"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/labdrian-ai/memorycard/internal/embed"
)

// fakeEmbedder maps text to a vector with fn and records every input.
type fakeEmbedder struct {
	fn    func(string) []float32
	fail  bool
	seen  []string
	kinds []embed.Kind
	model string // empty: bge-m3, the one model with measured thresholds
}

func (f *fakeEmbedder) Model() string {
	if f.model != "" {
		return f.model
	}
	return "bge-m3"
}
func (f *fakeEmbedder) Embed(_ context.Context, texts []string, kind embed.Kind) ([][]float32, error) {
	if f.fail {
		return nil, embed.ErrUnavailable
	}
	f.kinds = append(f.kinds, kind)
	out := make([][]float32, len(texts))
	for i, t := range texts {
		f.seen = append(f.seen, t)
		out[i] = f.fn(t)
	}
	return out, nil
}

func axis(text string) []float32 {
	switch {
	case strings.Contains(text, "NEAR"):
		return []float32{1, 0.1, 0}
	case strings.Contains(text, "ALPHA"):
		return []float32{4, 0, 0} // deliberately not unit length
	default:
		return []float32{0, 1, 0}
	}
}

func withEmbedder(t *testing.T, fe *fakeEmbedder) *Service {
	s := newSvc(t)
	s.SetEmbedder(fe)
	return s
}

func TestSaveStoresNormalizedVector(t *testing.T) {
	s := withEmbedder(t, &fakeEmbedder{fn: axis})
	r := save(t, s, SaveInput{Project: "p", Title: "ALPHA", Body: "body"})
	var model string
	var dim int
	var blob []byte
	if err := s.db.SQL().QueryRow(`select model, dim, vec from vectors where memory_id=?`, r.ID).Scan(&model, &dim, &blob); err != nil {
		t.Fatalf("no vector stored: %v", err)
	}
	if model != "bge-m3" || dim != 3 || len(blob) != 12 {
		t.Errorf("model=%q dim=%d bytes=%d", model, dim, len(blob))
	}
	v := decodeVec(blob)
	var norm float64
	for _, x := range v {
		norm += float64(x) * float64(x)
	}
	if math.Abs(norm-1) > 1e-5 {
		t.Errorf("stored vector norm^2 = %f, want 1", norm)
	}
}

// The first embed input (chunk 0, the row in vectors) is still the title plus
// the truncated body; the rest of a long body goes to further chunks.
func TestEmbedInputIsTitlePlusTruncatedBody(t *testing.T) {
	fe := &fakeEmbedder{fn: axis}
	s := withEmbedder(t, fe)
	save(t, s, SaveInput{Project: "p", Title: "T", Body: strings.Repeat("é", 3000)})
	if len(fe.seen) != wantChunks(3000) {
		t.Fatalf("embed inputs = %d, want %d chunks", len(fe.seen), wantChunks(3000))
	}
	want := "T\n"
	if got := fe.seen[0]; !strings.HasPrefix(got, want) || utf8.RuneCountInString(got) != len(want)+EmbedBodyRunes {
		t.Errorf("embed input has %d runes, want %d", utf8.RuneCountInString(got), len(want)+EmbedBodyRunes)
	}
}

func TestSaveSurvivesEmbedderDownAndPendingCatchesUp(t *testing.T) {
	fe := &fakeEmbedder{fn: axis, fail: true}
	s := withEmbedder(t, fe)
	r := save(t, s, SaveInput{Project: "p", Title: "ALPHA", Body: "body"})
	if r.Action != ActionCreated || len(r.Warnings) == 0 {
		t.Fatalf("got %+v, want created with an embedding-pending warning", r)
	}
	if n := count(t, s, `select count(*) from vectors`); n != 0 {
		t.Fatalf("vectors = %d, want 0 while embedder is down", n)
	}

	fe.fail = false
	n, err := s.EmbedPending(context.Background(), 10)
	if err != nil || n != 1 {
		t.Fatalf("EmbedPending = %d, %v; want 1", n, err)
	}
	if n, err := s.EmbedPending(context.Background(), 10); err != nil || n != 0 {
		t.Errorf("second EmbedPending = %d, %v; want 0", n, err)
	}
	if c := count(t, s, `select count(*) from vectors`); c != 1 {
		t.Errorf("vectors = %d, want 1", c)
	}
}

func TestEmbedPendingReportsEmbedderError(t *testing.T) {
	fe := &fakeEmbedder{fn: axis, fail: true}
	s := withEmbedder(t, fe)
	save(t, s, SaveInput{Project: "p", Title: "t", Body: "b"})
	if _, err := s.EmbedPending(context.Background(), 10); !errors.Is(err, embed.ErrUnavailable) {
		t.Errorf("err = %v, want ErrUnavailable", err)
	}
}

func TestUpdateReplacesVector(t *testing.T) {
	s := withEmbedder(t, &fakeEmbedder{fn: axis})
	id := save(t, s, SaveInput{Project: "p", Title: "ALPHA", Body: "one", TopicKey: "k"}).ID
	save(t, s, SaveInput{Project: "p", Title: "plain", Body: "two", TopicKey: "k"})
	var blob []byte
	if err := s.db.SQL().QueryRow(`select vec from vectors where memory_id=?`, id).Scan(&blob); err != nil {
		t.Fatal(err)
	}
	if v := decodeVec(blob); v[1] < 0.99 {
		t.Errorf("vector not refreshed after update: %v", v)
	}
	if c := count(t, s, `select count(*) from vectors`); c != 1 {
		t.Errorf("vectors = %d, want 1", c)
	}
}

// An edit whose re-embedding fails must not leave the old vector behind:
// EmbedPending has to pick the memory up once the embedder is back.
func TestFailedReembedOnEditIsPickedUpByEmbedPending(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct {
		name string
		edit func(s *Service, id int64) SaveResult
	}{
		{"Update", func(s *Service, id int64) SaveResult {
			title, body := "plain", "two"
			r, err := s.Update(ctx, id, UpdateInput{Title: &title, Body: &body})
			if err != nil {
				t.Fatal(err)
			}
			return r
		}},
		{"Save with topic_key", func(s *Service, id int64) SaveResult {
			return save(t, s, SaveInput{Project: "p", Title: "plain", Body: "two", TopicKey: "k"})
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fe := &fakeEmbedder{fn: axis}
			s := withEmbedder(t, fe)
			id := save(t, s, SaveInput{Project: "p", Title: "ALPHA", Body: "one", TopicKey: "k"}).ID

			fe.fail = true
			r := tc.edit(s, id)
			if r.Action != ActionUpdated || len(r.Warnings) == 0 {
				t.Fatalf("got %+v, want updated with an embedding-pending warning", r)
			}
			if c := count(t, s, `select count(*) from vectors where memory_id=?`, id); c != 0 {
				t.Errorf("stale vector kept after a failed re-embed: vectors = %d, want 0", c)
			}

			fe.fail = false
			if n, err := s.EmbedPending(ctx, 10); err != nil || n != 1 {
				t.Fatalf("EmbedPending = %d, %v; want 1", n, err)
			}
			var blob []byte
			if err := s.db.SQL().QueryRow(`select vec from vectors where memory_id=?`, id).Scan(&blob); err != nil {
				t.Fatal(err)
			}
			if v := decodeVec(blob); v[1] < 0.99 {
				t.Errorf("vector does not match the edited text: %v", v)
			}
		})
	}
}

func TestSaveHintsPossibleDuplicateWithoutBlocking(t *testing.T) {
	s := withEmbedder(t, &fakeEmbedder{fn: axis})
	first := save(t, s, SaveInput{Project: "p", Title: "ALPHA design", Body: "text one"})
	near := save(t, s, SaveInput{Project: "p", Title: "NEAR design", Body: "text two"})
	if near.Action != ActionCreated {
		t.Fatalf("near-duplicate must still be saved: %+v", near)
	}
	if near.Hint == nil || near.Hint.ID != first.ID || near.Hint.Score < ThresholdsFor("bge-m3").DuplicateHint {
		t.Fatalf("hint = %+v, want pointer to %d with score >= %v", near.Hint, first.ID, ThresholdsFor("bge-m3").DuplicateHint)
	}
	far := save(t, s, SaveInput{Project: "p", Title: "unrelated", Body: "text three"})
	if far.Hint != nil {
		t.Errorf("unrelated memory got a hint: %+v", far.Hint)
	}
	other := save(t, s, SaveInput{Project: "q", Title: "NEAR elsewhere", Body: "text four"})
	if other.Hint != nil {
		t.Errorf("hint crossed projects: %+v", other.Hint)
	}
	if n := count(t, s, `select count(*) from memories`); n != 4 {
		t.Errorf("rows = %d, want 4 (hint creates no rows)", n)
	}
}

func TestHintIgnoresSupersededMemories(t *testing.T) {
	s := withEmbedder(t, &fakeEmbedder{fn: axis})
	old := save(t, s, SaveInput{Project: "p", Title: "ALPHA design", Body: "x"})
	save(t, s, SaveInput{Project: "p", Title: "unrelated", Body: "y", Supersedes: old.ID})
	r := save(t, s, SaveInput{Project: "p", Title: "NEAR design", Body: "z"})
	if r.Hint != nil {
		t.Errorf("hint pointed at a superseded memory: %+v", r.Hint)
	}
}

// stallingEmbedder embeds left texts, then answers with what it has and an error.
type stallingEmbedder struct{ left int }

func (*stallingEmbedder) Model() string { return "bge-m3" }

func (e *stallingEmbedder) Embed(_ context.Context, texts []string, _ embed.Kind) ([][]float32, error) {
	var out [][]float32
	for range texts {
		if e.left == 0 {
			return out, embed.ErrUnavailable
		}
		e.left--
		out = append(out, []float32{1, 0, 0})
	}
	return out, nil
}

// An input embedded only in part gets no vectors, and neither does one after it:
// the leading chunks of the long one are not the short one's.
func TestEmbedInputsNeverGivesAnInputTheChunksOfAnother(t *testing.T) {
	s := newSvc(t)
	s.SetEmbedder(&stallingEmbedder{left: 2})
	ins := []SaveInput{
		{Project: "p", Title: "short", Body: "one chunk"},
		{Project: "p", Title: "long", Body: strings.Repeat("word ", 1000)},
		{Project: "p", Title: "last", Body: "one chunk too"},
	}
	err := s.EmbedInputs(context.Background(), ins)
	if !errors.Is(err, embed.ErrUnavailable) || !strings.Contains(err.Error(), "2 of 3 not embedded") {
		t.Errorf("err = %v", err)
	}
	if ins[0].vecs == nil || ins[1].vecs != nil || ins[2].vecs != nil {
		t.Errorf("vectors: %v %v %v, want only the first", ins[0].vecs != nil, ins[1].vecs != nil, ins[2].vecs != nil)
	}
}

// What was embedded before the time ran out is stored and gets its hints, though
// the context of the embedder is over by then.
func TestFinishDeferredKeepsWhatWasEmbeddedInTime(t *testing.T) {
	s := withEmbedder(t, &fakeEmbedder{fn: same, model: "bge-m3"})
	old := save(t, s, SaveInput{Project: "p", Type: "learning", Title: "old", Body: "a"}).ID
	a := save(t, s, SaveInput{Project: "p", Type: "learning", Title: "first", Body: "b", DeferEmbed: true})
	b := save(t, s, SaveInput{Project: "p", Type: "learning", Title: "second", Body: "c", DeferEmbed: true})
	ctx, cancel := context.WithCancel(context.Background())
	s.SetEmbedder(cancelling{&stallingEmbedder{left: 1}, cancel})
	if err := s.FinishDeferred(ctx, []*SaveResult{&a, &b}); !errors.Is(err, embed.ErrUnavailable) {
		t.Errorf("err = %v, want ErrUnavailable", err)
	}
	var ids []int64
	rows, err := s.db.SQL().Query(`select memory_id from vectors order by memory_id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		rows.Scan(&id)
		ids = append(ids, id)
	}
	if len(ids) != 2 || ids[1] != a.ID {
		t.Errorf("vectors of %v, want #%d and #%d", ids, old, a.ID)
	}
	if a.Hint == nil || a.Hint.ID != old || b.Hint != nil {
		t.Errorf("hints: first %+v, second %+v, want #%d and none", a.Hint, b.Hint, old)
	}
}

// cancelling ends the context of the call once the embedder has answered.
type cancelling struct {
	*stallingEmbedder
	cancel context.CancelFunc
}

func (c cancelling) Embed(ctx context.Context, texts []string, kind embed.Kind) ([][]float32, error) {
	defer c.cancel()
	return c.stallingEmbedder.Embed(ctx, texts, kind)
}
