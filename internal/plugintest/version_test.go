package plugintest

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// releaseTag returns the tag being released: RELEASE_TAG, or the GitHub ref
// name when the ref is a tag. It returns "" when there is no tag.
func releaseTag(getenv func(string) string) string {
	if tag := getenv("RELEASE_TAG"); tag != "" {
		return tag
	}
	if getenv("GITHUB_REF_TYPE") == "tag" {
		return getenv("GITHUB_REF_NAME")
	}
	return ""
}

// checkPluginVersion compares plugin.json's version with the tag, minus one
// leading "v", as exact strings.
func checkPluginVersion(tag, version string) error {
	if version == "" {
		return fmt.Errorf("plugin.json has no version; release tag is %q", tag)
	}
	if want := strings.TrimPrefix(tag, "v"); version != want {
		return fmt.Errorf("plugin.json version is %q but release tag %q requires %q", version, tag, want)
	}
	return nil
}

func TestCheckPluginVersion(t *testing.T) {
	cases := []struct {
		name, tag, version string
		wantErr            []string // substrings of the error; nil means it passes
	}{
		{"match", "v0.5.1", "0.5.1", nil},
		{"mismatch names both", "v0.5.1", "0.5.0", []string{"0.5.0", "v0.5.1"}},
		{"empty version", "v0.5.1", "", []string{"no version"}},
		{"empty version with an empty tag", "v", "", []string{"no version"}},
		{"prerelease is exact", "v0.6.0-rc1", "0.6.0-rc1", nil},
		{"prerelease is not trimmed", "v0.6.0-rc1", "0.6.0", []string{"0.6.0-rc1", "0.6.0"}},
		{"tag without v", "0.5.1", "0.5.1", nil},
		{"only one v is stripped", "vv0.5.1", "0.5.1", []string{"vv0.5.1"}},
		{"version keeps its v", "v0.5.1", "v0.5.1", []string{`version is "v0.5.1"`, `requires "0.5.1"`}},
	}
	for _, c := range cases {
		err := checkPluginVersion(c.tag, c.version)
		if c.wantErr == nil {
			if err != nil {
				t.Errorf("%s: tag %q, version %q: unexpected error: %v", c.name, c.tag, c.version, err)
			}
			continue
		}
		if err == nil {
			t.Errorf("%s: tag %q, version %q: want an error, got none", c.name, c.tag, c.version)
			continue
		}
		for _, s := range c.wantErr {
			if !strings.Contains(err.Error(), s) {
				t.Errorf("%s: error %q does not contain %q", c.name, err, s)
			}
		}
	}
}

func TestReleaseTag(t *testing.T) {
	cases := []struct {
		name string
		env  map[string]string
		want string
	}{
		{"nothing set", nil, ""},
		{"RELEASE_TAG", map[string]string{"RELEASE_TAG": "v0.5.1"}, "v0.5.1"},
		{"GitHub tag ref", map[string]string{"GITHUB_REF_TYPE": "tag", "GITHUB_REF_NAME": "v0.5.1"}, "v0.5.1"},
		{"GitHub branch ref", map[string]string{"GITHUB_REF_TYPE": "branch", "GITHUB_REF_NAME": "main"}, ""},
		{"GitHub ref name without a type", map[string]string{"GITHUB_REF_NAME": "v0.5.1"}, ""},
		{"RELEASE_TAG wins", map[string]string{"RELEASE_TAG": "v0.6.0", "GITHUB_REF_TYPE": "tag", "GITHUB_REF_NAME": "v0.5.1"}, "v0.6.0"},
		{"RELEASE_TAG wins on a branch", map[string]string{"RELEASE_TAG": "v0.6.0", "GITHUB_REF_TYPE": "branch", "GITHUB_REF_NAME": "main"}, "v0.6.0"},
	}
	for _, c := range cases {
		got := releaseTag(func(k string) string { return c.env[k] })
		if got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}

// TestPluginVersionMatchesReleaseTag guards the release: plugin.json must say
// the version that is being tagged. It runs in release.yml, which runs
// `go test ./...` on a tag push, and by hand before tagging.
func TestPluginVersionMatchesReleaseTag(t *testing.T) {
	tag := releaseTag(os.Getenv)
	if tag == "" {
		t.Skip("no release tag: set RELEASE_TAG=vX.Y.Z to check plugin.json against it")
	}
	var pj struct {
		Version string `json:"version"`
	}
	readJSON(t, filepath.Join("plugin", ".claude-plugin", "plugin.json"), &pj)
	if err := checkPluginVersion(tag, pj.Version); err != nil {
		t.Error(err)
	}
}
