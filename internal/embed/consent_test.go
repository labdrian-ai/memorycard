package embed

import (
	"strings"
	"testing"
)

// ollama is never hosted, so a remote MEMORYCARD_EMBED_URL must not reach it
// because the provider was forgotten.
func TestARemoteEmbedURLNeedsAProvider(t *testing.T) {
	for name, c := range map[string]struct {
		env map[string]string
		ok  bool
	}{
		"remote without a provider":   {map[string]string{"MEMORYCARD_EMBED_URL": "https://api.openai.com/v1"}, false},
		"no scheme":                   {map[string]string{"MEMORYCARD_EMBED_URL": "api.openai.com/v1"}, false},
		"loopback without a provider": {map[string]string{"MEMORYCARD_EMBED_URL": "http://127.0.0.1:11434"}, true},
		"remote ollama by name": {map[string]string{"MEMORYCARD_EMBED_URL": "http://gpu.example:11434",
			"MEMORYCARD_EMBED_PROVIDER": "ollama"}, true},
		"remote MEMORYCARD_OLLAMA_URL": {map[string]string{"MEMORYCARD_OLLAMA_URL": "http://gpu.example:11434"}, true},
	} {
		_, err := ConfigFromEnv(func(k string) string { return c.env[k] })
		if (err == nil) != c.ok {
			t.Errorf("%s: err = %v", name, err)
		}
		if err != nil && (!strings.Contains(err.Error(), "MEMORYCARD_EMBED_PROVIDER") || strings.Contains(err.Error(), "openai.com")) {
			t.Errorf("%s: %q must name the variable and not the URL", name, err)
		}
	}
}
