package memory

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
)

func supersededBy(t *testing.T, s *Service, id int64) int64 {
	t.Helper()
	return int64(count(t, s, `select coalesce(superseded_by, 0) from memories where id = ?`, id))
}

func wantStatus(t *testing.T, s *Service, id int64, want string) {
	t.Helper()
	if status, _ := statusOf(t, s, id); status != want {
		t.Errorf("#%d is %s, want %s", id, status, want)
	}
}

// leavePart leaves one part of a document in a state of its own, as v0.10.0 and
// earlier did.
func leavePart(t *testing.T, s *Service, id int64, status string) {
	t.Helper()
	if _, err := s.db.SQL().Exec(`update memories set status = ?, superseded_by = null where id = ?`, status, id); err != nil {
		t.Fatal(err)
	}
}

// A, then B replaces A, then A replaces B.
func TestSaveGoesBackToASupersededMemory(t *testing.T) {
	for _, key := range []string{"", "plan"} {
		t.Run("key="+key, func(t *testing.T) {
			s := newSvc(t)
			a := SaveInput{Project: "p", Title: "Plan A", Body: "do A", TopicKey: key}
			a1 := save(t, s, a).ID
			b := save(t, s, SaveInput{Project: "p", Title: "Plan B", Body: "do B", TopicKey: key + "b", Supersedes: a1}).ID

			back := a
			back.Supersedes = b
			r := save(t, s, back)
			if r.Action != ActionCreated || r.ID == a1 || r.ID == b {
				t.Fatalf("got %+v, want a new memory", r)
			}
			wantStatus(t, s, r.ID, "active")
			wantStatus(t, s, a1, "superseded")
			wantStatus(t, s, b, "superseded")
			if by := supersededBy(t, s, b); by != r.ID {
				t.Errorf("B superseded by #%d, want #%d", by, r.ID)
			}
			if hits := search(t, s, SearchInput{Query: "plan", Project: "p"}).Hits; len(hits) != 1 || hits[0].ID != r.ID {
				t.Errorf("hits %+v, want only #%d", hits, r.ID)
			}

			// From now on A repeats the active copy, not the superseded one.
			again := save(t, s, SaveInput{Project: "p", Title: a.Title, Body: a.Body})
			if again.Action != ActionDuplicate || again.ID != r.ID || again.ReplacedBy != 0 {
				t.Errorf("repeating A: %+v, want duplicate of #%d", again, r.ID)
			}
		})
	}
}

func TestSaveGoesBackToASupersededSplitBody(t *testing.T) {
	for _, key := range []string{"", "doc"} {
		t.Run("key="+key, func(t *testing.T) {
			s := newSvc(t)
			a := SaveInput{Project: "p", Title: "Doc", Body: paragraphs(20, "a"), TopicKey: key}
			first := save(t, s, a)
			b := save(t, s, SaveInput{Project: "p", Title: "Short", Body: "b", Supersedes: first.ID}).ID

			rows := count(t, s, `select count(*) from memories`)
			dup := save(t, s, a)
			if dup.Action != ActionDuplicate || dup.ID != first.ID || dup.ReplacedBy != b {
				t.Errorf("without supersedes: %+v, want duplicate of #%d replaced by #%d", dup, first.ID, b)
			}
			if n := count(t, s, `select count(*) from memories`); n != rows {
				t.Errorf("a duplicate stored %d rows", n-rows)
			}

			back := a
			back.Supersedes = b
			r := save(t, s, back)
			if r.Action != ActionCreated || len(r.Parts) != 2 {
				t.Fatalf("got %+v, want 2 parts, the first one new", r)
			}
			for _, id := range r.Parts {
				wantStatus(t, s, id, "active")
			}
			if by := supersededBy(t, s, b); by != r.ID {
				t.Errorf("B superseded by #%d, want part 1 #%d", by, r.ID)
			}
			if n := count(t, s, `select count(*) from memories where status = 'active'`); n != 2 {
				t.Errorf("%d active memories, want the 2 parts", n)
			}
		})
	}
}

