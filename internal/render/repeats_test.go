package render

import (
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
`
	if got := Repeats("", repeatTopics(), 1); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestRepeatsNone(t *testing.T) {
	if got, want := Repeats("p", memory.RepeatsReport{}, 0), "project: p\nquestion topics: none\n"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
