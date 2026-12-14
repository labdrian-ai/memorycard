package memory

import (
	"context"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/labdrian-ai/memorycard/internal/names"
)

func TestNamesBodyWindowIsTheEmbedWindow(t *testing.T) {
	if names.BodyRunes != EmbedBodyRunes {
		t.Errorf("names.BodyRunes = %d, EmbedBodyRunes = %d", names.BodyRunes, EmbedBodyRunes)
	}
}

func namesOf(t *testing.T, s *Service, project string) NamesReport {
	t.Helper()
	r, err := s.Names(context.Background(), NamesInput{Project: project})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func setStatus(t *testing.T, s *Service, id int64, status string) {
	t.Helper()
	if _, err := s.db.SQL().Exec(`update memories set status = ? where id = ?`, status, id); err != nil {
		t.Fatal(err)
	}
}

func ruleOf(pairs, memories, median int) NamesRule {
	return NamesRule{Pairs: pairs, Memories: memories, Median: median}
}

// namesFixture holds project p (six counted memories) and q (one), plus a
// session summary, an archived and a superseded memory of p that are left out.
func namesFixture(t *testing.T) *Service {
	s := newSvc(t)
	put := func(project, typ, title, body, key string) int64 {
		return save(t, s, SaveInput{Project: project, Type: typ, Title: title, Body: body, TopicKey: key}).ID
	}
	put("p", "learning", "t `alpha`", "`beta`", "")                               // 1
	put("p", "learning", "u `alpha`", "`beta` `gamma`", "area/one/a")             // 2
	put("p", "learning", "plain title", "plain body", "")                         // 3
	put("p", "learning", "plain two", "nothing", "area/one/b")                    // 4
	put("p", "learning", "v", "`gamma` "+strings.Repeat("x", 1500)+" `late`", "") // 5
	put("p", "decision", "d `alpha`", "b", "")                                    // 6
	put("p", "session_summary", "s `alpha`", "b", "")                             // 7
	setStatus(t, s, put("p", "learning", "a `alpha`", "b", ""), "archived")       // 8
	setStatus(t, s, put("p", "learning", "x `alpha`", "b", ""), "superseded")     // 9
	put("q", "learning", "q `alpha`", "`zeta`", "")                               // 10
	return s
}

func TestNamesOfOneProject(t *testing.T) {
	r := namesOf(t, namesFixture(t), "p")
	want := NamesReport{
		Projects: 1, Memories: 6, SessionSummaries: 1,
		WithNameTitleBody: 4, WithNameTitle: 3, WithTopicKey: 2, WithNeither: 1,
		ByType:      []NamesType{{Type: "learning", Memories: 5, WithTitleName: 2}, {Type: "decision", Memories: 1, WithTitleName: 1}},
		Names:       4,
		SharedNames: 4, SharedMemories: 5,
		ByPlace:         NamesPlaces{Title: 1, Body: 2, TopicKey: 1},
		ByKind:          []NamesKind{{Kind: "word", Names: 3}, {Kind: "key", Names: 1}},
		Holding:         [5]int{0, 4, 0, 0, 0},
		MedianTitle:     1,
		MedianTitleBody: 1,
		Decided:         NamesDecided{Pairs: 4, Memories: 4, Median: 2, Groups: 1, GroupMemories: 3, Largest: 3},
	}
	// The topic key's name (memories 2 and 4) is the rule of its own and is not one of the shared names of the rules 1 to 5 (topic-index-11).
	rules := [7]NamesRule{ruleOf(3, 3, 2), ruleOf(4, 4, 2), ruleOf(1, 2, 0), ruleOf(0, 0, 0), ruleOf(0, 0, 0), ruleOf(0, 0, 0), ruleOf(1, 2, 0)}
	for _, p := range []int{1, 3, 10} {
		want.Shares = append(want.Shares, NamesShare{Percent: p, Rules: rules})
	}
	if !reflect.DeepEqual(r, want) {
		t.Errorf("got  %+v\nwant %+v", r, want)
	}
}

func TestNamesOfEveryProjectKeepsProjectsApart(t *testing.T) {
	r := namesOf(t, namesFixture(t), "")
	// alpha of q is another name than alpha of p.
	if r.Projects != 2 || r.Memories != 7 || r.Names != 6 || r.SessionSummaries != 1 {
		t.Errorf("projects=%d memories=%d names=%d summaries=%d, want 2 7 6 1", r.Projects, r.Memories, r.Names, r.SessionSummaries)
	}
	if r.SharedNames != 4 || r.SharedMemories != 5 {
		t.Errorf("shared names %d in %d memories, want 4 in 5", r.SharedNames, r.SharedMemories)
	}
	if got := r.Shares[0].Rules[1]; got.Pairs != 4 || got.Memories != 4 {
		t.Errorf("1 name or more at 1%%: %+v, want 4 pairs in 4 memories", got)
	}
}

func TestNamesOfAnEmptyScope(t *testing.T) {
	r := namesOf(t, namesFixture(t), "nowhere")
	if !reflect.DeepEqual(r, NamesReport{}) {
		t.Errorf("got %+v, want the zero report", r)
	}
}

func TestNamesShareCapHidesCommonNames(t *testing.T) {
	s := newSvc(t)
	for i := 0; i < 50; i++ {
		title := fmt.Sprintf("m%d `unique%d`", i, i)
		switch {
		case i < 5:
			title += " `shared`"
		case i >= 10 && i < 14:
			title += " `quad`"
		case i >= 20 && i < 23:
			title += " `trio`"
		}
		save(t, s, SaveInput{Project: "big", Type: "learning", Title: title, Body: "b"})
	}
	r := namesOf(t, s, "big")
	// Held by 3 links at every share (the cap is at least 3); by 4 or 5 only
	// at 10% of 50 memories.
	want := map[int][3]int{1: {3, 3}, 3: {3, 3}, 10: {19, 12}}
	for _, sh := range r.Shares {
		w := want[sh.Percent]
		for _, i := range []int{0, 1} {
			if got := sh.Rules[i]; got != ruleOf(w[0], w[1], 0) {
				t.Errorf("share %d%%, rule %d: %+v, want %d pairs, %d memories, median 0", sh.Percent, i, got, w[0], w[1])
			}
		}
		if got := sh.Rules[2]; got != ruleOf(0, 0, 0) {
			t.Errorf("share %d%%, 2 names or more: %+v, want none", sh.Percent, got)
		}
	}
}
