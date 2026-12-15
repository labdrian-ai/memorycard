package embed

import "testing"

func TestHostIsOnlyTheHostAndPortOfAHostedURL(t *testing.T) {
	for _, provider := range []string{"openai", "gemini"} {
		e, err := Config{Provider: provider, Model: "m", URL: "https://user:SECRETPASS@API.Example.com:8443/v1/deep?key=SECRETQUERY", APIKey: "k"}.New()
		if err != nil {
			t.Fatal(err)
		}
		for name, emb := range map[string]Embedder{"plain": e, "wrapped": WithRetry(e, nil)} {
			if got := Host(emb); got != "api.example.com:8443" {
				t.Errorf("%s %s: Host = %q, want api.example.com:8443", provider, name, got)
			}
		}
	}
}

func TestHostIsEmptyWhenNotHosted(t *testing.T) {
	for _, c := range []Config{
		{Provider: "openai", Model: "m", URL: "http://127.0.0.1:9/v1"},
		{Provider: "ollama", Model: "bge-m3", URL: "https://remote.example"},
	} {
		e, err := c.New()
		if err != nil {
			t.Fatal(err)
		}
		if got := Host(e); got != "" {
			t.Errorf("%s at %s: Host = %q, want empty", c.Provider, c.URL, got)
		}
	}
	if Host(nil) != "" {
		t.Error("Host(nil) is not empty")
	}
}