// Every part was superseded, not only the first.
func TestSaveGoesBackToASplitBodyWithEveryPartSuperseded(t *testing.T) {
	s := newSvc(t)
	a := SaveInput{Project: "p", Title: "Doc", Body: paragraphs(20, "a"), TopicKey: "doc"}
	first := save(t, s, a)
	b := save(t, s, SaveInput{Project: "p", Title: "B", Body: "b", Supersedes: first.Parts[0]}).ID
	save(t, s, SaveInput{Project: "p", Title: "B", Body: "b", Supersedes: first.Parts[1]})

	a.Supersedes = b
	r := save(t, s, a)
	got := parts(t, s, `status = 'active'`)
	if len(got) != 2 || got[0].id != r.Parts[0] || got[1].id != r.Parts[1] ||
		got[0].topic != "doc" || got[1].topic != "doc/part-2" {
		t.Errorf("active %d rows, result %+v; want both parts new, on their keys", len(got), r)
	}
}

// New text that shares a part with a superseded body is not a repeat of it: it
// must be stored whole, not without that part.
func TestSaveStoresANewSplitBodyWholeWhenAPartWasSuperseded(t *testing.T) {
	s := newSvc(t)
	first := save(t, s, SaveInput{Project: "p", Title: "Doc", Body: paragraphs(20, "a")})
	save(t, s, SaveInput{Project: "p", Title: "Short", Body: "b", Supersedes: first.ID})
	r := save(t, s, SaveInput{Project: "p", Title: "Doc", Body: paragraphs(20, "a") + " edited"})
	if r.Action != ActionCreated || r.ReplacedBy != 0 || len(r.Parts) != 2 {
		t.Fatalf("got %+v, want 2 parts created", r)
	}
	for _, id := range r.Parts {
		wantStatus(t, s, id, "active")
	}
}

// The other parts being archived does not turn a repeated body into new text.
func TestRepeatingASupersededSplitBodyLeavesItsArchivedPartsAlone(t *testing.T) {
	for _, key := range []string{"", "doc"} {
		t.Run("key="+key, func(t *testing.T) {
			s := newSvc(t)
			a := SaveInput{Project: "p", Title: "Doc", Body: paragraphs(20, "a"), TopicKey: key}
			first := save(t, s, a)
			b := save(t, s, SaveInput{Project: "p", Title: "Short", Body: "b", Supersedes: first.ID}).ID
			leavePart(t, s, first.Parts[1], "archived")
			r := save(t, s, a)
			if r.Action != ActionDuplicate || r.ReplacedBy != b || restoredWarning(r) {
				t.Errorf("got %+v, want duplicate replaced by #%d", r, b)
			}
			wantStatus(t, s, first.Parts[1], "archived")
			if n := count(t, s, `select count(*) from memories`); n != 3 {
				t.Errorf("%d rows, want 3", n)
			}
		})
	}
}

// A keyed document lost only its second part to a replacement. Repeating the
// document names that replacement; editing its first part is a new version, so
// the edit must be kept and the document stored whole.
func TestSaveOfAKeyedSplitBodyWhoseLaterPartWasSuperseded(t *testing.T) {
	s := newSvc(t)
	doc := SaveInput{Project: "p", Title: "Doc", Body: paragraphs(20, "a"), TopicKey: "doc"}
	first := save(t, s, doc)
	b := save(t, s, SaveInput{Project: "p", Title: "Short", Body: "b", Supersedes: first.Parts[1]}).ID
	leavePart(t, s, first.Parts[0], "active")

	r := save(t, s, doc)
	if r.Action != ActionDuplicate || r.ReplacedBy != b || len(r.Parts) != 2 {
		t.Errorf("repeated: %+v, want duplicate in 2 parts replaced by #%d", r, b)
	}

	doc.Body = "X" + doc.Body[1:] // same length: only part 1 changes
	r = save(t, s, doc)
	if r.Action != ActionUpdated || r.ReplacedBy != 0 || len(r.Parts) != 2 || r.Parts[0] != first.Parts[0] || r.Parts[1] == first.Parts[1] {
		t.Fatalf("edited: %+v, want #%d updated and part 2 new", r, first.Parts[0])
	}
	for _, id := range r.Parts {
		wantStatus(t, s, id, "active")
	}
	if n := count(t, s, `select count(*) from memories where id = ? and body like 'X%'`, r.ID); n != 1 {
		t.Error("the edit of part 1 was lost")
	}
}

