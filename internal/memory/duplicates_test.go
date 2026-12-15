package memory

import (
	"context"
	"errors"
	"math"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

// angles embeds a title ending in a number of degrees as the unit vector at
// that angle, so the cosine of two memories is the cosine of the difference.
func angles(text string) []float32 {
	title, _, _ := strings.Cut(text, "\n")
	fields := strings.Fields(title)
	deg, _ := strconv.ParseFloat(fields[len(fields)-1], 64)
	rad := deg * math.Pi / 180
	return []float32{float32(math.Cos(rad)), float32(math.Sin(rad))}
}

func cosDeg(deg float64) float64 { return math.Cos(deg * math.Pi / 180) }

// groupsOf reduces a report to the ids of each group, first learning first.
func groupsOf(r DuplicatesReport) [][]int64 {
	var out [][]int64
	for _, g := range r.Groups {
		ids := []int64{g.First.ID}
		for _, m := range g.Repeats {
			ids = append(ids, m.ID)
		}
		out = append(out, ids)
	}
	return out
}

func duplicatesOf(t *testing.T, s *Service, in DuplicatesInput) DuplicatesReport {
	t.Helper()
	r, err := s.Duplicates(context.Background(), in)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestDuplicatesGroupsAroundTheOldestWithoutChaining(t *testing.T) {
	s := withEmbedder(t, &fakeEmbedder{fn: angles})
	a := learn(t, s, "p", "a 0")
	b := learn(t, s, "p", "b 10")
	if _, err := s.db.SQL().Exec(`update memories set pinned = 1 where id = ?`, b); err != nil {
		t.Fatal(err)
	}
	c := learn(t, s, "p", "c 20") // like b, but not like a
	d := learn(t, s, "p", "d 22") // like c
	e := learn(t, s, "p", "e 12") // like a and c, more like c
	learn(t, s, "p", "alone 90")

	r := duplicatesOf(t, s, DuplicatesInput{Project: "p", Min: cosDeg(15)})
	want := [][]int64{{c, d, e}, {a, b}} // most repeats first
	if got := groupsOf(r); !reflect.DeepEqual(got, want) {
		t.Fatalf("groups = %v, want %v", got, want)
	}
	if got := r.Groups[1].Repeats[0].Score; math.Abs(got-cosDeg(10)) > 1e-5 {
		t.Errorf("score of b = %f, want %f", got, cosDeg(10))
	}
	if !r.Groups[1].Repeats[0].Pinned || r.Groups[1].First.Pinned {
		t.Errorf("pinned: first = %v, repeat = %v, want only the repeat", r.Groups[1].First.Pinned, r.Groups[1].Repeats[0].Pinned)
	}
	if r.Model != "bge-m3" {
		t.Errorf("model = %q, want bge-m3", r.Model)
	}
	if r.Learnings != 6 || r.NoVector != 0 {
		t.Errorf("learnings = %d, no vector = %d, want 6 and 0", r.Learnings, r.NoVector)
	}
}

func TestDuplicatesComparesOnlyEmbeddedActiveLearningsOfOneProject(t *testing.T) {
	fe := &fakeEmbedder{fn: angles}
	s := withEmbedder(t, fe)
	first := learn(t, s, "p", "first 0")
	again := learn(t, s, "p", "again 1")
	other := learn(t, s, "q", "other 0")
	otherAgain := learn(t, s, "q", "other again 1")
	learn(t, s, "r", "only one here 0")
	archived := learn(t, s, "p", "archived 2")
	save(t, s, SaveInput{Project: "p", Type: "decision", Title: "decision 0", Body: "b"})
	if _, err := s.db.SQL().Exec(`update memories set status = 'archived' where id = ?`, archived); err != nil {
		t.Fatal(err)
	}
	fe.fail = true
	learn(t, s, "p", "not embedded 0")
	fe.fail = false
	embeds := len(fe.seen)

	r := duplicatesOf(t, s, DuplicatesInput{Project: "p", Min: 0.9})
	if got, want := groupsOf(r), [][]int64{{first, again}}; !reflect.DeepEqual(got, want) {
		t.Errorf("groups of p = %v, want %v", got, want)
	}
	if r.Learnings != 2 || r.NoVector != 1 {
		t.Errorf("learnings = %d, no vector = %d, want 2 and 1", r.Learnings, r.NoVector)
	}
	r = duplicatesOf(t, s, DuplicatesInput{Min: 0.9})
	if got, want := groupsOf(r), [][]int64{{first, again}, {other, otherAgain}}; !reflect.DeepEqual(got, want) {
		t.Errorf("groups of every project = %v, want %v", got, want)
	}
	if r.Groups[1].Project != "q" {
		t.Errorf("project of the second group = %q, want q", r.Groups[1].Project)
	}

	var uses, events int
	if err := s.db.SQL().QueryRow(`select (select sum(use_count) from memories), (select count(*) from events)`).Scan(&uses, &events); err != nil {
		t.Fatal(err)
	}
	if uses != 0 || events != 0 || len(fe.seen) != embeds {
		t.Errorf("use_count = %d, events = %d, embedder inputs +%d, want all 0", uses, events, len(fe.seen)-embeds)
	}
}

func TestDuplicatesNeedsTheEmbedder(t *testing.T) {
	if _, err := newSvc(t).Duplicates(context.Background(), DuplicatesInput{Min: 0.9}); !errors.Is(err, ErrNoEmbedder) {
		t.Errorf("err = %v, want ErrNoEmbedder", err)
	}
}
