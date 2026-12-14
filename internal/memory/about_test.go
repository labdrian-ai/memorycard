package memory

import (
	"context"
	"fmt"
	"reflect"
	"strings"
	"testing"
)

func aboutOf(t *testing.T, s *Service, project, text string) AboutResult {
	t.Helper()
	r, err := s.About(context.Background(), AboutInput{Project: project, Text: text})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func aboutIDs(r AboutResult) []int64 {
	ids := []int64{}
	for _, m := range r.Memories {
		ids = append(ids, m.ID)
	}
	return ids
}

func TestAboutFindsTitleNamesNotBodyNames(t *testing.T) {
	s := newSvc(t)
	a := save(t, s, SaveInput{Project: "p", Type: "learning", Title: "fix `ws-total-2` rounding", Body: "b"}).ID
	save(t, s, SaveInput{Project: "p", Type: "learning", Title: "plain title", Body: "see `ws-total-2` here"})
	r := aboutOf(t, s, "p", "why does ws-total-2 round?")
	if got := aboutIDs(r); !reflect.DeepEqual(got, []int64{a}) {
		t.Errorf("ids = %v, want [%d]", got, a)
	}
	if !reflect.DeepEqual(r.Names, []string{"ws-total-2"}) {
		t.Errorf("names = %v", r.Names)
	}
	if r.Memories[0].Type != "learning" || r.Memories[0].Title != "fix `ws-total-2` rounding" {
		t.Errorf("memory = %+v", r.Memories[0])
	}
}

func TestAboutOrdersByDistinctNamesThenNewest(t *testing.T) {
	s := newSvc(t)
	one := save(t, s, SaveInput{Project: "p", Type: "learning", Title: "`alpha-one` old", Body: "b"}).ID
	two := save(t, s, SaveInput{Project: "p", Type: "learning", Title: "`alpha-one` `beta-two` mid", Body: "b"}).ID
	three := save(t, s, SaveInput{Project: "p", Type: "learning", Title: "`beta-two` new", Body: "b"}).ID
	r := aboutOf(t, s, "p", "`alpha-one` and `beta-two`")
	if got := aboutIDs(r); !reflect.DeepEqual(got, []int64{two, three, one}) {
		t.Errorf("ids = %v, want %v", got, []int64{two, three, one})
	}
	if !reflect.DeepEqual(r.Names, []string{"alpha-one", "beta-two"}) {
		t.Errorf("names = %v", r.Names)
	}
}

func TestAboutCapsAtAboutLines(t *testing.T) {
	s := newSvc(t)
	for i := 0; i < AboutLines+3; i++ {
		save(t, s, SaveInput{Project: "p", Type: "learning", Title: fmt.Sprintf("`shared-name` n%d", i), Body: "b"})
	}
	r := aboutOf(t, s, "p", "`shared-name`")
	if len(r.Memories) != AboutLines || AboutLines != 10 {
		t.Fatalf("%d memories, AboutLines %d, want 10", len(r.Memories), AboutLines)
	}
	if r.Memories[0].ID != int64(AboutLines+3) {
		t.Errorf("first id %d, want the newest", r.Memories[0].ID)
	}
}

func TestAboutLeavesOutOtherProjectsOldAndSummaries(t *testing.T) {
	s := newSvc(t)
	ok := save(t, s, SaveInput{Project: "p", Type: "learning", Title: "`the-name` ok", Body: "b"}).ID
	other := save(t, s, SaveInput{Project: "q", Type: "learning", Title: "`the-name` other", Body: "b"}).ID
	arch := save(t, s, SaveInput{Project: "p", Type: "learning", Title: "`the-name` archived", Body: "b"}).ID
	sup := save(t, s, SaveInput{Project: "p", Type: "learning", Title: "`the-name` superseded", Body: "b"}).ID
	sum := save(t, s, SaveInput{Project: "p", Type: "session_summary", Title: "`the-name` summary", Body: "b"}).ID
	setStatus(t, s, arch, "archived")
	setStatus(t, s, sup, "superseded")
	if got := aboutIDs(aboutOf(t, s, "p", "`the-name`")); !reflect.DeepEqual(got, []int64{ok}) {
		t.Errorf("project p ids = %v, want [%d]", got, ok)
	}
	if got := aboutIDs(aboutOf(t, s, "", "`the-name`")); !reflect.DeepEqual(got, []int64{other, ok}) {
		t.Errorf("every project ids = %v, want [%d %d] (summary %d, archived %d, superseded %d left out)", got, other, ok, sum, arch, sup)
	}
}

func TestAboutPlainWordOfANameIsNotTheName(t *testing.T) {
	s := newSvc(t)
	save(t, s, SaveInput{Project: "p", Type: "learning", Title: "defer embed later", Body: "b"})
	r := aboutOf(t, s, "p", "the `defer-embed` flag")
	if len(r.Memories) != 0 || len(r.Names) != 0 {
		t.Errorf("got %+v, want nothing", r)
	}
}

func TestAboutWritesNothing(t *testing.T) {
	s := newSvc(t)
	save(t, s, SaveInput{Project: "p", Type: "learning", Title: "`the-name` ok", Body: "b"})
	aboutOf(t, s, "p", "`the-name`")
	if got := readEvents(t, s); len(got) != 0 {
		t.Errorf("%d events, want none: the entry point logs", len(got))
	}
	var uses int
	if err := s.db.SQL().QueryRow(`select sum(use_count) from memories`).Scan(&uses); err != nil || uses != 0 {
		t.Errorf("use_count %d, err %v", uses, err)
	}
}

// A text that names more than AboutMaxNames is read by its first AboutMaxNames
// names in alphabetical order, so a pasted log cannot make About run a query
// for each of thousands of names. The cap comes from 450 real briefs: 21 names
// at the median, 99 at p99 and 129 at most.
func TestAboutReadsAtMostAboutMaxNames(t *testing.T) {
	s := newSvc(t)
	first := save(t, s, SaveInput{Project: "p", Type: "learning", Title: "`wname-000` held", Body: "b"}).ID
	save(t, s, SaveInput{Project: "p", Type: "learning", Title: fmt.Sprintf("`wname-%03d` held", AboutMaxNames+4), Body: "b"})
	var text string
	for i := 0; i < AboutMaxNames+5; i++ {
		text += fmt.Sprintf("`wname-%03d` ", i)
	}
	r := aboutOf(t, s, "p", text)
	if got := aboutIDs(r); !reflect.DeepEqual(got, []int64{first}) {
		t.Errorf("ids = %v, want only [%d]: the name past the cap must not be looked up", got, first)
	}
}

// The text of a brief is not trusted: FTS5 syntax, quotes and shapes that are
// no name must neither fail the call nor reach the query as syntax.
func TestAboutSurvivesTextThatLooksLikeFTSSyntax(t *testing.T) {
	s := newSvc(t)
	a := save(t, s, SaveInput{Project: "p", Type: "learning", Title: "fix `real-name` here", Body: "b"}).ID
	for _, text := range []string{
		"`real-name` NEAR(a b) AND OR NOT *",
		`"real-name" title : "x" ^ {y z} (real-name)`,
		"`__` `\"` `-` `real-name` `\"\"`",
		"title: real-name OR body: real-name",
		"\xff\xfe `real-name`",
		"",
	} {
		r, err := s.About(context.Background(), AboutInput{Project: "p", Text: text})
		if err != nil {
			t.Errorf("text %q: %v", text, err)
			continue
		}
		if strings.Contains(text, "real-name") && !reflect.DeepEqual(aboutIDs(r), []int64{a}) {
			t.Errorf("text %q: ids = %v, want [%d]", text, aboutIDs(r), a)
		}
	}
}
