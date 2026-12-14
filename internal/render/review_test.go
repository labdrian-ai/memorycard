package render

import (
	"testing"

	"github.com/labdrian-ai/memorycard/internal/memory"
	"github.com/labdrian-ai/memorycard/internal/names"
)

func TestReviewText(t *testing.T) {
	m := func(id int64, title string) memory.ReviewMember {
		return memory.ReviewMember{ID: id, Type: "learning", Title: title, CreatedAt: "2026-11-02T10:00:00Z"}
	}
	paired := m(2, "two")
	paired.Cosine, paired.Other = 0.9126, 3
	r := memory.Review{
		Memories: 9, SessionSummaries: 2, TotalGroups: 3, GroupMemories: 7,
		Groups: []memory.ReviewGroup{
			{Project: "p", Names: []string{"area/x", "alpha"}, Members: []memory.ReviewMember{paired, m(1, "one"), m(3, "three")}},
			{Project: "q", Members: []memory.ReviewMember{m(4, "four"), m(5, "five")}},
		},
		NoName: []memory.ReviewMember{m(8, "plain")}, NoNameTotal: 4,
	}
	want := `every project
memories: 9 (2 session summaries left out)
groups: 3, memories in them 7 (largest 2 shown)

group of 3: area/x, alpha [p]
  #2 2026-11-02 learning: two (0.913 to #3)
  #1 2026-11-02 learning: one
  #3 2026-11-02 learning: three

group of 2 [q]
  #4 2026-11-02 learning: four
  #5 2026-11-02 learning: five

with no name: 4
  #8 2026-11-02 learning: plain
`
	if got := Review("", r); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
	if got := Review("p", memory.Review{}); got != "project: p\nmemories: 0 (0 session summaries left out)\n" {
		t.Errorf("empty: %q", got)
	}
}

func TestReviewNameText(t *testing.T) {
	h := func(id int64, p names.Place) memory.ReviewHolder {
		return memory.ReviewHolder{ReviewMember: memory.ReviewMember{ID: id, Type: "decision", Title: "t", CreatedAt: "2026-11-02T10:00:00Z"}, Places: p}
	}
	r := memory.ReviewNameResult{Name: "xenon", Held: 2, Memories: 50, Links: true,
		Holders: []memory.ReviewHolder{h(1, names.Title|names.Body|names.TopicKey), h(2, names.Body)}}
	want := "project: p\nname: xenon, held by 2 of 50 memories; it links\n" +
		"  #1 2026-11-02 decision: t [title, body, key]\n  #2 2026-11-02 decision: t [body]\n"
	if got := ReviewName("p", r); got != want {
		t.Errorf("got:\n%s", got)
	}
	r.Links = false
	if got := ReviewName("p", r)[:len("project: p\nname: xenon, held by 2 of 50 memories; it does not link (more than 3% of the project or more than 40)\n")]; got != "project: p\nname: xenon, held by 2 of 50 memories; it does not link (more than 3% of the project or more than 40)\n" {
		t.Errorf("no link: %q", got)
	}
	if got := ReviewName("p", memory.ReviewNameResult{Name: "x", Memories: 5}); got != "project: p\nname: x, held by 0 of 5 memories\n" {
		t.Errorf("unknown: %q", got)
	}
}
