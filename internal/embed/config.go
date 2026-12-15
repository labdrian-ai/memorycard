package embed

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"sort"
	"strconv"
	"strings"
)

// Config says which embedding provider and model to use. Resolve it with
// ConfigFromEnv; build the embedder with New.
type Config struct {
	Provider string
	Model    string
	URL      string
	APIKey   string
	Dim      int // 0 means the provider's default
}

// provider holds what one provider contributes: its defaults and its
// constructor. A new provider is one file and one entry in registry.
type provider struct {
	defaultModel string
	defaultURL   string
	keyEnv       string // the provider's own key variable; empty when no key is used
	remote       bool   // text goes to a hosted service unless the URL is loopback
	build        func(Config) (Embedder, error)
}

var registry = map[string]provider{
	"ollama": {
		defaultModel: DefaultModel,
		defaultURL:   DefaultOllamaURL,
		build: func(c Config) (Embedder, error) {
			return NewOllama(c.URL, c.Model), nil
		},
	},
	"openai": {
		defaultModel: "text-embedding-3-small",
		defaultURL:   "https://api.openai.com/v1",
		keyEnv:       "OPENAI_API_KEY",
		remote:       true,
		build:        newOpenAI,
	},
	"gemini": {
		defaultModel: "gemini-embedding-2",
		defaultURL:   "https://generativelanguage.googleapis.com/v1beta",
		keyEnv:       "GEMINI_API_KEY",
		remote:       true,
		build:        newGemini,
	},
}

// ConfigFromEnv resolves the configuration from the environment. It returns
// nil, nil when MEMORYCARD_EMBED is "off", before any validation. Error
// messages name the variable to fix and never hold the key or the URL.
func ConfigFromEnv(getenv func(string) string) (*Config, error) {
	if getenv("MEMORYCARD_EMBED") == "off" {
		return nil, nil
	}
	name := strings.TrimSpace(getenv("MEMORYCARD_EMBED_PROVIDER"))
	if name == "" {
		// ollama is never treated as hosted, so another machine's URL must not
		// fall to it by default: a hosted service whose provider was forgotten
		// would get every text, neither redacted nor held.
		if u := getenv("MEMORYCARD_EMBED_URL"); u != "" && remoteURL(u) {
			return nil, errors.New("MEMORYCARD_EMBED_URL names another machine: set MEMORYCARD_EMBED_PROVIDER to ollama, openai or gemini")
		}
		name = "ollama"
	}
	p, ok := registry[name]
	if !ok {
		return nil, errors.New("MEMORYCARD_EMBED_PROVIDER is unknown: use ollama, openai or gemini")
	}
	c := &Config{Provider: name, Model: getenv("MEMORYCARD_EMBED_MODEL"), URL: getenv("MEMORYCARD_EMBED_URL")}
	if c.Model == "" {
		c.Model = p.defaultModel
	}
	if c.URL == "" && name == "ollama" {
		c.URL = getenv("MEMORYCARD_OLLAMA_URL")
	}
	if c.URL == "" {
		c.URL = p.defaultURL
	}

	if d := strings.TrimSpace(getenv("MEMORYCARD_EMBED_DIM")); d != "" {
		if name == "ollama" {
			return nil, errors.New("MEMORYCARD_EMBED_DIM applies to openai and gemini only: unset it for ollama")
		}
		n, err := strconv.Atoi(d)
		if err != nil || n <= 0 {
			return nil, errors.New("MEMORYCARD_EMBED_DIM must be a positive integer")
		}
		c.Dim = n
	}
	if name == "gemini" && c.Model == "gemini-embedding-001" {
		return nil, errors.New("MEMORYCARD_EMBED_MODEL gemini-embedding-001 is not supported: use gemini-embedding-2")
	}
	if name == "ollama" {
		return c, nil
	}

	if u, err := url.Parse(c.URL); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" {
		return nil, errors.New("MEMORYCARD_EMBED_URL must be an http or https URL with a host")
	}
	c.APIKey = strings.TrimSpace(getenv("MEMORYCARD_EMBED_API_KEY"))
	atDefault := strings.TrimRight(c.URL, "/") == p.defaultURL
	if c.APIKey == "" && atDefault {
		c.APIKey = strings.TrimSpace(getenv(p.keyEnv))
	}
	if c.APIKey == "" && atDefault {
		return nil, fmt.Errorf("an API key is required for %s: set MEMORYCARD_EMBED_API_KEY (or %s)", name, p.keyEnv)
	}
	return c, nil
}

// Hosted reports whether memory text leaves the machine for a hosted
// service: provider openai or gemini, unless the URL host is a loopback
// address. ollama is never hosted, whatever its URL.
func (c Config) Hosted() bool {
	if !registry[c.Provider].remote {
		return false
	}
	return remoteURL(c.URL)
}

// remoteURL reports whether the URL is not a loopback address.
func remoteURL(rawURL string) bool {
	u, err := url.Parse(rawURL)
	if err != nil {
		return true
	}
	host := u.Hostname()
	if strings.EqualFold(host, "localhost") {
		return false
	}
	ip := net.ParseIP(host)
	return ip == nil || !ip.IsLoopback()
}

// HostedPrefixes are the prefixes of the stored model names of the providers
// that may send text to a hosted service ("openai:", "gemini:"), taken from
// the registry. A vector stored under such a name counts as made by a hosted
// service, also when a loopback server made it.
func HostedPrefixes() []string {
	var out []string
	for name, p := range registry {
		if p.remote {
			out = append(out, name+":")
		}
	}
	sort.Strings(out)
	return out
}

// Identity is the model name stored with vectors: the bare model for ollama,
// "<provider>:<model>" for the others, plus "@<dim>" when a dimension is set.
func (c Config) Identity() string {
	if c.Provider == "ollama" {
		return c.Model
	}
	id := c.Provider + ":" + c.Model
	if c.Dim > 0 {
		id += "@" + strconv.Itoa(c.Dim)
	}
	return id
}

// New builds the embedder for the configuration.
func (c Config) New() (Embedder, error) {
	p, ok := registry[c.Provider]
	if !ok {
		return nil, fmt.Errorf("unknown embedding provider %q", c.Provider)
	}
	return p.build(c)
}