// The memory to pass as supersedes is the one that holds now, at the end of the
// chain of replacements.
func TestRepeatingASupersededMemoryNamesWhatReplacedIt(t *testing.T) {
	for _, key := range []string{"", "k"} {
		s := newSvc(t)
		in := SaveInput{Project: "p", Title: "A", Body: "a", TopicKey: key}
		a := save(t, s, in).ID
		b := save(t, s, SaveInput{Project: "p", Title: "B", Body: "b", Supersedes: a}).ID
		if r := save(t, s, in); r.Action != ActionDuplicate || r.ID != a || r.ReplacedBy != b {
			t.Errorf("got %+v, want duplicate of #%d replaced by #%d", r, a, b)
		}
		c := save(t, s, SaveInput{Project: "p", Title: "C", Body: "c", Supersedes: b}).ID
		if r := save(t, s, in); r.Action != ActionDuplicate || r.ID != a || r.ReplacedBy != c {
			t.Errorf("got %+v, want duplicate of #%d replaced by #%d", r, a, c)
		}
	}
}

// Stores written before going back worked hold pairs that supersede each other.
func TestGoingBackMendsTwoMemoriesThatSupersedeEachOther(t *testing.T) {
	s := newSvc(t)
	a := save(t, s, SaveInput{Project: "p", Title: "A", Body: "a"}).ID
	b := save(t, s, SaveInput{Project: "p", Title: "B", Body: "b", Supersedes: a}).ID
	if _, err := s.db.SQL().Exec(`update memories set status = 'superseded', superseded_by = ? where id = ?`, a, b); err != nil {
		t.Fatal(err)
	}
	if r := save(t, s, SaveInput{Project: "p", Title: "A", Body: "a"}); r.Action != ActionDuplicate || r.ReplacedBy != b {
		t.Fatalf("got %+v, want duplicate replaced by #%d", r, b)
	}
	r := save(t, s, SaveInput{Project: "p", Title: "A", Body: "a", Supersedes: b})
	wantStatus(t, s, r.ID, "active")
}

// After going back, the archived copy is the last word on A, not the older
// superseded one: saving A again restores it, as with any archived memory.
func TestSavingAnArchivedMemoryItWentBackToRestoresIt(t *testing.T) {
	s := newSvc(t)
	a := save(t, s, SaveInput{Project: "p", Title: "A", Body: "a"}).ID
	b := save(t, s, SaveInput{Project: "p", Title: "B", Body: "b", Supersedes: a}).ID
	a2 := save(t, s, SaveInput{Project: "p", Title: "A", Body: "a", Supersedes: b}).ID
	archive(t, s, a2)
	r := save(t, s, SaveInput{Project: "p", Title: "A", Body: "a"})
	if r.ID != a2 || r.Action != ActionUpdated || !restoredWarning(r) {
		t.Errorf("got %+v, want #%d restored", r, a2)
	}
	wantStatus(t, s, a2, "active")
}

// Naming the superseded memory itself does not go back to it: what replaced it
// would stay active beside it. The error names the id to pass.
func TestSupersedingTheRepeatedMemoryItselfNamesItsReplacement(t *testing.T) {
	s := newSvc(t)
	a := save(t, s, SaveInput{Project: "p", Title: "A", Body: "a"}).ID
	b := save(t, s, SaveInput{Project: "p", Title: "B", Body: "b", Supersedes: a}).ID
	_, err := s.Save(context.Background(), SaveInput{Project: "p", Title: "A", Body: "a", Supersedes: a})
	if !errors.Is(err, ErrGoBackTarget) || !strings.Contains(err.Error(), fmt.Sprintf("supersedes=%d", b)) {
		t.Errorf("err = %v, want ErrGoBackTarget naming #%d", err, b)
	}
	if by := supersededBy(t, s, a); by != b {
		t.Errorf("A superseded by #%d, want still #%d", by, b)
	}
	if n := count(t, s, `select count(*) from memories`); n != 2 {
		t.Errorf("%d rows, want 2", n)
	}
}

