package cli

import (
	"strings"
	"testing"
)

func TestDuplicatesListsTheGroupsAndWritesNothing(t *testing.T) {
	db := newDB(t)
	fo := &fakeOllama{vec: func(in string) []float32 {
		if strings.Contains(in, "rollout") {
			return []float32{1, 0}
		}
		return []float32{0, 1}
	}}
	env := fo.start(t)
	for _, title := range []string{"rollout first", "cache", "rollout again", "cache again"} {
		if code, _, errOut := runEnv(t, db, env, "", "save", "--title", title, "--body", "body of "+title, "--type", "learning"); code != 0 {
			t.Fatalf("save %q: %s", title, errOut)
		}
	}
	embeds := len(fo.calls)

	code, out, errOut := runEnv(t, db, env, "", "duplicates", "--limit", "1")
	if code != 0 || errOut != "" {
		t.Fatalf("duplicates: code=%d err=%q", code, errOut)
	}
	for _, want := range []string{
		"project: p\nlearnings compared: 4\nrepeats of a group's first learning at 0.89 or above: 2, in 2 groups (largest 1 shown)\nread both before archiving: a newer one may correct the older\n\n#1 ",
		": rollout first\n  #3 ",
		", 1.000: rollout again\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "cache") {
		t.Errorf("--limit 1 printed a second group:\n%s", out)
	}
	_, out, _ = runEnv(t, db, env, "", "duplicates", "--project", "", "--min", "0.5", "--limit", "0")
	for _, want := range []string{"every project\n", "at 0.5 or above", " [p]: rollout first\n", " [p]: cache\n"} {
		if !strings.Contains(out, want) {
			t.Errorf("every project, whole list: output lacks %q:\n%s", want, out)
		}
	}
	if len(fo.calls) != embeds {
		t.Errorf("duplicates called the embedder %d times", len(fo.calls)-embeds)
	}
	if got := len(readEvents(t, db)); got != 0 {
		t.Errorf("duplicates wrote %d events", got)
	}
}

func TestDuplicatesRejectsBadArgumentsAndNeedsTheEmbedder(t *testing.T) {
	db := newDB(t)
	for _, args := range [][]string{
		{"duplicates", "extra"},
		{"duplicates", "--limit", "-1"},
		{"duplicates", "--min", "0"},
		{"duplicates", "--min", "1.5"},
		{"duplicates", "--min", "NaN"},
		{"duplicates", "--nope"},
	} {
		if code, out, errOut := run(t, db, "", args...); code != 2 || out != "" || errOut == "" {
			t.Errorf("%v: code=%d out=%q err=%q, want 2 and a message on stderr", args, code, out, errOut)
		}
	}
	if code, out, errOut := run(t, db, "", "duplicates"); code != 1 || out != "" || !strings.Contains(errOut, "embedder is off") {
		t.Errorf("embedder off: code=%d out=%q err=%q", code, out, errOut)
	}
	if code, out, _ := run(t, db, "", "help"); code != 0 || !strings.Contains(out, "(default 0.89 with bge-m3, 0.86 with") || strings.Contains(out, "%!") {
		t.Errorf("help: code=%d, want the default threshold and no formatting error", code)
	}
}
