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
		// 2 shared of 5 is exactly 0.4 of the shorter one, whichever way round; 2 of 6 is under it.
		{"alpha beta gamma delta kappa", "alpha beta zeta iota lambda omega", true},
		{"alpha beta zeta iota lambda omega", "alpha beta gamma delta kappa", true},
		{"alpha beta gamma delta kappa theta", "alpha beta zeta iota lambda omega sigma", false},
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

// An event with no project searched every project and is of none: however many
// there are, they form no topic, also when every project is asked for.
func TestRepeatsQuestionsOfNoProjectFormNoTopic(t *testing.T) {
	s := newSvc(t)
	at(s, 12, 1)
	logAll(t, s, ask("", "alpha beta gamma"), ask("", "alpha beta delta"))
	at(s, 12, 2)
	logAll(t, s, ask("", "alpha beta kappa"))
	for _, project := range []string{"", "p"} {
		if r := repeatsOf(t, s, project); len(r.Topics) != 0 {
			t.Errorf("project %q: %+v", project, r.Topics)
		}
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

func TestRepeatFactLinked(t *testing.T) {
	w := repeatWords
	for _, c := range []struct {
		a, b string
		want bool
	}{
		{"alpha beta gamma delta", "alpha beta gamma kappa", true},                           // 3 shared, 0.75
		{"alpha beta delta", "alpha beta kappa", false},                                      // 2 shared: under 3
		{"alpha beta gamma", "alpha beta gamma", true},                                       // 3 of 3
		{"alpha beta gamma kappa theta zeta", "alpha beta gamma s1 s2 s3 s4 s5", true},       // 3 of 6: at 0.5
		{"alpha beta gamma kappa theta zeta iota", "alpha beta gamma s1 s2 s3 s4 s5", false}, // 3 of 7: under
	} {
		if got := repeatFactLinked(w(c.a), w(c.b)); got != c.want {
			t.Errorf("repeatFactLinked(%q, %q) = %v, want %v", c.a, c.b, got, c.want)
		}
	}
}

func factsOf(t *testing.T, s *Service, project string) []RepeatFact {
	t.Helper()
	return repeatsOf(t, s, project).Facts
}

func skipped(project, text string, id int64) Event {
	return Event{Tool: EventCapture, Project: project, Query: text, IDs: []int64{id}}
}

func TestRepeatsFactsCliqueNotChain(t *testing.T) {
	s := newSvc(t)
	at(s, 12, 1)
	learn(t, s, "p", "alpha beta gamma delta")
	at(s, 12, 2)
	learn(t, s, "p", "alpha beta gamma kappa")
	learn(t, s, "p", "beta gamma kappa theta") // links B, not A
	if f := factsOf(t, s, "p"); len(f) != 0 {
		t.Errorf("chain A-B, B-C without A-C: %+v", f)
	}
	at(s, 12, 3)
	learn(t, s, "p", "alpha beta gamma kappa theta") // links A, B and C
	f := factsOf(t, s, "p")
	// A is linked to B and D but not to C, so it stays out of {B, C, D}.
	if len(f) != 1 || len(f[0].Memories) != 3 || f[0].ID != 2 || f[0].Times != 3 || f[0].Days != 2 {
		t.Fatalf("clique of 3 on 2 days: %+v", f)
	}
}

func TestRepeatsFactsMinimumAndDays(t *testing.T) {
	s := newSvc(t)
	at(s, 12, 1)
	learn(t, s, "p", "alpha beta gamma one")
	learn(t, s, "p", "alpha beta gamma two")
	learn(t, s, "p", "alpha beta gamma three")
	if f := factsOf(t, s, "p"); len(f) != 0 {
		t.Errorf("3 on one day: %+v", f)
	}
	s2 := newSvc(t)
	at(s2, 12, 1)
	learn(t, s2, "p", "alpha beta gamma one")
	at(s2, 12, 2)
	learn(t, s2, "p", "alpha beta gamma two")
	if f := factsOf(t, s2, "p"); len(f) != 0 {
		t.Errorf("2 on 2 days: %+v", f)
	}
	learn(t, s2, "p", "alpha beta gamma three")
	f := factsOf(t, s2, "p")
	if len(f) != 1 || f[0].ID != 1 || f[0].Project != "p" || f[0].Times != 3 || f[0].Days != 2 {
		t.Fatalf("3 on 2 days: %+v", f)
	}
	if m := f[0].Memories; m[0].ID != 1 || m[0].Day != "2026-12-01" || m[0].Title != "alpha beta gamma one" || m[2].ID != 3 {
		t.Errorf("memories: %+v", m)
	}
}

func TestRepeatsFactsOneProjectAndOnlyActiveLearnings(t *testing.T) {
	s := newSvc(t)
	at(s, 12, 1)
	learn(t, s, "p", "alpha beta gamma one")
	learn(t, s, "q", "alpha beta gamma two")
	save(t, s, SaveInput{Project: "p", Type: "decision", Title: "alpha beta gamma three", Body: "b"})
	at(s, 12, 2)
	gone := learn(t, s, "p", "alpha beta gamma four")
	learn(t, s, "q", "alpha beta gamma five")
	if _, err := s.db.SQL().Exec(`update memories set status = 'archived' where id = ?`, gone); err != nil {
		t.Fatal(err)
	}
	if f := factsOf(t, s, ""); len(f) != 0 {
		t.Errorf("spread over projects, types and status: %+v", f)
	}
	at(s, 12, 2)
	learn(t, s, "q", "alpha beta gamma six")
	f := factsOf(t, s, "")
	if len(f) != 1 || f[0].Project != "q" || f[0].Times != 3 {
		t.Fatalf("every project: %+v", f)
	}
	if f := factsOf(t, s, "p"); len(f) != 0 {
		t.Errorf("project p: %+v", f)
	}
}

func TestRepeatsFactsSkippedLearningsCountForTheirMemory(t *testing.T) {
	s := newSvc(t)
	at(s, 12, 1)
	m := learn(t, s, "p", "alpha beta gamma one")
	dec := save(t, s, SaveInput{Project: "p", Type: "decision", Title: "alpha beta gamma dec", Body: "b"}).ID
	other := learn(t, s, "q", "alpha beta gamma other")
	at(s, 12, 2)
	logAll(t, s, skipped("p", "same thing\n again", m))
	if f := factsOf(t, s, "p"); len(f) != 0 {
		t.Errorf("1 skip: %+v", f)
	}
	// Not an active learning of the event's project: they count for nothing.
	logAll(t, s, skipped("p", "x", dec), skipped("p", "x", other), skipped("p", "x", 9999), skipped("q", "x", m))
	if f := factsOf(t, s, ""); len(f) != 0 {
		t.Errorf("skips of no memory: %+v", f)
	}
	at(s, 12, 3)
	logAll(t, s, Event{Tool: EventCapture, Project: "p", Query: "third"}, skipped("p", "once more", m))
	f := factsOf(t, s, "p")
	if len(f) != 1 || f[0].ID != m || f[0].Times != 3 || f[0].Days != 3 || len(f[0].Memories) != 1 {
		t.Fatalf("one memory and 2 skips: %+v", f)
	}
	if k := f[0].Skipped; len(k) != 2 || k[0].Day != "2026-12-02" || k[0].Text != "same thing\n again" || k[1].Day != "2026-12-03" {
		t.Errorf("skipped: %+v", k)
	}
	if _, err := s.db.SQL().Exec(`update memories set status = 'archived' where id = ?`, m); err != nil {
		t.Fatal(err)
	}
	if f := factsOf(t, s, "p"); len(f) != 0 {
		t.Errorf("archived memory: %+v", f)
	}
}

func TestRepeatsFactsDoNotLinkThroughSkips(t *testing.T) {
	s := newSvc(t)
	at(s, 12, 1)
	a := learn(t, s, "p", "alpha beta gamma one")
	b := learn(t, s, "p", "kappa theta zeta iota")
	at(s, 12, 2)
	logAll(t, s, skipped("p", "x", a), skipped("p", "x", b))
	if f := factsOf(t, s, "p"); len(f) != 0 {
		t.Errorf("skips created links: %+v", f)
	}
}

func TestRepeatsFactsOrder(t *testing.T) {
	s := newSvc(t)
	at(s, 12, 1)
	learn(t, s, "p", "alpha beta gamma one")
	learn(t, s, "p", "omega sigma lambda one")
	at(s, 12, 2)
	learn(t, s, "p", "alpha beta gamma two")
	learn(t, s, "p", "omega sigma lambda two")
	learn(t, s, "p", "omega sigma lambda three")
	learn(t, s, "p", "alpha beta gamma three")
	f := factsOf(t, s, "p")
	if len(f) != 2 || f[0].ID != 1 || f[1].ID != 2 || f[0].Times != 3 || f[1].Times != 3 {
		t.Fatalf("ties by id: %+v", f)
	}
	learn(t, s, "p", "omega sigma lambda four")
	f = factsOf(t, s, "p")
	if len(f) != 2 || f[0].ID != 2 || f[0].Times != 4 {
		t.Fatalf("most times first: %+v", f)
	}
}

// repeats prints what it reads from the log, so a credential pasted into a
// search is redacted there, and is not one of the shared words either.
func TestRepeatsRedactsCredentials(t *testing.T) {
	const token = "glpat-AbCdEfGhIjKlMnOpQrSt"
	s := newSvc(t)
	at(s, 12, 1)
	m := learn(t, s, "p", "alpha beta gamma one")
	logAll(t, s, ask("p", "deploy runner "+token), ask("p", "deploy runner fails "+token))
	at(s, 12, 2)
	logAll(t, s, ask("p", "deploy runner again "+token), skipped("p", "the runner uses "+token, m), skipped("p", "plain text", m))
	r := repeatsOf(t, s, "p")
	if len(r.Topics) != 1 || len(r.Facts) != 1 {
		t.Fatalf("topics %+v, facts %+v", r.Topics, r.Facts)
	}
	if got := r.Topics[0].Questions[0].Text; got != "deploy runner [REDACTED]" {
		t.Errorf("question: %q", got)
	}
	if got := r.Topics[0].Shared; !reflect.DeepEqual(got, []string{"deploy", "runner"}) {
		t.Errorf("shared words: %v", got)
	}
	if k := r.Facts[0].Skipped; len(k) != 2 || k[0].Text != "the runner uses [REDACTED]" || k[1].Text != "plain text" {
		t.Errorf("skipped: %+v", k)
	}
}

// The redaction hides ordinary words too when in doubt, so the topics are those
// of the text as it was asked; only what is printed is redacted.
func TestRepeatsRedactionKeepsTheTopics(t *testing.T) {
	s := newSvc(t)
	at(s, 12, 1)
	logAll(t, s, ask("p", "password: rotate deploy runner"), ask("p", "password: rotate deploy runner now"))
	at(s, 12, 2)
	logAll(t, s, ask("p", "password: rotate deploy runner again"))
	r := repeatsOf(t, s, "p")
	if len(r.Topics) != 1 || len(r.Topics[0].Questions) != 3 {
		t.Fatalf("topics: %+v", r.Topics)
	}
	if got := r.Topics[0].Questions[0].Text; got != "password: [REDACTED]" {
		t.Errorf("question: %q", got)
	}
	if got := r.Topics[0].Shared; !reflect.DeepEqual(got, []string{"password"}) {
		t.Errorf("shared words: %v", got)
	}
	var stored string
	if err := s.db.SQL().QueryRow(`select query from events order by id limit 1`).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if stored != "password: rotate deploy runner" {
		t.Errorf("the log changed: %q", stored)
	}
}

// A word is shared when more than half of the questions show it: one that is
// redacted in most is not named, though another question holds it in sight.
func TestRepeatsSharedWordsCountOnlyWhereTheyShow(t *testing.T) {
	s := newSvc(t)
	at(s, 12, 1)
	logAll(t, s, ask("p", "deploy runner token: hunter2"), ask("p", "deploy runner fails token: hunter2"))
	at(s, 12, 2)
	logAll(t, s, ask("p", "deploy runner hunter2"))
	r := repeatsOf(t, s, "p")
	if len(r.Topics) != 1 {
		t.Fatalf("topics: %+v", r.Topics)
	}
	if got := r.Topics[0].Shared; !reflect.DeepEqual(got, []string{"deploy", "runner", "token"}) {
		t.Errorf("shared words: %v", got)
	}
}
