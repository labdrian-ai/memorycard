package embed

// DefaultModel is the embedding model memorycard is measured with.
const DefaultModel = "bge-m3"

// FromEnv builds the embedder described by the environment, or nil, nil when
// MEMORYCARD_EMBED is "off". An invalid configuration is an error.
func FromEnv(getenv func(string) string) (Embedder, error) {
	c, err := ConfigFromEnv(getenv)
	if err != nil || c == nil {
		return nil, err
	}
	e, err := c.New()
	if err != nil {
		return nil, err
	}
	return e, nil
}