// KeepExisting leaves an archived memory of the key as it is, so the save has
// no active memory to replace its target with.
func TestSaveKeepsItsTargetWhenItLandsOnAnArchivedMemory(t *testing.T) {
	s := newSvc(t)
	kept := save(t, s, SaveInput{Project: "p", Title: "K", Body: "old", TopicKey: "k"}).ID
	archive(t, s, kept)
	target := save(t, s, SaveInput{Project: "p", Title: "T", Body: "t"}).ID
	r := save(t, s, SaveInput{Project: "p", Title: "K", Body: "new", TopicKey: "k", KeepExisting: true, Supersedes: target})
	if r.ID != kept || r.Action != ActionUnchanged || len(r.Warnings) != 1 || !strings.Contains(r.Warnings[0], fmt.Sprintf("#%d", target)) {
		t.Errorf("got %+v, want unchanged #%d with a warning naming #%d", r, kept, target)
	}
	wantStatus(t, s, target, "active")
	wantStatus(t, s, kept, "archived")
}

// A memory often looks like the one it replaces: the near-duplicate gate must
// not drop it.
func TestGoingBackPassesTheNearDuplicateGate(t *testing.T) {
	s := withEmbedder(t, &fakeEmbedder{fn: same, model: "bge-m3"})
	a := save(t, s, SaveInput{Project: "p", Title: "A", Body: "a"}).ID
	b := save(t, s, SaveInput{Project: "p", Title: "B", Body: "b", Supersedes: a}).ID
	ins := []SaveInput{{Project: "p", Title: "A", Body: "a", Supersedes: b, DeferEmbed: true, SkipNearDuplicate: true}}
	if err := s.EmbedInputs(context.Background(), ins); err != nil {
		t.Fatal(err)
	}
	if r := save(t, s, ins[0]); r.Action != ActionCreated {
		t.Errorf("got %+v, want created", r)
	}
	wantStatus(t, s, b, "superseded")
}

func TestUpdateArchiveThatChangesNoRowIsUnchanged(t *testing.T) {
	s := newSvc(t)
	id := save(t, s, SaveInput{Project: "p", Title: "A", Body: "a"}).ID
	old := save(t, s, SaveInput{Project: "p", Title: "Old", Body: "o"}).ID
	save(t, s, SaveInput{Project: "p", Title: "New", Body: "n", Supersedes: old})
	for _, c := range []struct {
		id      int64
		archive bool
		want    string
	}{
		{id, false, ActionUnchanged}, // active already
		{id, true, ActionUpdated},
		{id, true, ActionUnchanged}, // archived already
		{id, false, ActionUpdated},
		{old, true, ActionUnchanged}, // superseded: neither
		{old, false, ActionUnchanged},
	} {
		r, err := s.Update(context.Background(), c.id, UpdateInput{Archive: ptr(c.archive)})
		if err != nil || r.Action != c.want {
			t.Errorf("#%d archive=%v: %q, %v; want %q", c.id, c.archive, r.Action, err, c.want)
		}
	}
	r, err := s.Update(context.Background(), old, UpdateInput{Archive: ptr(true), Pinned: ptr(true)})
	if err != nil || r.Action != ActionUpdated {
		t.Errorf("archive with a pin: %q, %v; want updated for the pin", r.Action, err)
	}
	wantStatus(t, s, old, "superseded")
}

