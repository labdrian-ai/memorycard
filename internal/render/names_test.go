package render

import (
	"testing"

	"github.com/labdrian-ai/memorycard/internal/memory"
)

func sampleNames() memory.NamesReport {
	rules := [7]memory.NamesRule{{Pairs: 3, Memories: 3, Median: 2}, {Pairs: 5, Memories: 5, Median: 2}, {Pairs: 1, Memories: 2}, {}, {}, {}, {Pairs: 1, Memories: 2}}
	return memory.NamesReport{
		Projects: 1, Memories: 6, SessionSummaries: 1,
		WithNameTitleBody: 4, WithNameTitle: 3, WithTopicKey: 2, WithNeither: 1,
		ByType: []memory.NamesType{{Type: "learning", Memories: 5, WithTitleName: 2}, {Type: "decision", Memories: 1, WithTitleName: 1}},
		Names:  4, SharedNames: 4, SharedMemories: 5,
		ByPlace:     memory.NamesPlaces{Title: 1, Body: 2, TopicKey: 1},
		ByKind:      []memory.NamesKind{{Kind: "word", Names: 3}, {Kind: "key", Names: 1}},
		Holding:     [5]int{0, 4, 0, 0, 0},
		MedianTitle: 1, MedianTitleBody: 1,
		Shares:  []memory.NamesShare{{Percent: 1, Rules: rules}, {Percent: 3, Rules: rules}, {Percent: 10, Rules: rules}},
		Decided: memory.NamesDecided{Pairs: 4, Memories: 4, Median: 2, Groups: 1, GroupMemories: 3, Largest: 3},
	}
}

const rulesText = `  a name in both titles: 3 pairs, 3 memories (50%), 2 to read each (median)
  1 name or more: 5 pairs, 5 memories (83%), 2 to read each (median)
  2 names or more: 1 pairs, 2 memories (33%), 0 to read each (median)
  3 names or more: 0 pairs, 0 memories (0%), 0 to read each (median)
  4 names or more: 0 pairs, 0 memories (0%), 0 to read each (median)
  6 names or more: 0 pairs, 0 memories (0%), 0 to read each (median)
  the topic key's name: 1 pairs, 2 memories (33%), 0 to read each (median)
`

const namesBody = `memories: 6 (1 session summaries left out)
with a name in the title or the body: 4 (67%)
with a name in the title: 3 (50%)
with a topic key: 2 (33%)
with neither a name nor a topic key: 1

by type, memories and those with a name in the title:
  learning: 5, 40%
  decision: 1, 100%

names: 4
held by 2 memories or more: 4, in 5 memories (83%)
by place: title 1, body 2, topic key 1
by kind: word 3, key 1
by memories holding it: 1: 0, 2-3: 4, 4-9: 0, 10-29: 0, 30+: 0
names per memory, median: title 1, title and body 1

candidate link rules: pairs of memories of one project that share names, leaving
out a name held by more than a share of its project's memories (and by more than 3)

share 1%
` + rulesText + "share 3%\n" + rulesText + "share 10%\n" + rulesText + `
decided link rule: a name in both titles, the topic key's name, or 3 names in the title or the body; a name links when at most 3% of its project's memories hold it and at most 40, or 3 or fewer
  pairs 4, linked memories 4, median 2
  groups 1, memories in them 3, largest 3
`

func TestNamesOneProject(t *testing.T) {
	if got, want := Names("p", sampleNames()), "project: p\n"+namesBody; got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestNamesEveryProject(t *testing.T) {
	r := sampleNames()
	r.Projects = 2
	if got, want := Names("", r), "every project: 2 projects\n"+namesBody; got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestNamesEmpty(t *testing.T) {
	r := memory.NamesReport{SessionSummaries: 3}
	if got, want := Names("p", r), "project: p\nmemories: 0 (3 session summaries left out)\n"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	if got, want := Names("", r), "every project: 0 projects\nmemories: 0 (3 session summaries left out)\n"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestPercentRoundsHalfUp(t *testing.T) {
	for _, c := range []struct{ a, b, want int }{{1, 2, 50}, {1, 8, 13}, {1, 3, 33}, {2, 3, 67}, {0, 0, 0}, {5, 0, 0}} {
		if got := percent(c.a, c.b); got != c.want {
			t.Errorf("percent(%d, %d) = %d, want %d", c.a, c.b, got, c.want)
		}
	}
}
