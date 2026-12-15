package embed

import "testing"

func env(m map[string]string) func(string) string { return func(k string) string { return m[k] } }

func TestFromEnvOffReturnsNil(t *testing.T) {
	e, err := FromEnv(env(map[string]string{"MEMORYCARD_EMBED": "off"}))
	if err != nil || e != nil {
		t.Errorf("got %v, %v; want nil, nil", e, err)
	}
}

func TestFromEnvDefaultsAndOverrides(t *testing.T) {
	e, err := FromEnv(env(nil))
	if err != nil {
		t.Fatal(err)
	}
	d := e.(*Ollama)
	if d.ModelName != DefaultModel || d.BaseURL != DefaultOllamaURL {
		t.Errorf("defaults = %q @ %q", d.ModelName, d.BaseURL)
	}
	e, err = FromEnv(env(map[string]string{"MEMORYCARD_EMBED_MODEL": "m", "MEMORYCARD_OLLAMA_URL": "http://h:1/"}))
	if err != nil {
		t.Fatal(err)
	}
	if o := e.(*Ollama); o.ModelName != "m" || o.BaseURL != "http://h:1" {
		t.Errorf("overrides = %q @ %q", o.ModelName, o.BaseURL)
	}
}

func TestFromEnvInvalidIsAnErrorAndNil(t *testing.T) {
	e, err := FromEnv(env(map[string]string{"MEMORYCARD_EMBED_PROVIDER": "nope"}))
	if err == nil || e != nil {
		t.Errorf("got %v, %v", e, err)
	}
}