// Naming a memory other than the one that holds now would leave that one
// active beside the content it replaced: the error names the id to pass.
func TestGoingBackNamesTheMemoryThatHoldsNow(t *testing.T) {
	s := newSvc(t)
	a := save(t, s, SaveInput{Project: "p", Title: "A", Body: "a"}).ID
	b := save(t, s, SaveInput{Project: "p", Title: "B", Body: "b", Supersedes: a}).ID
	c := save(t, s, SaveInput{Project: "p", Title: "C", Body: "c", Supersedes: b}).ID
	other := save(t, s, SaveInput{Project: "p", Title: "other", Body: "o"}).ID
	for _, target := range []int64{b, other} {
		_, err := s.Save(context.Background(), SaveInput{Project: "p", Title: "A", Body: "a", Supersedes: target})
		if !errors.Is(err, ErrGoBackTarget) || !strings.Contains(err.Error(), fmt.Sprintf("supersedes=%d", c)) {
			t.Errorf("supersedes=%d: err = %v, want ErrGoBackTarget naming #%d", target, err, c)
		}
	}
	if by := supersededBy(t, s, b); by != c {
		t.Errorf("B superseded by #%d, want still #%d", by, c)
	}
	wantStatus(t, s, other, "active")
	r := save(t, s, SaveInput{Project: "p", Title: "A", Body: "a", Supersedes: c})
	wantStatus(t, s, r.ID, "active")
	wantStatus(t, s, c, "superseded")
}

// With the end of the chain archived nothing is left to stay beside A, so any
// target will do; without a target the answer says the replacement is gone.
func TestGoingBackWhenTheReplacementIsArchived(t *testing.T) {
	s := newSvc(t)
	a := save(t, s, SaveInput{Project: "p", Title: "A", Body: "a"}).ID
	b := save(t, s, SaveInput{Project: "p", Title: "B", Body: "b", Supersedes: a}).ID
	if r := save(t, s, SaveInput{Project: "p", Title: "A", Body: "a"}); r.ReplacedBy != b || r.ReplacementGone {
		t.Errorf("B active: got %+v", r)
	}
	archive(t, s, b)
	if r := save(t, s, SaveInput{Project: "p", Title: "A", Body: "a"}); r.ReplacedBy != b || !r.ReplacementGone {
		t.Errorf("B archived: got %+v, want it reported as gone", r)
	}
	other := save(t, s, SaveInput{Project: "p", Title: "other", Body: "o"}).ID
	r := save(t, s, SaveInput{Project: "p", Title: "A", Body: "a", Supersedes: other})
	wantStatus(t, s, r.ID, "active")
}

// A new body that only shares a part with a superseded one is not going back.
func TestANewSplitBodyMaySupersedeAnything(t *testing.T) {
	s := newSvc(t)
	shared := strings.Repeat("a line of the shared first part\n", 2400)
	old := save(t, s, SaveInput{Project: "p", Title: "doc", Body: shared + strings.Repeat("old tail\n", 2000)})
	if len(old.Parts) < 2 {
		t.Fatalf("parts = %v, want a split body", old.Parts)
	}
	save(t, s, SaveInput{Project: "p", Title: "short", Body: "replaces it", Supersedes: old.Parts[0]})
	other := save(t, s, SaveInput{Project: "p", Title: "other", Body: "o"}).ID
	r := save(t, s, SaveInput{Project: "p", Title: "doc", Body: shared + strings.Repeat("new tail\n", 2000), Supersedes: other})
	wantStatus(t, s, r.ID, "active")
	wantStatus(t, s, other, "superseded")
}

// A save by the key of the memory that holds now rewrites it in place, so
// nothing stays beside the content and any target will do.
func TestGoingBackByTheKeyOfTheReplacementRewritesIt(t *testing.T) {
	s := newSvc(t)
	a := save(t, s, SaveInput{Project: "p", Title: "A", Body: "a"}).ID
	b := save(t, s, SaveInput{Project: "p", Title: "B", Body: "b", TopicKey: "k", Supersedes: a}).ID
	other := save(t, s, SaveInput{Project: "p", Title: "other", Body: "o"}).ID
	if r := save(t, s, SaveInput{Project: "p", Title: "A", Body: "a", TopicKey: "k", Supersedes: other}); r.ID != b {
		t.Errorf("got %+v, want #%d rewritten", r, b)
	}
	wantStatus(t, s, b, "active")
	wantStatus(t, s, other, "superseded")
}

