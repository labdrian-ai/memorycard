package cli

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
)

const learnings = "Done.\n\n## Key Learnings\n\n" +
	"1. The first learning is a standalone factual sentence about the store.\n" +
	"2. The second learning spans\n   two lines of text and is long enough to keep.\n" +
	"3. The third learning is also long enough to be saved as a memory.\n"

func memoriesCount(t *testing.T, db string) string {
	t.Helper()
	return statsLine(t, db, nil, "memories: ")
}

func statsLine(t *testing.T, db string, env map[string]string, prefix string) string {
	t.Helper()
	_, out, _ := runEnv(t, db, env, "", "stats")
	for _, l := range strings.Split(out, "\n") {
		if strings.HasPrefix(l, prefix) {
			return strings.TrimPrefix(l, prefix)
		}
	}
	t.Fatalf("no %q line in %q", prefix, out)
	return ""
}

// fakeOllama answers /api/embed with vec(text) for every input and records
// each request's inputs.
type fakeOllama struct {
	mu    sync.Mutex
	calls [][]string
	fail  bool
	vec   func(string) []float32
}

func (f *fakeOllama) start(t *testing.T) map[string]string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct{ Input []string }
		json.NewDecoder(r.Body).Decode(&req)
		f.mu.Lock()
		f.calls = append(f.calls, req.Input)
		fail := f.fail
		f.mu.Unlock()
		if fail {
			http.Error(w, "down", http.StatusInternalServerError)
			return
		}
		vecs := make([][]float32, len(req.Input))
		for i, in := range req.Input {
			vecs[i] = f.vec(in)
		}
		json.NewEncoder(w).Encode(map[string]any{"embeddings": vecs})
	}))
	t.Cleanup(srv.Close)
	return map[string]string{"MEMORYCARD_EMBED": "on", "MEMORYCARD_OLLAMA_URL": srv.URL}
}

func TestCaptureSavesOneMemoryPerItem(t *testing.T) {
	db := newDB(t)
	code, out, errOut := run(t, db, learnings, "capture")
	if code != 0 {
		t.Fatalf("code=%d err=%q", code, errOut)
	}
	if n := memoriesCount(t, db); n != "3" {
		t.Fatalf("memories = %s, want 3", n)
	}
	want := "created #1\ncreated #2\ncreated #3\ncaptured: 3 saved, 0 skipped\n"
	if out != want {
		t.Errorf("out = %q, want %q", out, want)
	}
	_, out, _ = run(t, db, "", "get", "2")
	for _, want := range []string{"learning", "second learning spans two lines"} {
		if !strings.Contains(out, want) {
			t.Errorf("get 2 missing %q: %q", want, out)
		}
	}
}

// topicOf returns the topic= field of `get id`'s header line, or "" when it has none.
func topicOf(t *testing.T, db, id string) string {
	t.Helper()
	_, out, _ := run(t, db, "", "get", id)
	header, _, _ := strings.Cut(out, "\n")
	for _, f := range strings.Fields(header) {
		if strings.HasPrefix(f, "topic=") {
			return strings.TrimPrefix(f, "topic=")
		}
	}
	return ""
}

// Every captured learning gets its own curated topic under learning/, derived from its content, so that
// promotion to the vault (which takes only pinned or curated-topic memories) can reach it, and no two
// learnings share a key (a shared key would overwrite one learning with the next).
func TestCaptureGivesEachLearningItsOwnLearningTopic(t *testing.T) {
	db := newDB(t)
	run(t, db, learnings, "capture")
	shared := "## Key Learnings\n\n" +
		"1. A learning that shares this long opening with the next one ends with the word alpha.\n" +
		"2. A learning that shares this long opening with the next one ends with the word beta.\n"
	run(t, db, shared, "capture")
	if n := memoriesCount(t, db); n != "5" {
		t.Fatalf("memories = %s, want 5", n)
	}
	seen := map[string]bool{}
	for _, id := range []string{"1", "2", "3", "4", "5"} {
		k := topicOf(t, db, id)
		if !strings.HasPrefix(k, "learning/") || len(k) <= len("learning/") {
			t.Fatalf("memory %s topic = %q, want learning/<key>", id, k)
		}
		if seen[k] {
			t.Fatalf("memory %s reuses topic %q", id, k)
		}
		seen[k] = true
	}
}

