package memory

import (
	"context"
	"reflect"
	"sort"
	"testing"
)

func sortedWords(m map[string]bool) []string {
	out := []string{}
	for w := range m {
		out = append(out, w)
	}
	sort.Strings(out)
	return out
}

func TestRepeatWords(t *testing.T) {
	for in, want := range map[string][]string{
		"Padrón":                     {"padron"},
		"canvas":                     {"canva"},
		"seeds":                      {"seed"},
		"bus":                        {"bus"},
		"how to read a mock":         {"mock", "read"},
		"browser-check on apps/web":  {"apps", "browser-check", "web"},
		"que es el para con del":     {},
		"the of and with from what":  {},
		"Read read READ":             {"read"},
		"cómo se usa el padrón y la": {"padron", "usa"},
	} {
		if got := sortedWords(repeatWords(in)); !reflect.DeepEqual(got, want) {
			t.Errorf("repeatWords(%q) = %v, want %v", in, got, want)
		}
	}
}

func TestRepeatLinked(t *testing.T) {
	w := repeatWords
	for _, c := range []struct {
		a, b string
		want bool
	}{
		{"alpha beta gamma delta", "alpha beta kappa theta", true},
		{"alpha beta gamma delta kappa theta", "alpha beta zeta iota lambda omega", false},
		{"alpha zeta", "alpha beta gamma delta", false},
		{"alpha beta", "alpha beta gamma delta kappa", true},
		{"alpha beta", "alpha gamma", false},
	} {
		if got := repeatLinked(w(c.a), w(c.b)); got != c.want {
			t.Errorf("repeatLinked(%q, %q) = %v, want %v", c.a, c.b, got, c.want)
		}
	}
}

