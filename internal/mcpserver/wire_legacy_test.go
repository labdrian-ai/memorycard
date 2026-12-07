package mcpserver

import (
	"encoding/json"
	"testing"
)

const legacy = "2025-11-25"

// notify writes one notification line (no id) and reads no reply, because a
// notification gets no response.
func (w *wire) notify(method string, params map[string]any) {
	w.t.Helper()
	line, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "method": method, "params": params})
	if err != nil {
		w.t.Fatal(err)
	}
	if _, err := w.in.Write(append(line, '\n')); err != nil {
		w.t.Fatal(err)
	}
}

// legacyWire starts a server and completes the 2025-11-25 handshake.
func legacyWire(t *testing.T) *wire {
	t.Helper()
	w := newWire(t, nil)
	r := result(t, w.do("initialize", map[string]any{
		"protocolVersion": legacy,
		"capabilities":    map[string]any{},
		"clientInfo":      map[string]any{"name": "wire-test", "version": "v0"},
	}, nil))
	if r["protocolVersion"] != legacy {
		t.Fatalf("protocolVersion = %v", r["protocolVersion"])
	}
	w.notify("notifications/initialized", map[string]any{})
	return w
}

// Checks https://modelcontextprotocol.io/specification/2025-11-25/basic/lifecycle:
// initialize with 2025-11-25 is answered with the same version, serverInfo and
// a capabilities object with tools; notifications/initialized then completes
// the handshake and gets no response.
func TestWireLegacyInitialize(t *testing.T) {
	w := newWire(t, nil)
	r := result(t, w.do("initialize", map[string]any{
		"protocolVersion": legacy,
		"capabilities":    map[string]any{},
		"clientInfo":      map[string]any{"name": "wire-test", "version": "v0"},
	}, nil))
	if r["protocolVersion"] != legacy {
		t.Errorf("protocolVersion = %v, want %s", r["protocolVersion"], legacy)
	}
	si, _ := r["serverInfo"].(map[string]any)
	if si["name"] != "memorycard" {
		t.Errorf("serverInfo = %v", r["serverInfo"])
	}
	caps, ok := r["capabilities"].(map[string]any)
	if !ok {
		t.Fatalf("capabilities missing: %v", r["capabilities"])
	}
	if _, ok := caps["tools"].(map[string]any); !ok {
		t.Errorf("capabilities.tools missing: %v", caps)
	}
	w.notify("notifications/initialized", map[string]any{})
	// The next request is answered, so the notification produced no reply line.
	if id := w.do("ping", nil, nil)["id"]; id != float64(w.nextID) {
		t.Errorf("reply id = %v, want %d", id, w.nextID)
	}
}

// Checks https://modelcontextprotocol.io/specification/2025-11-25/server/tools:
// tools/list after initialize (no _meta) returns six tools with valid names
// and an object inputSchema.
func TestWireLegacyToolsList(t *testing.T) {
	w := legacyWire(t)
	r := result(t, w.do("tools/list", nil, nil))
	names := toolNames(t, r)
	if len(names) != 6 {
		t.Errorf("%d tools: %v", len(names), names)
	}
	for _, n := range names {
		if !toolName.MatchString(n) {
			t.Errorf("tool name %q is invalid", n)
		}
	}
	for _, x := range r["tools"].([]any) {
		tool := x.(map[string]any)
		s, ok := tool["inputSchema"].(map[string]any)
		if !ok || s["type"] != "object" {
			t.Errorf("%v inputSchema = %v", tool["name"], tool["inputSchema"])
		}
	}
}

// Checks https://modelcontextprotocol.io/specification/2025-11-25/server/tools:
// a successful tools/call returns a result without isError.
func TestWireLegacyToolCallSuccess(t *testing.T) {
	w := legacyWire(t)
	r := result(t, w.do("tools/call", map[string]any{
		"name":      "mem_save",
		"arguments": map[string]any{"title": "t", "body": "b"},
	}, nil))
	if r["isError"] == true {
		t.Errorf("isError true: %v", r)
	}
}

// Checks https://modelcontextprotocol.io/specification/2025-11-25/server/tools
// (Error Handling): an error from the tool is a result with isError true, not a
// JSON-RPC error.
func TestWireLegacyToolHandlerErrorIsAToolResult(t *testing.T) {
	w := legacyWire(t)
	r := result(t, w.do("tools/call", map[string]any{
		"name":      "mem_get",
		"arguments": map[string]any{"id": 987654},
	}, nil))
	if r["isError"] != true {
		t.Errorf("isError = %v, want true", r["isError"])
	}
}

// Checks https://modelcontextprotocol.io/specification/2025-11-25/server/tools
// (Error Handling, example "Unknown tool"): an unknown tool is a JSON-RPC
// protocol error with code -32602.
func TestWireLegacyUnknownToolIsInvalidParams(t *testing.T) {
	w := legacyWire(t)
	e := errorOf(t, w.do("tools/call", map[string]any{"name": "nope", "arguments": map[string]any{}}, nil))
	if e["code"] != float64(-32602) {
		t.Errorf("code = %v, want -32602: %v", e["code"], e)
	}
}
