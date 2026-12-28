package render

import (
	"strings"
	"testing"

	"github.com/labdrian-ai/memorycard/internal/memory"
)

func repeatTopics() memory.RepeatsReport {
	return memory.RepeatsReport{Topics: []memory.RepeatTopic{
		{
			ID: 378, Project: "coopera", Days: 2, Shared: []string{"browser-check", "local", "dev"},
			Questions: []memory.RepeatQuestion{
				{ID: 378, Day: "2026-12-11", Text: "browser-check coopera\n sent call  local"},
				{ID: 380, Day: "2026-12-12", Text: "how to run browser-check"},
			},
			Returned: []memory.RepeatMemory{
				{ID: 23832, Type: "learning", Title: "Some title", Count: 3},
				{ID: 24504, Type: "learning", Title: "Another\ntitle", Count: 2},
			},
		},
		{
			ID: 402, Project: "coopera", Days: 2,
			Questions: []memory.RepeatQuestion{{ID: 402, Day: "2026-12-11", Text: "read a mock"}},
		},
	}}
}

func TestRepeatsOneProject(t *testing.T) {
	want := `project: coopera
question topics: 2

q378: 2 questions on 2 days; most share: browser-check, local, dev
  2026-12-11 browser-check coopera sent call local
  2026-12-12 how to run browser-check
  returned:
    #23832 learning, by 3: Some title
    #24504 learning, by 2: Another title

q402: 1 questions on 2 days
  2026-12-11 read a mock
  returned: none
fact topics: none
`
	if got := Repeats("coopera", repeatTopics(), 0); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestRepeatsEveryProjectAndLimit(t *testing.T) {
	want := `every project
question topics: 2 (largest 1 shown)

q378 [coopera]: 2 questions on 2 days; most share: browser-check, local, dev
  2026-12-11 browser-check coopera sent call local
  2026-12-12 how to run browser-check
  returned:
    #23832 learning, by 3: Some title
    #24504 learning, by 2: Another title
fact topics: none
`
	if got := Repeats("", repeatTopics(), 1); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestRepeatsNone(t *testing.T) {
	if got, want := Repeats("p", memory.RepeatsReport{}, 0), "project: p\nquestion topics: none\nfact topics: none\n"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func repeatFacts() memory.RepeatsReport {
	return memory.RepeatsReport{Facts: []memory.RepeatFact{
		{
			ID: 7, Project: "coopera", Times: 3, Days: 2,
			Memories: []memory.RepeatFactMemory{
				{ID: 7, Day: "2026-12-11", Title: "Run the\n check"},
				{ID: 9, Day: "2026-12-12", Title: "Run checks"},
			},
			Skipped: []memory.RepeatSkip{{Day: "2026-12-12", Text: "run\n  the check again"}},
		},
		{ID: 20, Project: "coopera", Times: 3, Days: 2, Memories: []memory.RepeatFactMemory{{ID: 20, Day: "2026-12-11", Title: "T"}}},
	}}
}

func TestRepeatsFactsOneProject(t *testing.T) {
	want := `project: coopera
question topics: none
fact topics: 2

f7: 3 times on 2 days
  #7 2026-12-11 Run the check
  #9 2026-12-12 Run checks
  skipped 2026-12-12 run the check again

f20: 3 times on 2 days
  #20 2026-12-11 T
`
	if got := Repeats("coopera", repeatFacts(), 0); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestRepeatsFactsEveryProjectAndLimit(t *testing.T) {
	r := repeatTopics()
	r.Facts = repeatFacts().Facts
	want := `every project
question topics: 2 (largest 1 shown)

q378 [coopera]: 2 questions on 2 days; most share: browser-check, local, dev
  2026-12-11 browser-check coopera sent call local
  2026-12-12 how to run browser-check
  returned:
    #23832 learning, by 3: Some title
    #24504 learning, by 2: Another title
fact topics: 2 (largest 1 shown)

f7 [coopera]: 3 times on 2 days
  #7 2026-12-11 Run the check
  #9 2026-12-12 Run checks
  skipped 2026-12-12 run the check again
`
	if got := Repeats("", r, 1); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestRepeatsSkipTextIsCut(t *testing.T) {
	long := strings.Repeat("é", 130)
	r := memory.RepeatsReport{Facts: []memory.RepeatFact{{ID: 1, Project: "p", Times: 3, Days: 2,
		Skipped: []memory.RepeatSkip{{Day: "2026-12-12", Text: long}}}}}
	if got := Repeats("p", r, 0); !strings.Contains(got, "  skipped 2026-12-12 "+strings.Repeat("é", 120)+"\n") {
		t.Errorf("got:\n%s", got)
	}
}

func TestRepeatsQuestionTextIsNotCut(t *testing.T) {
	long := strings.Repeat("word ", 60) + "end"
	r := memory.RepeatsReport{Topics: []memory.RepeatTopic{{ID: 1, Project: "p", Days: 2, Questions: []memory.RepeatQuestion{{ID: 1, Day: "2026-12-01", Text: long}}}}}
	if got := Repeats("p", r, 0); !strings.Contains(got, long+"\n") {
		t.Errorf("the question was cut:\n%s", got)
	}
}
