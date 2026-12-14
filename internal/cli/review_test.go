package cli

import (
	"fmt"
	"strings"
	"testing"

	"github.com/labdrian-ai/memorycard/internal/store"
)

func saveMem(t *testing.T, db, project, typ, title, key string) {
	t.Helper()
	args := []string{"save", "--project", project, "--type", typ, "--title", title, "--body", "b"}
	if key != "" {
		args = append(args, "--topic", key)
	}
	if code, _, errOut := run(t, db, "", args...); code != 0 {
		t.Fatalf("save %q: %s", title, errOut)
	}
}

func eventCount(t *testing.T, path string) string {
	t.Helper()
	db, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var n int
	if err := db.SQL().QueryRow(`select count(*) from events`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return fmt.Sprint(n)
}

func reviewStore(t *testing.T) string {
	db := newDB(t)
	saveMem(t, db, "p", "learning", "first thing", "area/big/a")
	saveMem(t, db, "p", "learning", "second thing", "area/big/b")
	saveMem(t, db, "p", "decision", "third thing", "area/big/c")
	saveMem(t, db, "p", "learning", "x `alphaname`", "")
	saveMem(t, db, "p", "learning", "y `alphaname`", "")
	saveMem(t, db, "p", "learning", "plain words", "")
	saveMem(t, db, "p", "session_summary", "sum `alphaname`", "session/1")
	saveMem(t, db, "q", "learning", "other `alphaname`", "")
	saveMem(t, db, "q", "learning", "other two `alphaname`", "")
	return db
}

func TestReviewGroupsAndNoNameAndWritesNothing(t *testing.T) {
	db := reviewStore(t)
	before, evBefore := memoryRows(t, db), eventCount(t, db)
	code, out, errOut := run(t, db, "", "review")
	if code != 0 || errOut != "" {
		t.Fatalf("code=%d err=%q", code, errOut)
	}
	for _, want := range []string{
		"project: p\nmemories: 6 (1 session summaries left out)\ngroups: 2, memories in them 5\n",
		"\ngroup of 3: area/big\n  #1 ", " learning: first thing\n  #2 ", " decision: third thing\n",
		"\ngroup of 2: alphaname\n  #4 ", "\nwith no name: 1\n  #6 ",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "other") || strings.Contains(out, "sum ") || strings.Contains(out, " [p]") {
		t.Errorf("output holds what it should not:\n%s", out)
	}
	_, lim, _ := run(t, db, "", "review", "--limit", "1")
	if !strings.Contains(lim, "groups: 2, memories in them 5 (largest 1 shown)\n") || strings.Contains(lim, "group of 2") {
		t.Errorf("limit 1:\n%s", lim)
	}
	_, all, _ := run(t, db, "", "review", "--limit", "0")
	if !strings.Contains(all, "group of 2") || strings.Contains(all, "shown") {
		t.Errorf("limit 0:\n%s", all)
	}
	_, every, _ := run(t, db, "", "review", "--project", "")
	if !strings.HasPrefix(every, "every project\nmemories: 8 ") || !strings.Contains(every, "group of 3: area/big [p]\n") || !strings.Contains(every, "group of 2: alphaname [p]\n") || !strings.Contains(every, "group of 2: alphaname [q]\n") {
		t.Errorf("every project:\n%s", every)
	}
	if strings.Index(every, "[p]\n  #4") > strings.Index(every, "[q]\n") && strings.Contains(every, "[q]\n") {
		t.Errorf("p before q for equal size:\n%s", every)
	}
	run(t, db, "", "review", "--name", "alphaname")
	if memoryRows(t, db) != before || eventCount(t, db) != evBefore {
		t.Errorf("review changed the store")
	}
}

func TestReviewUsageErrors(t *testing.T) {
	db := reviewStore(t)
	const usage = "usage: memorycard review [--project P] [--name N] [--limit N]\n"
	for _, args := range [][]string{{"review", "extra"}, {"review", "--limit", "-1"}, {"review", "--project", "", "--name", "alphaname"}} {
		code, out, errOut := run(t, db, "", args...)
		if code != 2 || out != "" || errOut != usage {
			t.Errorf("%v: code=%d out=%q err=%q", args, code, out, errOut)
		}
	}
}

func TestReviewName(t *testing.T) {
	db := reviewStore(t)
	for _, n := range []string{"alphaname", "AlphaName", "--alphaname"} {
		code, out, _ := runArgs(t, db, "review", "--name="+n)
		if code != 0 || !strings.HasPrefix(out, "project: p\nname: alphaname, held by 2 of 6 memories; it links\n  #4 ") || !strings.Contains(out, "learning: x `alphaname` [title]\n") {
			t.Errorf("%s: code=%d\n%s", n, code, out)
		}
	}
	_, out, _ := run(t, db, "", "review", "--name", "area/big/zzz")
	if !strings.Contains(out, "name: area/big, held by 3 of 6 memories; it links\n") || !strings.Contains(out, "[key]") {
		t.Errorf("key name:\n%s", out)
	}
	_, out, _ = run(t, db, "", "review", "--name", "nobodyname")
	if out != "project: p\nname: nobodyname, held by 0 of 6 memories\n" {
		t.Errorf("unknown: %q", out)
	}
	_, out, _ = run(t, db, "", "review", "--name", "alphaname", "--limit", "1")
	if strings.Count(out, "\n  #") != 1 {
		t.Errorf("limit:\n%s", out)
	}
}

func runArgs(t *testing.T, db string, args ...string) (int, string, string) {
	t.Helper()
	return run(t, db, "", args...)
}
