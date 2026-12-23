package memory

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
)

// doc saves a document of three parts (30 paragraphs) and returns their ids.
func doc(t *testing.T, s *Service, title, key, tag string) []int64 {
	t.Helper()
	r := save(t, s, SaveInput{Project: "p", Title: title, Body: paragraphs(30, tag), TopicKey: key})
	if len(r.Parts) != 3 {
		t.Fatalf("saved %d parts, want 3", len(r.Parts))
	}
	return r.Parts
}

func wantAll(t *testing.T, s *Service, ids []int64, want string) {
	t.Helper()
	for _, id := range ids {
		wantStatus(t, s, id, want)
	}
}

func setArchived(t *testing.T, s *Service, id int64, yes bool) SaveResult {
	t.Helper()
	r, err := s.Update(context.Background(), id, UpdateInput{Archive: &yes})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func retitle(t *testing.T, s *Service, id int64, title string) {
	t.Helper()
	if _, err := s.Update(context.Background(), id, UpdateInput{Title: &title}); err != nil {
		t.Fatal(err)
	}
}

func warned(r SaveResult, text string) bool {
	return strings.Contains(strings.Join(r.Warnings, "\n"), text)
}

// Naming any part acts on the document, with a topic key or without one, also
// beside another document of the same title.
func TestAnyPartStandsForTheWholeDocument(t *testing.T) {
	for _, key := range []string{"", "doc"} {
		for i := range 3 {
			t.Run(fmt.Sprintf("key=%s/part %d", key, i+1), func(t *testing.T) {
				s := newSvc(t)
				ids := doc(t, s, "Design", key, "a")
				otherKey := ""
				if key != "" {
					otherKey = "other"
				}
				other := doc(t, s, "Design", otherKey, "b")

				r := setArchived(t, s, ids[i], true)
				if r.Action != ActionUpdated || r.WholeDone != "archived" || !slices.Equal(r.Whole, ids) || len(r.Warnings) != 0 {
					t.Errorf("archive: %+v, want all of %v", r, ids)
				}
				wantAll(t, s, ids, "archived")
				wantAll(t, s, other, "active")

				if r = setArchived(t, s, ids[i], true); r.Action != ActionUnchanged || r.Whole != nil {
					t.Errorf("archive again: %+v, want unchanged", r)
				}

				r = setArchived(t, s, ids[i], false)
				if r.Action != ActionUpdated || r.WholeDone != "restored" || !slices.Equal(r.Whole, ids) {
					t.Errorf("restore: %+v, want all of %v", r, ids)
				}
				wantAll(t, s, ids, "active")

				r = save(t, s, SaveInput{Project: "p", Title: "New design", Body: "short", Supersedes: ids[i]})
				if r.WholeDone != "superseded" || !slices.Equal(r.Whole, ids) || len(r.Warnings) != 0 {
					t.Errorf("supersede: %+v, want all of %v", r, ids)
				}
				wantAll(t, s, ids, "superseded")
				for _, id := range ids {
					if by := supersededBy(t, s, id); by != r.ID {
						t.Errorf("#%d superseded by #%d, want #%d", id, by, r.ID)
					}
				}
				wantAll(t, s, other, "active")
			})
		}
	}
}

func TestAWholeDocumentWithAMovedKeyAndAnEditedTitle(t *testing.T) {
	for i := range 3 {
		s := newSvc(t)
		ids := doc(t, s, "Design", "doc", "a")
		// The importer moves a part whose key another memory needs.
		if _, err := s.db.SQL().Exec(`update memories set topic_key = 'doc/part-2~2' where id = ?`, ids[1]); err != nil {
			t.Fatal(err)
		}
		mine := save(t, s, SaveInput{Project: "p", Title: "Mine", Body: "not a part", TopicKey: "doc/part-2"}).ID
		retitle(t, s, ids[0], "A better title")
		retitle(t, s, ids[2], "Another end")

		if r := setArchived(t, s, ids[i], true); !slices.Equal(r.Whole, ids) || len(r.Warnings) != 0 {
			t.Errorf("part %d: %+v, want all of %v", i+1, r, ids)
		}
		wantAll(t, s, ids, "archived")
		wantStatus(t, s, mine, "active")
		if r := setArchived(t, s, ids[i], false); !slices.Equal(r.Whole, ids) {
			t.Errorf("part %d: restore %+v, want all of %v", i+1, r, ids)
		}
	}
}

func TestAnUncertainDocumentChangesOnlyTheNamedPart(t *testing.T) {
	t.Run("a part is missing", func(t *testing.T) {
		s := newSvc(t)
		ids := doc(t, s, "Design", "doc", "a")
		if _, err := s.db.SQL().Exec(`update memories set topic_key = 'gone', title = 'gone' where id = ?`, ids[1]); err != nil {
			t.Fatal(err)
		}
		r := setArchived(t, s, ids[0], true)
		if r.Whole != nil || !warned(r, fmt.Sprintf("only #%d was archived: part 2 of 3 was not found", ids[0])) {
			t.Errorf("result %+v", r)
		}
		wantStatus(t, s, ids[0], "archived")
		wantStatus(t, s, ids[2], "active")
	})
	t.Run("two claim one part", func(t *testing.T) {
		s := newSvc(t)
		ids := doc(t, s, "Design", "doc", "a")
		twin := save(t, s, SaveInput{Project: "p", Title: "Design (part 2/3)", Body: "x", TopicKey: "doc/part-2~2"}).ID
		r := save(t, s, SaveInput{Project: "p", Title: "New", Body: "y", Supersedes: ids[0]})
		if r.Whole != nil || !warned(r, fmt.Sprintf("only #%d was superseded: #%d and #%d are both part 2", ids[0], ids[1], twin)) {
			t.Errorf("result %+v", r)
		}
		wantStatus(t, s, ids[0], "superseded")
		wantAll(t, s, []int64{ids[1], ids[2], twin}, "active")
	})
}

// The named part is superseded whatever its status; of the others only the
// active ones are.
func TestSupersedingADocumentPartlyRetired(t *testing.T) {
	s := newSvc(t)
	ids := doc(t, s, "Design", "doc", "a")
	if _, err := s.db.SQL().Exec(`update memories set status = 'archived' where id in (?, ?)`, ids[0], ids[1]); err != nil {
		t.Fatal(err)
	}
	r := save(t, s, SaveInput{Project: "p", Title: "New", Body: "y", Supersedes: ids[0]})
	if !slices.Equal(r.Whole, []int64{ids[0], ids[2]}) {
		t.Errorf("result %+v, want #%d and #%d", r, ids[0], ids[2])
	}
	wantStatus(t, s, ids[1], "archived")
}

// A document that became shorter left its later parts archived. They are not
// parts of it any more.
func TestRestoringADocumentThatShrank(t *testing.T) {
	for _, n := range []int{20, 0} { // two parts, and one memory
		s := newSvc(t)
		ids := doc(t, s, "Design", "doc", "a")
		text, left := "short now", ids[:1]
		if n > 0 {
			text, left = paragraphs(n, "a"), ids[:2]
		}
		save(t, s, SaveInput{Project: "p", Title: "Design", Body: text, TopicKey: "doc"})
		wantStatus(t, s, ids[2], "archived")

		if r := setArchived(t, s, ids[0], true); len(r.Warnings) != 0 {
			t.Errorf("n=%d: archive warned %v", n, r.Warnings)
		}
		wantAll(t, s, ids, "archived")
		if r := setArchived(t, s, ids[0], false); len(r.Warnings) != 0 {
			t.Errorf("n=%d: restore warned %v", n, r.Warnings)
		}
		wantAll(t, s, left, "active")
		wantAll(t, s, ids[len(left):], "archived")
	}
}

// A new version without a key shares the parts that did not change with the old
// one: they belong to both, so they stay.
func TestANewVersionKeepsTheOldPartsItReuses(t *testing.T) {
	s := newSvc(t)
	ids := doc(t, s, "Design", "", "a")
	text := strings.Replace(paragraphs(30, "a"), "paragraph 000", "paragraph new", 1)
	r := save(t, s, SaveInput{Project: "p", Title: "Design", Body: text, Supersedes: ids[0]})
	if r.ID == ids[0] || !slices.Equal(r.Parts[1:], ids[1:]) {
		t.Fatalf("result %+v, want a new part 1 beside %v", r, ids[1:])
	}
	wantStatus(t, s, ids[0], "superseded")
	wantAll(t, s, r.Parts, "active")

	_, err := s.Save(context.Background(), SaveInput{Project: "p", Title: "Design", Supersedes: ids[1],
		Body: strings.Replace(text, "paragraph new", "paragraph newer", 1)})
	if !errors.Is(err, ErrSupersedeTarget) {
		t.Errorf("superseding a part the save reuses: err = %v, want ErrSupersedeTarget", err)
	}
	wantAll(t, s, r.Parts, "active")
}

// A, then B, then A again, with any part of B named and A in parts or not.
func TestGoingBackWithDocumentsInParts(t *testing.T) {
	for i := range 3 {
		for _, n := range []int{0, 30} {
			s := newSvc(t)
			a := SaveInput{Project: "p", Title: "Plan A", Body: "do A"}
			if n > 0 {
				a.Body = paragraphs(n, "a")
			}
			first := save(t, s, a)
			b := save(t, s, SaveInput{Project: "p", Title: "Plan B", Body: paragraphs(30, "b"), Supersedes: first.ID})
			a.Supersedes = b.Parts[i]
			back := save(t, s, a)
			if back.Action != ActionCreated || !slices.Equal(back.Whole, b.Parts) {
				t.Errorf("n=%d part %d: %+v, want B superseded whole", n, i+1, back)
			}
			wantAll(t, s, b.Parts, "superseded")
			wantStatus(t, s, back.ID, "active")
			wantAll(t, s, back.Parts, "active")
		}
	}
}
