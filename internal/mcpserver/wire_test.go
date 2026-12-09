package mcpserver

import (
	"encoding/json"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

const modern = "2026-07-28"

var toolName = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,128}$`)

func strs(v any) []string {
	var out []string
	l, _ := v.([]any)
	for _, x := range l {
		s, _ := x.(string)
		out = append(out, s)
	}
	return out
}

func has(l []string, s string) bool {
	for _, x := range l {
		if x == s {
			return true
		}
	}
	return false
}

func toolNames(t *testing.T, r map[string]any) []string {
	t.Helper()
	var names []string
	tools, _ := r["tools"].([]any)
	for _, x := range tools {
		names = append(names, x.(map[string]any)["name"].(string))
	}
	return names
}

// Checks https://modelcontextprotocol.io/specification/2026-07-28/server/discover:
// the result holds resultType, supportedVersions, capabilities, ttlMs and
// cacheScope, and _meta carries the serverInfo.
func TestWireDiscoverResult(t *testing.T) {
	w := newWire(t, nil)
	r := result(t, w.do("server/discover", nil, modernMeta(modern)))
	if r["resultType"] != "complete" {
		t.Errorf("resultType = %v", r["resultType"])
	}
	v := strs(r["supportedVersions"])
	for _, want := range []string{modern, "2025-11-25"} {
		if !has(v, want) {
			t.Errorf("supportedVersions %v lacks %s", v, want)
		}
	}
	if _, ok := r["capabilities"].(map[string]any); !ok {
		t.Errorf("capabilities missing: %v", r["capabilities"])
	}
	if _, ok := r["ttlMs"].(float64); !ok {
		t.Errorf("ttlMs missing: %v", r["ttlMs"])
	}
	if s, _ := r["cacheScope"].(string); s == "" {
		t.Errorf("cacheScope missing")
	}
	meta, _ := r["_meta"].(map[string]any)
	si, _ := meta["io.modelcontextprotocol/serverInfo"].(map[string]any)
	if si["name"] != "memorycard" {
		t.Errorf("_meta serverInfo = %v", meta["io.modelcontextprotocol/serverInfo"])
	}
}

// Checks https://modelcontextprotocol.io/specification/2026-07-28/server/tools
// and .../server/utilities/caching: resultType, caching hints, six tools in a
// deterministic order, valid names, object inputSchema.
func TestWireToolsList(t *testing.T) {
	w := newWire(t, nil)
	r := result(t, w.do("tools/list", nil, modernMeta(modern)))
	if r["resultType"] != "complete" {
		t.Errorf("resultType = %v", r["resultType"])
	}
	if r["ttlMs"] != float64(0) {
		t.Errorf("ttlMs = %v, want 0", r["ttlMs"])
	}
	if r["cacheScope"] != "public" {
		t.Errorf("cacheScope = %v, want public", r["cacheScope"])
	}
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
	again := toolNames(t, result(t, w.do("tools/list", nil, modernMeta(modern))))
	if strings.Join(again, ",") != strings.Join(names, ",") {
		t.Errorf("order changed: %v then %v", names, again)
	}
}

// Checks https://modelcontextprotocol.io/specification/2026-07-28/basic: a
// successful result carries resultType "complete".
func TestWireToolCallSuccess(t *testing.T) {
	w := newWire(t, nil)
	r := result(t, w.do("tools/call", map[string]any{
		"name":      "mem_save",
		"arguments": map[string]any{"title": "t", "body": "b"},
	}, modernMeta(modern)))
	if r["resultType"] != "complete" {
		t.Errorf("resultType = %v", r["resultType"])
	}
	if r["isError"] == true {
		t.Errorf("isError true: %v", r)
	}
}

// Checks https://modelcontextprotocol.io/specification/2026-07-28/server/tools:
// an error from the tool is reported in the result with isError true, not as
// a JSON-RPC error.
func TestWireToolHandlerErrorIsAToolResult(t *testing.T) {
	w := newWire(t, nil)
	resp := w.do("tools/call", map[string]any{
		"name":      "mem_get",
		"arguments": map[string]any{"id": 987654},
	}, modernMeta(modern))
	r := result(t, resp)
	if r["isError"] != true {
		t.Errorf("isError = %v, want true", r["isError"])
	}
	if r["resultType"] != "complete" {
		t.Errorf("resultType = %v", r["resultType"])
	}
}

// Checks https://modelcontextprotocol.io/specification/2026-07-28/server/tools:
// an unknown tool is a JSON-RPC error -32602.
func TestWireUnknownToolIsInvalidParams(t *testing.T) {
	w := newWire(t, nil)
	e := errorOf(t, w.do("tools/call", map[string]any{"name": "nope", "arguments": map[string]any{}}, modernMeta(modern)))
	if e["code"] != float64(-32602) {
		t.Errorf("code = %v, want -32602: %v", e["code"], e)
	}
}

// Checks https://modelcontextprotocol.io/specification/2026-07-28/basic/versioning:
// an unsupported version gets UnsupportedProtocolVersionError (-32022) listing
// the supported versions.
func TestWireUnsupportedVersion(t *testing.T) {
	w := newWire(t, nil)
	e := errorOf(t, w.do("tools/list", nil, modernMeta("1999-01-01")))
	if e["code"] != float64(-32022) {
		t.Fatalf("code = %v, want -32022: %v", e["code"], e)
	}
	data, _ := e["data"].(map[string]any)
	sup := strs(data["supported"])
	for _, want := range []string{modern, "2025-11-25"} {
		if !has(sup, want) {
			t.Errorf("data.supported %v lacks %s", sup, want)
		}
	}
}

// Checks https://modelcontextprotocol.io/specification/2026-07-28/basic: a
// request missing its required _meta is malformed and gets -32602. Finding (a)
// of mcp-spec-2026-07-28-6.
func TestWireMissingMetaIsInvalidParams(t *testing.T) {
	t.Skip("go-sdk v1.9.0 and v1.9.1: a tools/list with no _meta and no initialize gets -32600 (Invalid Request, \"method \\\"tools/list\\\" is invalid during session initialization\") from the legacy initialization gate in ServerSession.handle (mcp/server.go), and validateRequestMeta (mcp/shared.go) treats a missing _meta as a legacy request instead of rejecting it with -32602; see mcp-spec-2026-07-28 U2")
	w := newWire(t, nil)
	e := errorOf(t, w.do("tools/list", nil, nil))
	if e["code"] != float64(-32602) {
		t.Errorf("code = %v, want -32602: %v", e["code"], e)
	}
}

// Checks https://modelcontextprotocol.io/specification/2026-07-28/basic: a
// 2026-07-28 request missing clientCapabilities is malformed and gets -32602.
func TestWireMissingClientCapabilitiesIsInvalidParams(t *testing.T) {
	w := newWire(t, nil)
	e := errorOf(t, w.do("tools/list", nil, map[string]any{"io.modelcontextprotocol/protocolVersion": modern}))
	if e["code"] != float64(-32602) {
		t.Errorf("code = %v, want -32602: %v", e["code"], e)
	}
}

// Checks https://modelcontextprotocol.io/specification/2026-07-28/server/tools:
// the update notice is still appended to a tool result under 2026-07-28.
func TestWireUpdateNoticeAppended(t *testing.T) {
	exe := filepath.Join(t.TempDir(), "memorycard")
	start := time.Now().Add(-time.Hour)
	fakeBinary(t, exe, "0.4.0", start)
	w := newWire(t, newUpdateNotice(exe, "0.4.0", ""))
	call := func() string {
		r := result(t, w.do("tools/call", map[string]any{"name": "mem_context", "arguments": map[string]any{}}, modernMeta(modern)))
		var sb strings.Builder
		for _, c := range r["content"].([]any) {
			s, _ := c.(map[string]any)["text"].(string)
			sb.WriteString(s)
		}
		return sb.String()
	}
	if out := call(); strings.Contains(out, "newer binary") {
		t.Fatalf("notice before any install:\n%s", out)
	}
	fakeBinary(t, exe, "0.5.0", start.Add(time.Minute))
	if out := call(); !strings.Contains(out, "a newer binary is installed (0.4.0 → 0.5.0)") {
		t.Errorf("notice missing:\n%s", out)
	}
}

// Checks https://modelcontextprotocol.io/specification/2026-07-28/server/tools:
// a tool's input follows its inputSchema, where `id` is "type": "integer", and
// JSON writes the integer 1 also as 1.0 or 1e0. go-sdk v1.9.0 accepted those in
// validation and then failed to unmarshal them into int64 (fixed in v1.9.1).
func TestWireIntegerArgumentInFractionalForm(t *testing.T) {
	w := newWire(t, nil)
	result(t, w.do("tools/call", map[string]any{
		"name":      "mem_save",
		"arguments": map[string]any{"title": "t", "body": "b"},
	}, modernMeta(modern)))
	for _, lit := range []string{"1.0", "1e0"} {
		r := result(t, w.do("tools/call", map[string]any{
			"name":      "mem_get",
			"arguments": map[string]any{"id": json.Number(lit)},
		}, modernMeta(modern)))
		if r["isError"] == true {
			t.Errorf("mem_get with id %s: isError true: %v", lit, r)
		}
	}
}
