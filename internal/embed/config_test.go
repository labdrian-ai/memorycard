package embed

import (
	"strings"
	"testing"
)

func cfgOf(t *testing.T, m map[string]string) Config {
	t.Helper()
	c, err := ConfigFromEnv(env(m))
	if err != nil || c == nil {
		t.Fatalf("ConfigFromEnv(%v) = %v, %v", m, c, err)
	}
	return *c
}

func cfgErr(t *testing.T, m map[string]string) string {
	t.Helper()
	c, err := ConfigFromEnv(env(m))
	if err == nil {
		t.Fatalf("ConfigFromEnv(%v) = %+v, want an error", m, c)
	}
	return err.Error()
}

func TestConfigDefaults(t *testing.T) {
	cases := []struct {
		env             map[string]string
		provider, model string
		url             string
	}{
		{nil, "ollama", "bge-m3", "http://localhost:11434"},
		{map[string]string{"MEMORYCARD_EMBED_PROVIDER": "ollama"}, "ollama", "bge-m3", "http://localhost:11434"},
		{map[string]string{"MEMORYCARD_EMBED_PROVIDER": "openai", "OPENAI_API_KEY": "k"}, "openai", "text-embedding-3-small", "https://api.openai.com/v1"},
		{map[string]string{"MEMORYCARD_EMBED_PROVIDER": "gemini", "GEMINI_API_KEY": "k"}, "gemini", "gemini-embedding-2", "https://generativelanguage.googleapis.com/v1beta"},
	}
	for _, c := range cases {
		got := cfgOf(t, c.env)
		if got.Provider != c.provider || got.Model != c.model || got.URL != c.url || got.Dim != 0 {
			t.Errorf("%v: got %+v", c.env, got)
		}
	}
}

func TestConfigOffWinsBeforeValidation(t *testing.T) {
	c, err := ConfigFromEnv(env(map[string]string{"MEMORYCARD_EMBED": "off", "MEMORYCARD_EMBED_PROVIDER": "nope", "MEMORYCARD_EMBED_DIM": "x"}))
	if c != nil || err != nil {
		t.Errorf("got %v, %v; want nil, nil", c, err)
	}
}

func TestConfigOllamaURLPrecedence(t *testing.T) {
	if got := cfgOf(t, map[string]string{"MEMORYCARD_OLLAMA_URL": "http://a:1"}); got.URL != "http://a:1" {
		t.Errorf("OLLAMA_URL alone: %q", got.URL)
	}
	// A remote MEMORYCARD_EMBED_URL needs the provider by name.
	got := cfgOf(t, map[string]string{"MEMORYCARD_EMBED_PROVIDER": "ollama", "MEMORYCARD_OLLAMA_URL": "http://a:1", "MEMORYCARD_EMBED_URL": "http://b:2"})
	if got.URL != "http://b:2" {
		t.Errorf("EMBED_URL must win: %q", got.URL)
	}
	// Not validated for ollama, as before.
	if got := cfgOf(t, map[string]string{"MEMORYCARD_OLLAMA_URL": "no scheme"}); got.URL != "no scheme" {
		t.Errorf("ollama URL changed: %q", got.URL)
	}
}

func TestConfigOllamaURLIgnoredByOthers(t *testing.T) {
	got := cfgOf(t, map[string]string{"MEMORYCARD_EMBED_PROVIDER": "openai", "OPENAI_API_KEY": "k", "MEMORYCARD_OLLAMA_URL": "http://a:1"})
	if got.URL != "https://api.openai.com/v1" {
		t.Errorf("url = %q", got.URL)
	}
}

func TestConfigUnknownProvider(t *testing.T) {
	msg := cfgErr(t, map[string]string{"MEMORYCARD_EMBED_PROVIDER": "nope"})
	if !strings.Contains(msg, "MEMORYCARD_EMBED_PROVIDER") {
		t.Errorf("message = %q", msg)
	}
}