func repeatsOf(t *testing.T, s *Service, project string) RepeatsReport {
	t.Helper()
	r, err := s.Repeats(context.Background(), RepeatsInput{Project: project})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func ask(project, q string) Event { return Event{Tool: EventSearch, Project: project, Query: q} }

func TestRepeatsChainsJoinQuestionsNotLinkedDirectly(t *testing.T) {
	s := newSvc(t)
	at(s, 12, 1)
	logAll(t, s, ask("p", "alpha beta gamma delta"))
	at(s, 12, 2)
	logAll(t, s, ask("p", "gamma delta kappa theta"), ask("p", "kappa theta zeta iota"))
	r := repeatsOf(t, s, "p")
	if len(r.Topics) != 1 || len(r.Topics[0].Questions) != 3 || r.Topics[0].Days != 2 {
		t.Fatalf("chain A-B-C: %+v", r.Topics)
	}
}

func TestRepeatsMinimum(t *testing.T) {
	s := newSvc(t)
	at(s, 12, 1)
	logAll(t, s, ask("p", "alpha beta gamma"), ask("p", "alpha beta delta"), ask("p", "alpha beta kappa"))
	if r := repeatsOf(t, s, "p"); len(r.Topics) != 0 {
		t.Errorf("3 questions on one day: %+v", r.Topics)
	}
	s2 := newSvc(t)
	at(s2, 12, 1)
	logAll(t, s2, ask("p", "alpha beta gamma"))
	at(s2, 12, 2)
	logAll(t, s2, ask("p", "alpha beta delta"))
	if r := repeatsOf(t, s2, "p"); len(r.Topics) != 0 {
		t.Errorf("2 questions on 2 days: %+v", r.Topics)
	}
	at(s2, 12, 2)
	logAll(t, s2, ask("p", "alpha beta kappa"))
	if r := repeatsOf(t, s2, "p"); len(r.Topics) != 1 {
		t.Errorf("3 questions on 2 days: %+v", r.Topics)
	}
}

func TestRepeatsOneProjectAndNoProjectEvents(t *testing.T) {
	s := newSvc(t)
	at(s, 12, 1)
	logAll(t, s, ask("p", "alpha beta gamma"), ask("q", "alpha beta delta"))
	at(s, 12, 2)
	logAll(t, s, ask("q", "alpha beta kappa"), ask("", "alpha beta theta"))
	if r := repeatsOf(t, s, ""); len(r.Topics) != 0 {
		t.Errorf("spread over projects and one with no project: %+v", r.Topics)
	}
	at(s, 12, 2)
	logAll(t, s, ask("p", "alpha beta zeta"), ask("p", "alpha beta iota"))
	r := repeatsOf(t, s, "")
	if len(r.Topics) != 1 || r.Topics[0].Project != "p" || len(r.Topics[0].Questions) != 3 {
		t.Errorf("every project: %+v", r.Topics)
	}
	if r := repeatsOf(t, s, "q"); len(r.Topics) != 0 {
		t.Errorf("project q: %+v", r.Topics)
	}
}

func TestRepeatsOnlySearchAndContextWithQueryAreQuestions(t *testing.T) {
	s := newSvc(t)
	at(s, 12, 1)
	logAll(t, s,
		Event{Tool: EventGet, Project: "p", Query: "alpha beta gamma"},
		Event{Tool: EventAbout, Project: "p", Query: "alpha beta gamma"},
		Event{Tool: EventCapture, Project: "p", Query: "alpha beta gamma"},
		Event{Tool: EventContext, Project: "p", Query: ""},
		ask("p", "alpha beta gamma"))
	at(s, 12, 2)
	logAll(t, s,
		Event{Tool: EventGet, Project: "p", Query: "alpha beta delta"},
		Event{Tool: EventContext, Project: "p", Query: ""},
		ask("p", "alpha beta delta"))
	if r := repeatsOf(t, s, "p"); len(r.Topics) != 0 {
		t.Errorf("non-questions counted: %+v", r.Topics)
	}
	at(s, 12, 2)
	logAll(t, s, Event{Tool: EventContext, Project: "p", Query: "alpha beta kappa"})
	if r := repeatsOf(t, s, "p"); len(r.Topics) != 1 || len(r.Topics[0].Questions) != 3 {
		t.Errorf("context with a query is a question: %+v", r.Topics)
	}
}

func TestRepeatsReturnedMemories(t *testing.T) {
	s := newSvc(t)
	a := learn(t, s, "p", "A")
	b := learn(t, s, "p", "B")
	c := learn(t, s, "p", "C")
	gone := learn(t, s, "p", "Gone")
	digest := learn(t, s, "p", "Digest")
	if _, err := s.db.SQL().Exec(`update memories set status = 'archived' where id = ?`, gone); err != nil {
		t.Fatal(err)
	}
	at(s, 12, 1)
	logAll(t, s,
		Event{Tool: EventSearch, Project: "p", Query: "alpha beta gamma", IDs: []int64{c, b, gone, b}},
		Event{Tool: EventContext, Project: "p", Query: "alpha beta delta", IDs: []int64{digest, a, b}, Digest: 1})
	at(s, 12, 2)
	logAll(t, s, Event{Tool: EventSearch, Project: "p", Query: "alpha beta kappa", IDs: []int64{a, digest}})
	r := repeatsOf(t, s, "p")
	if len(r.Topics) != 1 {
		t.Fatalf("topics: %+v", r.Topics)
	}
	var got [][2]int64
	for _, m := range r.Topics[0].Returned {
		got = append(got, [2]int64{m.ID, int64(m.Count)})
	}
	// b: 3 questions (counted once in the first although listed twice); a: 2; digest: 1 (hit of the third only); c: 1.
	want := [][2]int64{{b, 2}, {a, 2}, {c, 1}, {digest, 1}}
	sort.Slice(want, func(i, j int) bool {
		if want[i][1] != want[j][1] {
			return want[i][1] > want[j][1]
		}
		return want[i][0] < want[j][0]
	})
	if !reflect.DeepEqual(got, want) {
		t.Errorf("returned = %v, want %v", got, want)
	}
	if m := r.Topics[0].Returned[0]; m.Title == "" || m.Type != "learning" {
		t.Errorf("memory fields: %+v", m)
	}
}

func TestRepeatsIDOrderAndSharedWords(t *testing.T) {
	s := newSvc(t)
	at(s, 12, 1)
	// First topic of 3 (events 1-3), second of 4 (events 4-7), on two days.
	logAll(t, s, ask("p", "alpha beta gamma"), ask("p", "alpha beta delta"))
	logAll(t, s, ask("p", "omega sigma lambda"))
	at(s, 12, 2)
	logAll(t, s, ask("p", "alpha beta kappa"))
	logAll(t, s, ask("p", "omega sigma theta"), ask("p", "omega sigma zeta"), ask("p", "omega sigma iota"))
	r := repeatsOf(t, s, "p")
	if len(r.Topics) != 2 {
		t.Fatalf("topics: %+v", r.Topics)
	}
	big, small := r.Topics[0], r.Topics[1]
	if len(big.Questions) != 4 || len(small.Questions) != 3 {
		t.Fatalf("order by size: %d, %d", len(big.Questions), len(small.Questions))
	}
	if small.ID != 1 || big.ID != 3 {
		t.Errorf("ids = %d, %d, want the oldest event: 3, 1", big.ID, small.ID)
	}
	if !reflect.DeepEqual(small.Shared, []string{"alpha", "beta"}) {
		t.Errorf("shared = %v", small.Shared)
	}
	if !reflect.DeepEqual(big.Shared, []string{"omega", "sigm"}) && !reflect.DeepEqual(big.Shared, []string{"omega", "sigma"}) {
		t.Errorf("shared = %v", big.Shared)
	}
	if small.Questions[0].Day != "2026-12-01" || small.Questions[2].Day != "2026-12-02" || small.Questions[0].Text != "alpha beta gamma" {
		t.Errorf("questions: %+v", small.Questions)
	}
}

func TestRepeatsSharedWordsAreThoseOfMoreThanHalf(t *testing.T) {
	s := newSvc(t)
	at(s, 12, 1)
	logAll(t, s, ask("p", "alpha beta gamma"), ask("p", "alpha beta delta"))
	at(s, 12, 2)
	logAll(t, s, ask("p", "alpha beta kappa"), ask("p", "alpha beta gamma"))
	r := repeatsOf(t, s, "p")
	// gamma is held by 2 of 4: not more than half.
	if len(r.Topics) != 1 || !reflect.DeepEqual(r.Topics[0].Shared, []string{"alpha", "beta"}) {
		t.Errorf("topics: %+v", r.Topics)
	}
}