// A body in parts goes back also when only one of its parts was superseded.
func TestGoingBackToASplitBodyNamesTheMemoryThatHoldsNow(t *testing.T) {
	s := newSvc(t)
	body := strings.Repeat("a line of a body stored in parts\n", 3000)
	old := save(t, s, SaveInput{Project: "p", Title: "doc", Body: body})
	b := save(t, s, SaveInput{Project: "p", Title: "B", Body: "b", Supersedes: old.Parts[0]}).ID
	other := save(t, s, SaveInput{Project: "p", Title: "other", Body: "o"}).ID
	n := count(t, s, `select count(*) from memories`)
	_, err := s.Save(context.Background(), SaveInput{Project: "p", Title: "doc", Body: body, Supersedes: other})
	if !errors.Is(err, ErrGoBackTarget) || !strings.Contains(err.Error(), fmt.Sprintf("supersedes=%d", b)) {
		t.Errorf("err = %v, want ErrGoBackTarget naming #%d", err, b)
	}
	wantStatus(t, s, other, "active")
	if got := count(t, s, `select count(*) from memories`); got != n {
		t.Errorf("%d rows, want still %d", got, n)
	}
	r := save(t, s, SaveInput{Project: "p", Title: "doc", Body: body, Supersedes: b})
	wantStatus(t, s, r.ID, "active")
}

// An archived copy under another key is not the copy a save lands on, so it
// does not hide what replaced the content.
func TestGoingBackIgnoresAnArchivedCopyOfAnotherKey(t *testing.T) {
	s := newSvc(t)
	archive(t, s, save(t, s, SaveInput{Project: "p", Title: "A", Body: "a", TopicKey: "x"}).ID)
	a := save(t, s, SaveInput{Project: "p", Title: "A", Body: "a"}).ID
	b := save(t, s, SaveInput{Project: "p", Title: "B", Body: "b", Supersedes: a}).ID
	other := save(t, s, SaveInput{Project: "p", Title: "other", Body: "o"}).ID
	_, err := s.Save(context.Background(), SaveInput{Project: "p", Title: "A", Body: "a", Supersedes: other})
	if !errors.Is(err, ErrGoBackTarget) || !strings.Contains(err.Error(), fmt.Sprintf("supersedes=%d", b)) {
		t.Errorf("err = %v, want ErrGoBackTarget naming #%d", err, b)
	}
}

// With no replacement recorded there is no id to pass, so naming the memory
// itself goes back to it.
func TestGoingBackWithNoReplacementRecorded(t *testing.T) {
	s := newSvc(t)
	a := save(t, s, SaveInput{Project: "p", Title: "A", Body: "a"}).ID
	if _, err := s.db.SQL().Exec(`update memories set status = 'superseded' where id = ?`, a); err != nil {
		t.Fatal(err)
	}
	r := save(t, s, SaveInput{Project: "p", Title: "A", Body: "a", Supersedes: a})
	wantStatus(t, s, r.ID, "active")
}

// What replaced the content may be the archived copy this save restores: it
// holds the content itself, so nothing else stays beside it.
func TestGoingBackToTheReplacementItRestores(t *testing.T) {
	s := newSvc(t)
	in := SaveInput{Project: "p", Title: "A", Body: "a"}
	a1 := save(t, s, in).ID
	archive(t, s, a1)
	keyed := in
	keyed.TopicKey = "x"
	a2 := save(t, s, keyed).ID
	no := false
	if _, err := s.Update(context.Background(), a1, UpdateInput{Archive: &no}); err != nil {
		t.Fatal(err)
	}
	in.Supersedes = a2
	save(t, s, in)
	archive(t, s, a1)
	other := save(t, s, SaveInput{Project: "p", Title: "other", Body: "o"}).ID
	in.Supersedes = other
	if r := save(t, s, in); r.ID != a1 {
		t.Errorf("got %+v, want #%d restored", r, a1)
	}
	wantStatus(t, s, a1, "active")
	wantStatus(t, s, other, "superseded")
}
