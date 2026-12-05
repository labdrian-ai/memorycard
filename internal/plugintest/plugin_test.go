package plugintest

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const root = "../.."

var scripts = []struct {
	name     string
	wantArgs string
	stdin    string
}{
	{"post-compact.sh", "session ingest --from claude-postcompact", `{"session_id":"s1"}`},
	{"session-start-context.sh", "context", ""},
	{"session-start-embed.sh", "embed", ""},
}

func runScript(t *testing.T, name, path, stdin string, env ...string) (string, int) {
	t.Helper()
	script, err := filepath.Abs(filepath.Join(root, "plugin", "hooks", name))
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("/bin/sh", script)
	cmd.Env = append([]string{"PATH=" + path}, env...)
	cmd.Stdin = strings.NewReader(stdin)
	out, err := cmd.Output()
	code := 0
	if err != nil {
		ee, ok := err.(*exec.ExitError)
		if !ok {
			t.Fatal(err)
		}
		code = ee.ExitCode()
	}
	return string(out), code
}

func TestScriptsDoNothingWithoutBinary(t *testing.T) {
	empty := t.TempDir()
	for _, s := range scripts {
		out, code := runScript(t, s.name, empty, s.stdin)
		if code != 0 || out != "" {
			t.Errorf("%s: exit %d, output %q; want 0 and nothing", s.name, code, out)
		}
	}
}

func TestScriptsCallExpectedVerb(t *testing.T) {
	for _, s := range scripts {
		bin := t.TempDir()
		proj := t.TempDir()
		log := filepath.Join(t.TempDir(), "log")
		stub := "#!/bin/sh\n" +
			"{ echo \"args: $*\"; echo \"pwd: $(pwd -P)\"; echo \"stdin: $(cat)\"; } > \"$STUB_LOG\"\n" +
			"echo digest\n"
		if err := os.WriteFile(filepath.Join(bin, "memorycard"), []byte(stub), 0o755); err != nil {
			t.Fatal(err)
		}
		path := bin + ":/usr/bin:/bin"
		out, code := runScript(t, s.name, path, s.stdin, "STUB_LOG="+log, "CLAUDE_PROJECT_DIR="+proj)
		if code != 0 {
			t.Errorf("%s: exit %d", s.name, code)
		}
		raw, err := os.ReadFile(log)
		if err != nil {
			t.Fatalf("%s: stub not called: %v", s.name, err)
		}
		got := string(raw)
		if !strings.Contains(got, "args: "+s.wantArgs+"\n") {
			t.Errorf("%s: want args %q, log:\n%s", s.name, s.wantArgs, got)
		}
		if s.stdin != "" && !strings.Contains(got, "stdin: "+s.stdin) {
			t.Errorf("%s: stdin not passed through, log:\n%s", s.name, got)
		}
		wantOut := ""
		if s.name == "session-start-context.sh" {
			wantOut = "digest\n"
			realProj, _ := filepath.EvalSymlinks(proj)
			if !strings.Contains(got, "pwd: "+realProj+"\n") {
				t.Errorf("%s: did not cd to CLAUDE_PROJECT_DIR, log:\n%s", s.name, got)
			}
		}
		if out != wantOut {
			t.Errorf("%s: output %q, want %q", s.name, out, wantOut)
		}
	}
}

func readJSON(t *testing.T, rel string, v any) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(root, rel))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, v); err != nil {
		t.Fatalf("%s: %v", rel, err)
	}
}

func TestManifests(t *testing.T) {
	var mp struct {
		Name    string `json:"name"`
		Plugins []struct {
			Name   string `json:"name"`
			Source string `json:"source"`
		} `json:"plugins"`
	}
	readJSON(t, ".claude-plugin/marketplace.json", &mp)
	if mp.Name != "memorycard" || len(mp.Plugins) != 1 {
		t.Fatalf("unexpected marketplace: %+v", mp)
	}
	var pj struct {
		Name string `json:"name"`
	}
	readJSON(t, filepath.Join(mp.Plugins[0].Source, ".claude-plugin", "plugin.json"), &pj)
	if pj.Name != mp.Plugins[0].Name {
		t.Errorf("plugin name %q != marketplace entry %q", pj.Name, mp.Plugins[0].Name)
	}
	var mcp map[string]any
	readJSON(t, filepath.Join(mp.Plugins[0].Source, ".mcp.json"), &mcp)
	var hooks struct {
		Hooks map[string][]struct {
			Hooks []struct {
				Type    string `json:"type"`
				Command string `json:"command"`
				Async   bool   `json:"async"`
			} `json:"hooks"`
		} `json:"hooks"`
	}
	readJSON(t, filepath.Join(mp.Plugins[0].Source, "hooks", "hooks.json"), &hooks)
	// Each event runs its script; only the embed hook runs in the background.
	want := map[string]map[string]bool{
		"PostCompact":  {"post-compact.sh": false},
		"SessionStart": {"session-start-context.sh": false, "session-start-embed.sh": true},
	}
	for event, scripts := range want {
		got := map[string]bool{}
		for _, m := range hooks.Hooks[event] {
			for _, h := range m.Hooks {
				name := filepath.Base(strings.Trim(strings.TrimPrefix(h.Command, "sh "), `"`))
				got[name] = h.Async
				if _, err := os.Stat(filepath.Join(root, mp.Plugins[0].Source, "hooks", name)); err != nil {
					t.Errorf("%s: script %s: %v", event, name, err)
				}
			}
		}
		for name, async := range scripts {
			if a, ok := got[name]; !ok || a != async {
				t.Errorf("%s: %s present=%v async=%v, want async=%v", event, name, ok, a, async)
			}
		}
	}
}