// The same learning captured again, reworded only in spacing or case, adds no memory and leaves the first
// one's topic as it was.
func TestCaptureLearningTopicIgnoresCaseAndSpacing(t *testing.T) {
	db := newDB(t)
	run(t, db, learnings, "capture")
	k := topicOf(t, db, "1")
	again := "## Key Learnings\n\n1. The FIRST learning   is a standalone factual sentence about the store.\n"
	code, out, errOut := run(t, db, again, "capture")
	if code != 0 {
		t.Fatalf("code=%d err=%q", code, errOut)
	}
	if n := memoriesCount(t, db); n != "3" {
		t.Errorf("memories = %s, want 3 (out %q)", n, out)
	}
	if got := topicOf(t, db, "1"); got != k {
		t.Errorf("topic after re-capture = %q, want %q", got, k)
	}
}

// A learning whose text an untopiced memory already holds (one captured before learnings had topics) stays a
// duplicate: capture adds no second copy.
func TestCaptureLearningAlreadySavedWithoutTopicIsADuplicate(t *testing.T) {
	db := newDB(t)
	item := "The first learning is a standalone factual sentence about the store."
	run(t, db, item, "save", "--type", "learning", "--title", "The first learning is a standalone factual sentence about the store", "--body", "-")
	code, out, errOut := run(t, db, "## Key Learnings\n\n1. "+item+"\n", "capture")
	if code != 0 {
		t.Fatalf("code=%d err=%q", code, errOut)
	}
	if n := memoriesCount(t, db); n != "1" {
		t.Errorf("memories = %s, want 1 (out %q)", n, out)
	}
}

// A learning edited after it was captured keeps the edit when its original text is captured again: capture
// never overwrites the memory under a learning's topic.
func TestCaptureNeverOverwritesAnEditedLearning(t *testing.T) {
	db := newDB(t)
	run(t, db, learnings, "capture")
	k := topicOf(t, db, "1")
	edited := "The first learning, corrected by hand: it names the store and the reason it holds."
	if code, _, errOut := run(t, db, edited, "save", "--type", "learning", "--title", "First learning, corrected", "--topic", k, "--body", "-"); code != 0 {
		t.Fatalf("edit: code=%d err=%q", code, errOut)
	}
	code, out, errOut := run(t, db, learnings, "capture")
	if code != 0 {
		t.Fatalf("code=%d err=%q", code, errOut)
	}
	if n := memoriesCount(t, db); n != "3" {
		t.Errorf("memories = %s, want 3 (out %q)", n, out)
	}
	if !strings.HasSuffix(out, "captured: 0 saved, 3 skipped (3 duplicate)\n") {
		t.Errorf("out = %q", out)
	}
	if _, got, _ := run(t, db, "", "get", "1"); !strings.Contains(got, "corrected by hand") {
		t.Errorf("get 1 lost the edit: %q", got)
	}
}

func TestCaptureSameInputTwiceAddsNothing(t *testing.T) {
	db := newDB(t)
	run(t, db, learnings, "capture")
	code, out, errOut := run(t, db, learnings, "capture")
	if code != 0 {
		t.Fatalf("code=%d err=%q", code, errOut)
	}
	if n := memoriesCount(t, db); n != "3" {
		t.Errorf("memories = %s, want 3", n)
	}
	if !strings.HasSuffix(out, "captured: 0 saved, 3 skipped (3 duplicate)\n") {
		t.Errorf("out = %q", out)
	}
}

func TestCaptureWithoutBlockOrItemsSavesNothing(t *testing.T) {
	db := newDB(t)
	for _, in := range []string{"", "just text\n1. not in a block\n", "just text\n- not in a block\n"} {
		code, out, errOut := run(t, db, in, "capture")
		if code != 0 || errOut != "" || out != "" {
			t.Errorf("input %q: code=%d out=%q err=%q", in, code, out, errOut)
		}
	}
	if n := memoriesCount(t, db); n != "0" {
		t.Errorf("memories = %s, want 0", n)
	}
}

// A block capture finds no item in is told apart from a report without one:
// otherwise learnings in a format it does not read are lost in silence.
func TestCaptureSaysWhenABlockYieldsNoItems(t *testing.T) {
	db := newDB(t)
	for _, in := range []string{"## Key Learnings\n\nnone today\n", "## Key Learnings:\n"} {
		code, out, errOut := run(t, db, in, "capture")
		if want := "capture: the Key Learnings block has no numbered or bulleted items\n"; code != 0 || out != "" || errOut != want {
			t.Errorf("input %q: code=%d out=%q err=%q, want 0, no output and %q", in, code, out, errOut, want)
		}
	}
}