func TestConfigKey(t *testing.T) {
	p := map[string]string{"MEMORYCARD_EMBED_PROVIDER": "openai"}
	with := func(kv ...string) map[string]string {
		m := map[string]string{}
		for k, v := range p {
			m[k] = v
		}
		for i := 0; i < len(kv); i += 2 {
			m[kv[i]] = kv[i+1]
		}
		return m
	}
	// Required at the default URL.
	if msg := cfgErr(t, with()); !strings.Contains(msg, "MEMORYCARD_EMBED_API_KEY") {
		t.Errorf("message = %q", msg)
	}
	if msg := cfgErr(t, with("OPENAI_API_KEY", "   ")); !strings.Contains(msg, "MEMORYCARD_EMBED_API_KEY") {
		t.Errorf("blank key accepted: %q", msg)
	}
	// Fallback at the default URL, with and without a trailing slash, trimmed.
	if got := cfgOf(t, with("OPENAI_API_KEY", " sk-1 \n")); got.APIKey != "sk-1" {
		t.Errorf("key = %q", got.APIKey)
	}
	if got := cfgOf(t, with("OPENAI_API_KEY", "sk-1", "MEMORYCARD_EMBED_URL", "https://api.openai.com/v1/")); got.APIKey != "sk-1" {
		t.Errorf("key at default URL with slash = %q", got.APIKey)
	}
	// The explicit key wins.
	if got := cfgOf(t, with("OPENAI_API_KEY", "sk-1", "MEMORYCARD_EMBED_API_KEY", "own")); got.APIKey != "own" {
		t.Errorf("key = %q", got.APIKey)
	}
	// Never the provider's key at another URL; optional there.
	got := cfgOf(t, with("OPENAI_API_KEY", "sk-1", "MEMORYCARD_EMBED_URL", "http://localhost:8080/v1"))
	if got.APIKey != "" {
		t.Errorf("provider key leaked to a custom URL: %q", got.APIKey)
	}
	if got := cfgOf(t, with("MEMORYCARD_EMBED_URL", "http://localhost:8080/v1", "MEMORYCARD_EMBED_API_KEY", "own")); got.APIKey != "own" {
		t.Errorf("explicit key at a custom URL = %q", got.APIKey)
	}
	// Gemini uses its own variable, not OpenAI's.
	g := map[string]string{"MEMORYCARD_EMBED_PROVIDER": "gemini", "OPENAI_API_KEY": "sk-1"}
	cfgErr(t, g)
	g["GEMINI_API_KEY"] = "g-1"
	if got := cfgOf(t, g); got.APIKey != "g-1" {
		t.Errorf("gemini key = %q", got.APIKey)
	}
	gc := map[string]string{"MEMORYCARD_EMBED_PROVIDER": "gemini", "GEMINI_API_KEY": "g-1", "MEMORYCARD_EMBED_URL": "https://proxy.example/v1beta"}
	if got := cfgOf(t, gc); got.APIKey != "" {
		t.Errorf("gemini key leaked: %q", got.APIKey)
	}
}

func TestConfigDimension(t *testing.T) {
	base := map[string]string{"MEMORYCARD_EMBED_PROVIDER": "openai", "OPENAI_API_KEY": "k"}
	for _, d := range []string{"0", "-3", "abc", "1.5", "1e3"} {
		m := map[string]string{"MEMORYCARD_EMBED_DIM": d}
		for k, v := range base {
			m[k] = v
		}
		if msg := cfgErr(t, m); !strings.Contains(msg, "MEMORYCARD_EMBED_DIM") {
			t.Errorf("dim %q: message = %q", d, msg)
		}
	}
	base["MEMORYCARD_EMBED_DIM"] = "256"
	if got := cfgOf(t, base); got.Dim != 256 {
		t.Errorf("dim = %d", got.Dim)
	}
	msg := cfgErr(t, map[string]string{"MEMORYCARD_EMBED_DIM": "256"})
	if !strings.Contains(msg, "MEMORYCARD_EMBED_DIM") || !strings.Contains(msg, "openai and gemini only") {
		t.Errorf("ollama dim message = %q", msg)
	}
}

func TestConfigInvalidURL(t *testing.T) {
	for _, u := range []string{"api.openai.com/v1", "ftp://x/v1", "http://", "://bad", "https:///v1"} {
		msg := cfgErr(t, map[string]string{"MEMORYCARD_EMBED_PROVIDER": "openai", "MEMORYCARD_EMBED_URL": u})
		if !strings.Contains(msg, "MEMORYCARD_EMBED_URL") {
			t.Errorf("url %q: message = %q", u, msg)
		}
	}
}

func TestConfigRejectsGeminiEmbedding001(t *testing.T) {
	msg := cfgErr(t, map[string]string{"MEMORYCARD_EMBED_PROVIDER": "gemini", "GEMINI_API_KEY": "k", "MEMORYCARD_EMBED_MODEL": "gemini-embedding-001"})
	if !strings.Contains(msg, "MEMORYCARD_EMBED_MODEL") {
		t.Errorf("message = %q", msg)
	}
}

