package mcpserver

import "testing"

// checkCaps asserts the declared capabilities hold tools without listChanged
// and no logging.
func checkCaps(t *testing.T, caps map[string]any) {
	t.Helper()
	if _, ok := caps["logging"]; ok {
		t.Errorf("capabilities declare logging: %v", caps)
	}
	tools, ok := caps["tools"].(map[string]any)
	if !ok {
		t.Fatalf("capabilities lack tools: %v", caps)
	}
	if lc, _ := tools["listChanged"].(bool); lc {
		t.Errorf("tools.listChanged is true: %v", tools)
	}
}

// Checks https://modelcontextprotocol.io/specification/2026-07-28/server/utilities/logging
// (deprecated, not adopted) and .../server/tools (listChanged is optional and
// the tool list is static): server/discover declares tools only.
func TestWireDiscoverCapabilities(t *testing.T) {
	w := newWire(t, nil)
	r := result(t, w.do("server/discover", nil, modernMeta(modern)))
	caps, ok := r["capabilities"].(map[string]any)
	if !ok {
		t.Fatalf("capabilities missing: %v", r)
	}
	checkCaps(t, caps)
}

// Checks https://modelcontextprotocol.io/specification/2026-07-28/server/utilities/logging
// and .../server/tools: initialize under 2025-11-25 declares tools only.
func TestWireInitializeCapabilities(t *testing.T) {
	w := newWire(t, nil)
	r := result(t, w.do("initialize", map[string]any{
		"protocolVersion": "2025-11-25",
		"clientInfo":      map[string]any{"name": "wire-test", "version": "v0"},
		"capabilities":    map[string]any{},
	}, nil))
	caps, ok := r["capabilities"].(map[string]any)
	if !ok {
		t.Fatalf("capabilities missing: %v", r)
	}
	checkCaps(t, caps)
}