func TestKeyLearningsBullets(t *testing.T) {
	const h = "## Key Learnings\n\n"
	for _, c := range []struct {
		name, in string
		want     []string
	}{
		{"each marker", h + "- one\n* two\n• three\n", []string{"one", "two", "three"}},
		{"continuation lines", h + "- one\n  goes on\n- two\n", []string{"one goes on", "two"}},
		{"blank line between", h + "- one\n\n- two\n", []string{"one", "two"}},
		{"nested bullet joins its item", h + "- one\n  - detail\n- two\n", []string{"one - detail", "two"}},
		{"nested bullet after a blank line opens nothing", h + "- one\n\n  - detail\n- two\n", []string{"one", "two"}},
		{"indented block", h + "  - one\n    - detail\n  - two\n- three\n", []string{"one - detail", "two", "three"}},
		{"bullet right under a numbered item joins it", h + "1. one\n- detail\n   - more\n2. two\n", []string{"one - detail - more", "two"}},
		{"bullet after a numbered item closed", h + "1. one\n\n- two\n", []string{"one", "two"}},
		{"bullets after a numbered item closed", h + "1. one\n\n- two\n- three\n", []string{"one", "two", "three"}},
		{"thematic break closes an item", h + "1. one\n\n* * *\nprose\n", []string{"one"}},
		{"thematic break right under an item", h + "- one\n- - -\nprose\n", []string{"one"}},
		{"thematic break before the first item", h + "* * *\n\n1. one\n- detail\n", []string{"one - detail"}},
		{"deeper break is detail of its item", h + "1. one\n   ---\n   more\n   * * *\n   end\n", []string{"one --- more * * * end"}},
		{"numbered item after a bullet", h + "- one\n1. two\n- three\n", []string{"one", "two", "three"}},
		{"marker without a space", h + "-one\n**two** is bold\n---\n", nil},
		{"each block has its own first item", h + "- one\n\n" + h + "1. two\n- detail\n", []string{"one", "two - detail"}},
		{"bullets before and after the block", "- no\n" + h + "- one\n## Next\n- no\n", []string{"one"}},
		{"carriage returns", "## Key Learnings\r\n- one\r\n- two\r\n", []string{"one", "two"}},
	} {
		if got := keyLearnings(c.in); !slices.Equal(got, c.want) {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}

// A private block over several lines is removed before the text is split into
// items: a bullet inside it would otherwise be an item without its tags, which
// Save cannot tell is private.
func TestCaptureKeepsAPrivateBlockOverSeveralLinesOut(t *testing.T) {
	const kept = "1. A learning that may be told, long enough to be saved as a memory.\n"
	for name, block := range map[string]string{
		"around bullets":  "\n<private>\n- zanzibar is a secret sentence, long enough to be saved as a memory.\n</private>\n",
		"between bullets": "\n- <private>zanzibar is a secret sentence, long enough to be saved as one.\n- zanzibar again, and long enough to be saved as a memory too.</private>\n",
		"around numbers":  "\n<private>\n2. zanzibar is a secret sentence, long enough to be saved as a memory.\n</private>\n",
	} {
		for _, form := range []string{"plain", "hook"} {
			db := newDB(t)
			in := "## Key Learnings\n\n" + kept + block
			var out, errOut string
			if form == "plain" {
				_, out, errOut = run(t, db, in, "capture")
			} else {
				_, out, errOut = captureFrom(t, db, nil, stopEvent(t, map[string]any{"last_assistant_message": in}))
			}
			_, found, _ := run(t, db, "", "search", "--project", "", "zanzibar")
			if n := memoriesCount(t, db); n != "1" || strings.Contains(out+errOut+found, "secret sentence") {
				t.Errorf("%s, %s: %s memories, out %q, err %q, search %q", name, form, n, out, errOut, found)
			}
		}
	}
}

func TestKeyLearningsHeadingMayEndWithAColon(t *testing.T) {
	for _, h := range []string{"## Key Learnings:", "### key learnings :  "} {
		if got := keyLearnings(h + "\n1. one\n"); !slices.Equal(got, []string{"one"}) {
			t.Errorf("%q: got %q, want one item", h, got)
		}
	}
	if got := keyLearnings("## Key Learnings: none\n1. one\n"); got != nil {
		t.Errorf("a heading that goes on after the colon opened a block: %q", got)
	}
}

// One item Save rejects does not take the ones after it with it.
func TestCaptureGoesOnAfterARejectedItem(t *testing.T) {
	db := newDB(t)
	in := "## Key Learnings\n" +
		"- The first learning is a standalone factual sentence about the store.\n" +
		"- <private>A learning that is wholly private leaves Save nothing to store.</private>\n" +
		"- The third learning is also long enough to be saved as a memory.\n"
	code, out, errOut := run(t, db, in, "capture")
	if code != 1 {
		t.Errorf("code = %d, want 1", code)
	}
	if want := "created #1\ncreated #2\ncaptured: 2 saved, 0 skipped, 1 failed\n"; out != want {
		t.Errorf("out = %q, want %q", out, want)
	}
	if want := "not saved: [REDACTED]: title and body must not be empty\n"; errOut != want {
		t.Errorf("err = %q, want %q", errOut, want)
	}
	if n := memoriesCount(t, db); n != "2" {
		t.Errorf("memories = %s, want 2", n)
	}
	// The hook form saves the same items and still exits 0.
	db = newDB(t)
	code, _, _ = captureFrom(t, db, nil, stopEvent(t, map[string]any{"last_assistant_message": in}))
	if n := savedRows(t, db); code != 0 || n != 2 {
		t.Errorf("--from: code=%d rows=%d, want 0 and 2", code, n)
	}
}

func TestCaptureStopsAtNextHeading(t *testing.T) {
	db := newDB(t)
	run(t, db, "## Key Learnings\n1. Only this one counts as a learning, and it is long enough to keep.\n\n## Next\n1. Not a learning at all, even though it is long enough.\n", "capture")
	if n := memoriesCount(t, db); n != "1" {
		t.Errorf("memories = %s, want 1", n)
	}
}

func TestCaptureDropsShortItemsAndProbeMarkers(t *testing.T) {
	db := newDB(t)
	in := "## Key Learnings\n" +
		"1. Too short to carry any context.\n" +
		"2. The hook wrote codexprobe1730 into the transcript to check that capture runs.\n" +
		"3. A marker like PROBE-42 in a long enough sentence is also a test artefact.\n" +
		"4. This one is a real learning with enough context to stand on its own later.\n"
	code, out, errOut := run(t, db, in, "capture")
	if code != 0 || errOut != "" {
		t.Fatalf("code=%d err=%q", code, errOut)
	}
	want := "skipped (too short): Too short to carry any context\n" +
		"skipped (probe marker): The hook wrote codexprobe1730 into the transcript to check that capture runs\n" +
		"skipped (probe marker): A marker like PROBE-42 in a long enough sentence is also a test artefact\n" +
		"created #1\n" +
		"captured: 1 saved, 3 skipped (1 too short, 2 probe marker)\n"
	if out != want {
		t.Errorf("out = %q\nwant %q", out, want)
	}
	if n := memoriesCount(t, db); n != "1" {
		t.Errorf("memories = %s, want 1", n)
	}
	_, got, _ := run(t, db, "", "get", "1")
	if !strings.Contains(got, "real learning with enough context") {
		t.Errorf("get 1 = %q", got)
	}
}

func TestCaptureTitleIsTheFirstSentence(t *testing.T) {
	db := newDB(t)
	long := "This first sentence keeps going well past the old eighty rune cut because it explains a whole idea at length. Then more."
	in := "## Key Learnings\n" +
		"1. Capture titles come from the first sentence. The rest stays only in the body of the memory.\n" +
		"2. " + long + "\n" +
		"3. A single sentence without a final stop that is long enough to be kept as is\n" +
		"4. . A leading stop leaves the first sentence empty, so the whole item is the title\n"
	if code, _, errOut := run(t, db, in, "capture"); code != 0 {
		t.Fatalf("code=%d err=%q", code, errOut)
	}
	for id, title := range map[string]string{
		"1": "Capture titles come from the first sentence",
		"2": "This first sentence keeps going well past the old eighty rune cut because it explains a whole idea...",
		"3": "A single sentence without a final stop that is long enough to be kept as is",
		"4": ". A leading stop leaves the first sentence empty, so the whole item is the title",
	} {
		_, out, _ := run(t, db, "", "get", id)
		lines := strings.Split(out, "\n")
		if len(lines) < 4 || lines[3] != title {
			t.Errorf("get %s title line = %q, want %q (out %q)", id, lines[min(3, len(lines)-1)], title, out)
		}
	}
	_, out, _ := run(t, db, "", "get", "1")
	if !strings.Contains(out, "The rest stays only in the body") {
		t.Errorf("body lost: %q", out)
	}
}

// A <private> block that the title's cut would split keeps none of its text
// in the title, nor in what capture prints.
func TestCaptureTitleKeepsNoPartOfAPrivateBlock(t *testing.T) {
	db := newDB(t)
	pad := strings.Repeat("word ", 18)
	in := "## Key Learnings\n" +
		"1. The deploy key is <private>hunter2 first. Then swordfish</private> and it rotates every week.\n" +
		"2. " + strings.Repeat("word ", 15) + "<private>hunter3 runs past the cut of the title " + pad + "swordfish2</private> and more.\n"
	code, out, errOut := run(t, db, in, "capture")
	if code != 0 {
		t.Fatalf("code=%d err=%q", code, errOut)
	}
	for _, secret := range []string{"hunter2", "hunter3", "swordfish", "<private>"} {
		if strings.Contains(out, secret) {
			t.Errorf("capture output holds %q: %q", secret, out)
		}
	}
	for _, id := range []string{"1", "2"} {
		_, got, _ := run(t, db, "", "get", id)
		lines := strings.Split(got, "\n")
		if len(lines) < 4 {
			t.Fatalf("get %s: %q", id, got)
		}
		for _, secret := range []string{"hunter2", "hunter3", "swordfish", "<private>"} {
			if strings.Contains(lines[3], secret) {
				t.Errorf("get %s title holds %q: %q", id, secret, lines[3])
			}
		}
	}
	_, got, _ := run(t, db, "", "get", "1")
	if lines := strings.Split(got, "\n"); lines[3] != "The deploy key is [REDACTED] and it rotates every week" {
		t.Errorf("title 1 = %q", lines[3])
	}
}

// A first sentence that is only a private block does not make the title empty:
// the title goes on with the rest of the item, and the learnings after it are
// still saved.
func TestCaptureTitleOfAWhollyPrivateFirstSentence(t *testing.T) {
	db := newDB(t)
	in := "## Key Learnings\n" +
		"1. <private>key is abc. rotate it</private>. Then restart the worker after the rotation finishes.\n" +
		"2. The second learning is still saved after the first one, whose title was private.\n"
	if code, _, errOut := run(t, db, in, "capture"); code != 0 {
		t.Fatalf("code=%d err=%q", code, errOut)
	}
	for id, title := range map[string]string{
		"1": "[REDACTED]. Then restart the worker after the rotation finishes",
		"2": "The second learning is still saved after the first one, whose title was private",
	} {
		_, got, _ := run(t, db, "", "get", id)
		if lines := strings.Split(got, "\n"); len(lines) < 4 || lines[3] != title {
			t.Errorf("get %s: %q, want title %q", id, got, title)
		}
	}
}

// An item capture skips is printed with its title, which never reaches Save:
// a private block is gone from it too.
func TestCaptureSkippedLineHoldsNoPrivateBlock(t *testing.T) {
	db := newDB(t)
	in := "## Key Learnings\n1. probe42 <private>hunter2</private> is a test learning that capture leaves out.\n"
	code, out, errOut := run(t, db, in, "capture")
	if code != 0 {
		t.Fatalf("code=%d err=%q", code, errOut)
	}
	if !strings.Contains(out, "skipped (probe marker)") || strings.Contains(out, "hunter2") {
		t.Errorf("out = %q", out)
	}
}

func TestCaptureEmbedsAllItemsInOneBatch(t *testing.T) {
	db := newDB(t)
	// Distinct vectors: identical ones would make the items near-duplicates.
	f := &fakeOllama{vec: func(s string) []float32 {
		switch {
		case strings.Contains(s, "first learning"):
			return []float32{1, 0, 0}
		case strings.Contains(s, "second learning"):
			return []float32{0, 1, 0}
		}
		return []float32{0, 0, 1}
	}}
	env := f.start(t)
	code, out, errOut := runEnv(t, db, env, learnings, "capture")
	if code != 0 || errOut != "" {
		t.Fatalf("code=%d err=%q", code, errOut)
	}
	if len(f.calls) != 1 || len(f.calls[0]) != 3 {
		t.Errorf("embed requests = %d (%v), want one request with 3 inputs", len(f.calls), f.calls)
	}
	if !strings.HasSuffix(out, "captured: 3 saved, 0 skipped\n") {
		t.Errorf("out = %q", out)
	}
	if n := statsLine(t, db, env, "without embedding: "); n != "0" {
		t.Errorf("without embedding = %s, want 0", n)
	}
}

// Regression: batch embedding must keep the "possible duplicate" hint that
// capture printed when each item was embedded on save. The second item's new
// number is what gets it past the near-duplicate gate.
func TestCaptureKeepsDuplicateHint(t *testing.T) {
	db := newDB(t)
	f := &fakeOllama{vec: func(s string) []float32 {
		if strings.Contains(s, "batches every learning") {
			return []float32{1, 0, 0}
		}
		return []float32{0, 0, 1}
	}}
	env := f.start(t)
	first := "## Key Learnings\n1. The memorycard capture hook batches every learning of one block into a single ollama embed request, which halves the wall time.\n"
	code, out, errOut := runEnv(t, db, env, first, "capture")
	if code != 0 || errOut != "" || out != "created #1\ncaptured: 1 saved, 0 skipped\n" {
		t.Fatalf("first capture: code=%d out=%q err=%q", code, out, errOut)
	}
	second := "## Key Learnings\n" +
		"1. The memorycard capture hook batches every learning of one block into a single ollama embed request, which cuts its wall time by 50 percent.\n" +
		"2. An unrelated learning that is long enough to be kept and points elsewhere.\n"
	code, out, errOut = runEnv(t, db, env, second, "capture")
	want := "created #2\n" +
		"possible duplicate of #1 (1.00): The memorycard capture hook batches every learning of one block into a single ollama embed request...\n" +
		"created #3\n" +
		"captured: 2 saved, 0 skipped\n"
	if code != 0 || errOut != "" || out != want {
		t.Errorf("second capture: code=%d err=%q\nout  %q\nwant %q", code, errOut, out, want)
	}
	if len(f.calls) != 2 {
		t.Errorf("embed requests = %d, want one per capture", len(f.calls))
	}
}

func TestCaptureKeepsMemoriesPendingWhenEmbeddingFails(t *testing.T) {
	db := newDB(t)
	f := &fakeOllama{fail: true, vec: func(string) []float32 { return []float32{1, 0, 0} }}
	env := f.start(t)
	code, out, errOut := runEnv(t, db, env, learnings, "capture")
	if code != 0 || errOut != "" {
		t.Fatalf("code=%d err=%q", code, errOut)
	}
	if !strings.Contains(out, "warning: embedding pending:") || !strings.HasSuffix(out, "captured: 3 saved, 0 skipped\n") {
		t.Errorf("out = %q", out)
	}
	if n := statsLine(t, db, env, "without embedding: "); n != "3" {
		t.Errorf("without embedding = %s, want 3", n)
	}
}

func TestSaveNamesSimilarMemories(t *testing.T) {
	db := newDB(t)
	f := &fakeOllama{vec: func(s string) []float32 {
		switch {
		case strings.Contains(s, "alpha"):
			return []float32{1, 0, 0}
		case strings.Contains(s, "beta"):
			return []float32{0.8, 0.6, 0}
		}
		return []float32{0, 0, 1}
	}}
	env := f.start(t)
	runEnv(t, db, env, "", "save", "--type", "decision", "--title", "alpha plan", "--body", "dense search")
	runEnv(t, db, env, "", "save", "--type", "discovery", "--title", "alpha other type", "--body", "x")
	code, out, errOut := runEnv(t, db, env, "", "save", "--type", "decision", "--title", "beta plan", "--body", "hybrid search")
	want := "created #3\nsimilar active memories (if one is outdated, save again with supersedes=<id>):\n  #1 (0.80): alpha plan\n"
	if code != 0 || out != want {
		t.Errorf("code=%d out=%q err=%q, want %q", code, out, errOut, want)
	}
}

func TestProjectPrintsResolvedProject(t *testing.T) {
	db := newDB(t)
	code, out, _ := run(t, db, "", "project")
	if code != 0 || out != "p\n" {
		t.Errorf("code=%d out=%q", code, out)
	}
	_, out, _ = runEnv(t, db, map[string]string{"MEMORYCARD_PROJECT": "other"}, "", "project")
	if out != "other\n" {
		t.Errorf("out=%q", out)
	}
}

func TestSaveAndContextUnchangedByCaptureCommands(t *testing.T) {
	db := newDB(t)
	code, out, _ := run(t, db, "", "save", "--title", "T", "--body", "B")
	if code != 0 || out != "created #1\n" {
		t.Errorf("save: code=%d out=%q", code, out)
	}
	code, out, _ = run(t, db, "", "context")
	if code != 0 || !strings.Contains(out, "T") {
		t.Errorf("context: code=%d out=%q", code, out)
	}
}
