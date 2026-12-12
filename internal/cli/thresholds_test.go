package cli

import (
	"strings"
	"testing"
)

func withModel(env map[string]string, model string) map[string]string {
	out := map[string]string{"MEMORYCARD_EMBED_MODEL": model}
	for k, v := range env {
		out[k] = v
	}
	return out
}

func TestDuplicatesWithoutMinNeedsAMeasuredModel(t *testing.T) {
	db := newDB(t)
	fo := &fakeOllama{vec: func(string) []float32 { return []float32{1, 0} }}
	env := withModel(fo.start(t), "other-model")
	for _, title := range []string{"first", "second"} {
		if code, _, errOut := runEnv(t, db, env, "", "save", "--title", title, "--body", "b "+title, "--type", "learning"); code != 0 {
			t.Fatalf("save %q: %s", title, errOut)
		}
	}
	code, out, errOut := runEnv(t, db, env, "", "duplicates")
	if code != 2 || out != "" ||
		!strings.Contains(errOut, "no near-duplicate threshold is measured for model other-model") || !strings.Contains(errOut, "--min C") {
		t.Errorf("no --min: code=%d out=%q err=%q, want 2 and the message", code, out, errOut)
	}
	code, out, errOut = runEnv(t, db, env, "", "duplicates", "--min", "0.9")
	if code != 0 || errOut != "" || !strings.Contains(out, "learnings compared: 2") || !strings.Contains(out, "at 0.9 or above: 1") {
		t.Errorf("--min: code=%d out=%q err=%q, want the list", code, out, errOut)
	}
	for _, min := range []string{"0", "NaN"} {
		if code, out, errOut := runEnv(t, db, env, "", "duplicates", "--min", min); code != 2 || out != "" || !strings.Contains(errOut, "usage: memorycard duplicates") {
			t.Errorf("--min %s: code=%d out=%q err=%q, want the usage error", min, code, out, errOut)
		}
	}
}

func TestDuplicatesWithoutMinUsesTheModelsValue(t *testing.T) {
	for _, model := range []string{"bge-m3", "bge-m3:latest"} {
		db := newDB(t)
		fo := &fakeOllama{vec: func(string) []float32 { return []float32{1, 0} }}
		env := withModel(fo.start(t), model)
		for _, title := range []string{"first", "second"} {
			runEnv(t, db, env, "", "save", "--title", title, "--body", "b "+title, "--type", "learning")
		}
		if code, out, errOut := runEnv(t, db, env, "", "duplicates"); code != 0 || errOut != "" || !strings.Contains(out, "at 0.89 or above: 1") {
			t.Errorf("%s: code=%d out=%q err=%q, want the list at 0.89", model, code, out, errOut)
		}
	}
}

func TestDuplicatesKeepsItsErrorsWithTheEmbedderOffOrInvalid(t *testing.T) {
	db := newDB(t)
	for _, args := range [][]string{{"duplicates"}, {"duplicates", "--min", "0.9"}} {
		if code, out, errOut := run(t, db, "", args...); code != 1 || out != "" || !strings.Contains(errOut, "embedder is off") {
			t.Errorf("off %v: code=%d out=%q err=%q", args, code, out, errOut)
		}
		if code, out, errOut := runEnv(t, db, badEnv(), "", args...); code != 1 || out != "" || !strings.Contains(errOut, badReason) {
			t.Errorf("invalid %v: code=%d out=%q err=%q", args, code, out, errOut)
		}
	}
}

func TestCaptureWithAnUnmeasuredModelSkipsNothing(t *testing.T) {
	db := newDB(t)
	f := &fakeOllama{vec: topicVec}
	env := withModel(f.start(t), "other-model")
	runEnv(t, db, env, block(limit16), "capture")
	code, out, errOut := runEnv(t, db, env, block(limit16Again), "capture")
	if code != 0 || errOut != "" || out != "created #2\ncaptured: 1 saved, 0 skipped\n" {
		t.Errorf("code=%d err=%q out=%q, want the repeat saved, with no hint or similar memory named", code, errOut, out)
	}
}