func TestConfigErrorsHoldNeitherKeyNorURL(t *testing.T) {
	const key, url = "sk-SECRET-123", "https://user:pw-SECRET@host.example/v1"
	cases := []map[string]string{
		{"MEMORYCARD_EMBED_PROVIDER": "openai", "MEMORYCARD_EMBED_API_KEY": key, "MEMORYCARD_EMBED_URL": "ftp://user:pw-SECRET@host.example/v1"},
		{"MEMORYCARD_EMBED_PROVIDER": "openai", "MEMORYCARD_EMBED_API_KEY": key, "MEMORYCARD_EMBED_URL": url, "MEMORYCARD_EMBED_DIM": "0"},
		{"MEMORYCARD_EMBED_PROVIDER": "gemini", "MEMORYCARD_EMBED_API_KEY": key, "MEMORYCARD_EMBED_MODEL": "gemini-embedding-001"},
		{"MEMORYCARD_EMBED_API_KEY": key, "MEMORYCARD_EMBED_URL": url, "MEMORYCARD_EMBED_DIM": "5"},
		{"MEMORYCARD_EMBED_PROVIDER": key},
		{"MEMORYCARD_EMBED_PROVIDER": "openai", "MEMORYCARD_EMBED_URL": "://user:pw-SECRET@bad"},
		{"MEMORYCARD_EMBED_PROVIDER": "openai", "MEMORYCARD_EMBED_API_KEY": key, "MEMORYCARD_EMBED_DIM": key},
	}
	for _, m := range cases {
		msg := cfgErr(t, m)
		for _, bad := range []string{"SECRET", "host.example"} {
			if strings.Contains(msg, bad) {
				t.Errorf("%v: message %q holds %q", m, msg, bad)
			}
		}
	}
}

func TestConfigHosted(t *testing.T) {
	cases := []struct {
		provider, url string
		want          bool
	}{
		{"openai", "", true},
		{"gemini", "", true},
		{"openai", "https://proxy.example/v1", true},
		{"openai", "http://localhost:8080/v1", false},
		{"openai", "http://LOCALHOST/v1", false},
		{"openai", "http://127.0.0.1:1234/v1", false},
		{"openai", "http://127.5.6.7/v1", false},
		{"openai", "http://[::1]:1234/v1", false},
		{"gemini", "http://localhost:9/v1beta", false},
		{"openai", "http://localhost.example.com/v1", true},
		{"openai", "http://128.0.0.1/v1", true},
		{"ollama", "", false},
		{"ollama", "http://remote.example:11434", false},
	}
	for _, c := range cases {
		cfg := Config{Provider: c.provider, URL: c.url}
		if c.url == "" {
			cfg.URL = registry[c.provider].defaultURL
		}
		if got := cfg.Hosted(); got != c.want {
			t.Errorf("%s %s: Hosted = %v, want %v", c.provider, cfg.URL, got, c.want)
		}
	}
}

func TestConfigIdentity(t *testing.T) {
	cases := []struct {
		cfg  Config
		want string
	}{
		{Config{Provider: "ollama", Model: "bge-m3"}, "bge-m3"},
		{Config{Provider: "ollama", Model: "nomic-embed-text"}, "nomic-embed-text"},
		{Config{Provider: "openai", Model: "text-embedding-3-small"}, "openai:text-embedding-3-small"},
		{Config{Provider: "openai", Model: "text-embedding-3-small", Dim: 256}, "openai:text-embedding-3-small@256"},
		{Config{Provider: "gemini", Model: "gemini-embedding-2"}, "gemini:gemini-embedding-2"},
		{Config{Provider: "gemini", Model: "gemini-embedding-2", Dim: 768}, "gemini:gemini-embedding-2@768"},
	}
	for _, c := range cases {
		if got := c.cfg.Identity(); got != c.want {
			t.Errorf("%+v: Identity = %q, want %q", c.cfg, got, c.want)
		}
	}
}

func TestNewBuildsGemini(t *testing.T) {
	c := cfgOf(t, map[string]string{"MEMORYCARD_EMBED_PROVIDER": "gemini", "GEMINI_API_KEY": "sk-SECRET", "MEMORYCARD_EMBED_DIM": "768"})
	e, err := c.New()
	if err != nil {
		t.Fatal(err)
	}
	g, ok := e.(*Gemini)
	if !ok || !g.hosted || e.Model() != "gemini:gemini-embedding-2@768" {
		t.Errorf("New = %T %v", e, e.Model())
	}
}
