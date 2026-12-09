package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// worktreeOf makes a git repo with no origin and no .memorycard, and a linked
// worktree of it in another folder whose name differs.
func worktreeOf(t *testing.T) (main, tree string) {
	t.Helper()
	root := t.TempDir()
	main = filepath.Join(root, "mainproj")
	tree = filepath.Join(root, "feature-wt")
	if err := os.Mkdir(main, 0o755); err != nil {
		t.Fatal(err)
	}
	gitIn(t, main, "init", "-q")
	gitIn(t, main, "commit", "-q", "--allow-empty", "-m", "init")
	gitIn(t, main, "worktree", "add", "-q", tree, "-b", "feature")
	return main, tree
}

func TestCLIProjectInAWorktreeIsTheMainCheckout(t *testing.T) {
	_, tree := worktreeOf(t)
	t.Chdir(tree)
	none := map[string]string{"MEMORYCARD_PROJECT": ""}
	code, out, errOut := runEnv(t, newDB(t), none, "", "project")
	if code != 0 || strings.TrimSpace(out) != "mainproj" {
		t.Errorf("project = %q (code %d, err %q), want mainproj", out, code, errOut)
	}
	db := newDB(t)
	if code, out, e := runEnv(t, db, none, "", "save", "--title", "Wt note", "--body", "from the worktree"); code != 0 {
		t.Fatalf("save: %d %q %q", code, out, e)
	}
	if _, out, _ := runEnv(t, db, none, "", "context"); !strings.Contains(out, "Wt note") {
		t.Errorf("context = %q, want the saved memory", out)
	}
	if _, out, _ := runEnv(t, db, map[string]string{"MEMORYCARD_PROJECT": "mainproj"}, "", "context"); !strings.Contains(out, "Wt note") {
		t.Errorf("memory not under mainproj: %q", out)
	}
}

func TestMemorycardProjectStillWinsInAWorktree(t *testing.T) {
	_, tree := worktreeOf(t)
	t.Chdir(tree)
	_, out, _ := runEnv(t, newDB(t), map[string]string{"MEMORYCARD_PROJECT": "pinned"}, "", "project")
	if strings.TrimSpace(out) != "pinned" {
		t.Errorf("project = %q, want pinned", out)
	}
}
