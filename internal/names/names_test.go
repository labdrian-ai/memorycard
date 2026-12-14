package names

import (
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"
)

func TestInMatchesShapesFixture(t *testing.T) {
	raw, err := os.ReadFile("testdata/shapes.json")
	if err != nil {
		t.Fatal(err)
	}
	var entries []struct {
		Text  string            `json:"text"`
		Names map[string]string `json:"names"`
	}
	if err := json.Unmarshal(raw, &entries); err != nil {
		t.Fatal(err)
	}
	if len(entries) == 0 {
		t.Fatal("empty fixture")
	}
	for i, e := range entries {
		got := map[string]string{}
		for n, k := range In(e.Text) {
			got[n] = string(k)
		}
		if !reflect.DeepEqual(got, e.Names) {
			t.Errorf("entry %d %q:\n got  %v\n want %v", i, e.Text, got, e.Names)
		}
	}
}

func TestInKinds(t *testing.T) {
	cases := []struct {
		name string
		text string
		want map[string]Kind
	}{
		{"flag", "use --defer-embed now", map[string]Kind{"defer-embed": Flag}},
		{"file", "see cli.go", map[string]Kind{"cli.go": File}},
		{"path", "in internal/memory", map[string]Kind{"internal/memory": Path}},
		{"code", "program SJPAR07", map[string]Kind{"sjpar07": Code}},
		{"upper-hyphen", "FIELD-TERMINATOR", map[string]Kind{"field-terminator": UpperHyphen}},
		{"upper_snake", "MAX_BODY_BYTES", map[string]Kind{"max_body_bytes": UpperSnake}},
		{"upperword", "PERFORM it", map[string]Kind{"perform": UpperWord}},
		{"dotted", "store.Open", map[string]Kind{"store.open": Dotted}},
		{"camel", "embedMemories", map[string]Kind{"embedmemories": Camel}},
		{"snake", "topic_key", map[string]Kind{"topic_key": Snake}},
		{"kebab", "read-only", map[string]Kind{"read-only": Kebab}},
		{"word in backticks", "`list`", map[string]Kind{"list": Word}},
		{"plain word", "service", map[string]Kind{}},
		{"short upper outside", "ADD and SQL", map[string]Kind{}},
		{"two letters in backticks", "`go` `id`", map[string]Kind{}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := In(c.text)
			if len(got) == 0 && len(c.want) == 0 {
				return
			}
			if !reflect.DeepEqual(got, c.want) {
				t.Errorf("In(%q) = %v, want %v", c.text, got, c.want)
			}
		})
	}
}

func TestKeyName(t *testing.T) {
	cases := map[string]string{
		"":                         "",
		"a":                        "a",
		"A/B":                      "a/b",
		"sdd/auth-refactor/design": "sdd/auth-refactor",
	}
	for in, want := range cases {
		if got := KeyName(in); got != want {
			t.Errorf("KeyName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestOf(t *testing.T) {
	t.Run("title only", func(t *testing.T) {
		got := Of("fix cli.go", "nothing here", "")
		want := map[string]Found{"cli.go": {File, Title}}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("got %v want %v", got, want)
		}
	})
	t.Run("body only", func(t *testing.T) {
		got := Of("plain", "uses MAX_BODY_BYTES", "")
		want := map[string]Found{"max_body_bytes": {UpperSnake, Body}}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("got %v want %v", got, want)
		}
	})
	t.Run("both keeps title kind", func(t *testing.T) {
		got := Of("`readme` notes", "the README file", "")
		want := map[string]Found{"readme": {Word, Title | Body}}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("got %v want %v", got, want)
		}
	})
	t.Run("body window in runes", func(t *testing.T) {
		pad := strings.Repeat("é", BodyRunes-len("insideName")-1)
		body := pad + " insideName " + strings.Repeat("é", 10) + " outsideName"
		got := Of("", body, "")
		if _, ok := got["insidename"]; !ok {
			t.Errorf("insideName not found: %v", got)
		}
		if _, ok := got["outsidename"]; ok {
			t.Errorf("outsideName found: %v", got)
		}
	})
	t.Run("topic key alone", func(t *testing.T) {
		got := Of("", "", "sdd/auth-refactor/design")
		want := map[string]Found{"sdd/auth-refactor": {Key, TopicKey}}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("got %v want %v", got, want)
		}
	})
	t.Run("topic key equal to a found name", func(t *testing.T) {
		got := Of("see sdd/auth-refactor", "", "sdd/auth-refactor/x")
		want := map[string]Found{"sdd/auth-refactor": {Path, Title | TopicKey}}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("got %v want %v", got, want)
		}
	})
	t.Run("empty", func(t *testing.T) {
		got := Of("", "", "")
		if got == nil || len(got) != 0 {
			t.Errorf("got %#v, want empty non-nil map", got)
		}
	})
}
