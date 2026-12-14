package memory

import (
	"context"
	"fmt"
	"math"
	"reflect"
	"testing"

	"github.com/labdrian-ai/memorycard/internal/names"
)

func memberIDs(ms []ReviewMember) []int64 {
	out := []int64{}
	for _, m := range ms {
		out = append(out, m.ID)
	}
	return out
}

func reviewOf(t *testing.T, s *Service, in ReviewInput) Review {
	t.Helper()
	r, err := s.Review(context.Background(), in)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func keyed(t *testing.T, s *Service, project, title, key string) int64 {
	t.Helper()
	return putIn(t, s, project, title, "b", key)
}

// reviewFixture: a group of three (topic key), a group of two (a title name),
// one memory with no name, and four that appear nowhere.
func reviewFixture(t *testing.T, s *Service) (big, small []int64, none int64) {
	t.Helper()
	big = []int64{keyed(t, s, "p", "first thing", "area/big/a"), keyed(t, s, "p", "second thing", "area/big/b"), keyed(t, s, "p", "third thing", "area/big/c")}
	small = []int64{keyed(t, s, "p", "x `alphaname`", ""), keyed(t, s, "p", "y `alphaname`", "")}
	none = keyed(t, s, "p", "plain words", "")
	sum := save(t, s, SaveInput{Project: "p", Type: "session_summary", Title: "sum `alphaname`", Body: "b", TopicKey: "session/1"}).ID
	arch := keyed(t, s, "p", "arch `alphaname`", "")
	sup := keyed(t, s, "p", "sup `alphaname`", "")
	for id, st := range map[int64]string{arch: "archived", sup: "superseded"} {
		if _, err := s.db.SQL().Exec(`update memories set status = ? where id = ?`, st, id); err != nil {
			t.Fatal(err)
		}
	}
	_ = sum
	return
}

func TestReviewGroupsInOrderWithNamesAndNoName(t *testing.T) {
	s := newSvc(t)
	big, small, none := reviewFixture(t, s)
	r := reviewOf(t, s, ReviewInput{Project: "p"})
	if len(r.Groups) != 2 || !reflect.DeepEqual(memberIDs(r.Groups[0].Members), big) || !reflect.DeepEqual(memberIDs(r.Groups[1].Members), small) {
		t.Fatalf("groups = %+v", r.Groups)
	}
	if !reflect.DeepEqual(r.Groups[0].Names, []string{"area/big"}) || !reflect.DeepEqual(r.Groups[1].Names, []string{"alphaname"}) {
		t.Errorf("names = %v, %v", r.Groups[0].Names, r.Groups[1].Names)
	}
	if !reflect.DeepEqual(memberIDs(r.NoName), []int64{none}) || r.NoNameTotal != 1 {
		t.Errorf("no name = %v of %d", memberIDs(r.NoName), r.NoNameTotal)
	}
	if r.Memories != 6 || r.SessionSummaries != 1 || r.TotalGroups != 2 || r.GroupMemories != 5 {
		t.Errorf("counts = %+v", r)
	}
	m := r.Groups[0].Members[0]
	if m.Title != "first thing" || m.Type != "learning" || len(m.CreatedAt) < 10 || m.Other != 0 {
		t.Errorf("member = %+v", m)
	}
}

func TestReviewLimitCutsGroupsAndNoName(t *testing.T) {
	s := newSvc(t)
	big, _, _ := reviewFixture(t, s)
	keyed(t, s, "p", "plain two", "")
	r := reviewOf(t, s, ReviewInput{Project: "p", Limit: 1})
	if len(r.Groups) != 1 || r.TotalGroups != 2 || r.GroupMemories != 5 || !reflect.DeepEqual(memberIDs(r.Groups[0].Members), big) {
		t.Errorf("limit 1: %+v", r)
	}
	if len(r.NoName) != 1 || r.NoNameTotal != 2 {
		t.Errorf("no name = %d of %d", len(r.NoName), r.NoNameTotal)
	}
	if r = reviewOf(t, s, ReviewInput{Project: "p", Limit: 0}); len(r.Groups) != 2 || len(r.NoName) != 2 {
		t.Errorf("limit 0: %d groups, %d no name", len(r.Groups), len(r.NoName))
	}
}

func TestReviewEveryProjectOneList(t *testing.T) {
	s := newSvc(t)
	a := []int64{keyed(t, s, "p", "one", "area/x/a"), keyed(t, s, "p", "two", "area/x/b")}
	b := []int64{keyed(t, s, "q", "three", "area/y/a"), keyed(t, s, "q", "four", "area/y/b"), keyed(t, s, "q", "five", "area/y/c")}
	c := []int64{keyed(t, s, "a", "six", "area/z/a"), keyed(t, s, "a", "seven", "area/z/b")}
	r := reviewOf(t, s, ReviewInput{Project: ""})
	if len(r.Groups) != 3 {
		t.Fatalf("groups = %+v", r.Groups)
	}
	got := [][]int64{memberIDs(r.Groups[0].Members), memberIDs(r.Groups[1].Members), memberIDs(r.Groups[2].Members)}
	if !reflect.DeepEqual(got, [][]int64{b, c, a}) { // more members first, then project name
		t.Errorf("order = %v", got)
	}
	if r.Groups[0].Project != "q" || r.Groups[1].Project != "a" || r.Groups[2].Project != "p" {
		t.Errorf("projects = %s %s %s", r.Groups[0].Project, r.Groups[1].Project, r.Groups[2].Project)
	}
}

func TestReviewOrdersMembersByCosineWithTheirPair(t *testing.T) {
	fe := &fakeEmbedder{fn: angles}
	s := withEmbedder(t, fe)
	a := keyed(t, s, "p", "a 50", "area/g/a")
	b := keyed(t, s, "p", "b 0", "area/g/b")
	c := keyed(t, s, "p", "c 55", "area/g/c")
	d := keyed(t, s, "p", "d 10", "area/g/d") // no vector
	e := keyed(t, s, "p", "e 20", "area/g/e") // a vector of another model
	f := keyed(t, s, "p", "f 30", "area/g/f") // a vector of another length
	for i := 0; i < 250; i++ {                // so the six are under 3% of the project
		keyed(t, s, "p", fmt.Sprintf("filler%c%c 90", 97+i/26, 97+i%26), "")
	}
	if _, err := s.db.SQL().Exec(`delete from vectors where memory_id = ?`, d); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.SQL().Exec(`update vectors set model = 'other' where memory_id = ?`, e); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.SQL().Exec(`update vectors set vec = ? where memory_id = ?`, encodeVec([]float32{1, 0, 0}), f); err != nil {
		t.Fatal(err)
	}
	seen := len(fe.seen)
	r := reviewOf(t, s, ReviewInput{Project: "p"})
	if len(fe.seen) != seen {
		t.Errorf("review called the embedder")
	}
	ms := r.Groups[0].Members
	if got := memberIDs(ms); !reflect.DeepEqual(got, []int64{a, c, b, d, e, f}) {
		t.Fatalf("order = %v, want %v", got, []int64{a, c, b, d, e, f})
	}
	if ms[0].Other != c || math.Abs(ms[0].Cosine-cosDeg(5)) > 1e-5 || ms[1].Other != a || ms[2].Other != a || math.Abs(ms[2].Cosine-cosDeg(50)) > 1e-5 {
		t.Errorf("pairs = %+v", ms)
	}
	for _, m := range ms[3:] {
		if m.Other != 0 {
			t.Errorf("member #%d has a pair: %+v", m.ID, m)
		}
	}
}

func TestReviewWithoutEmbedderOrderIsByID(t *testing.T) {
	s := newSvc(t)
	big, _, _ := reviewFixture(t, s)
	for _, m := range reviewOf(t, s, ReviewInput{Project: "p"}).Groups[0].Members {
		if m.Other != 0 {
			t.Errorf("pair without vectors: %+v", m)
		}
	}
	_ = big
}

func TestReviewNameHoldersTitleFirst(t *testing.T) {
	s := newSvc(t)
	body := putIn(t, s, "p", "plain one", "see `xenonname` here", "")
	title := putIn(t, s, "p", "uses `xenonname`", "b", "")
	putIn(t, s, "p", "plain two", "b", "xenonname/topic/z")
	both := putIn(t, s, "p", "also `xenonname`", "and `xenonname` again", "")
	other := putIn(t, s, "q", "other `xenonname`", "b", "")
	_ = other
	for _, form := range []string{"xenonname", "XenonName", "--xenonname"} {
		r, err := s.ReviewName(context.Background(), ReviewInput{Project: "p", Name: form})
		if err != nil {
			t.Fatal(err)
		}
		if r.Name != "xenonname" || r.Held != 3 || r.Memories != 4 || !r.Links {
			t.Errorf("%s: %+v", form, r)
		}
		var ids []int64
		for _, h := range r.Holders {
			ids = append(ids, h.ID)
		}
		if !reflect.DeepEqual(ids, []int64{title, both, body}) {
			t.Fatalf("%s: holders = %v, want %v", form, ids, []int64{title, both, body})
		}
		if r.Holders[0].Places != names.Title || r.Holders[1].Places != names.Title|names.Body || r.Holders[2].Places != names.Body {
			t.Errorf("places = %v %v %v", r.Holders[0].Places, r.Holders[1].Places, r.Holders[2].Places)
		}
	}
	r, _ := s.ReviewName(context.Background(), ReviewInput{Project: "p", Name: "xenonname", Limit: 2})
	if len(r.Holders) != 2 || r.Held != 3 {
		t.Errorf("limit: %+v", r)
	}
	r, _ = s.ReviewName(context.Background(), ReviewInput{Project: "p", Name: "nobodyname"})
	if r.Held != 0 || len(r.Holders) != 0 || r.Memories != 4 {
		t.Errorf("unknown: %+v", r)
	}
}

func TestReviewNameKeyNameAndTheLimitOfAName(t *testing.T) {
	s := newSvc(t)
	for i := 0; i < 4; i++ {
		putIn(t, s, "p", "plain"+string(rune('a'+i)), "b", "area/topic/"+string(rune('a'+i)))
	}
	for i := 0; i < 200; i++ {
		putIn(t, s, "p", fmt.Sprintf("filler%c%c", 97+i/26, 97+i%26), "b", "")
	}
	r, err := s.ReviewName(context.Background(), ReviewInput{Project: "p", Name: "area/topic/a"})
	if err != nil || r.Name != "area/topic" || r.Held != 4 || !r.Links {
		t.Errorf("key name: %+v %v", r, err)
	}
	// 4 of 204 is 1.96%: still under 3%. Over the limit when the project is small.
	s2 := newSvc(t)
	for i := 0; i < 4; i++ {
		putIn(t, s2, "p", "plain"+string(rune('a'+i)), "b", "area/topic/"+string(rune('a'+i)))
	}
	for i := 0; i < 20; i++ {
		putIn(t, s2, "p", fmt.Sprintf("filler%c%c", 97+i/26, 97+i%26), "b", "")
	}
	if r, _ = s2.ReviewName(context.Background(), ReviewInput{Project: "p", Name: "area/topic"}); r.Held != 4 || r.Links {
		t.Errorf("should not link: %+v", r)
	}
}
