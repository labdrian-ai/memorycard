package mcpserver

import (
	"context"
	"encoding/json"
	"io"
	"path/filepath"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/labdrian-ai/memorycard/internal/memory"
	"github.com/labdrian-ai/memorycard/internal/store"
)

// Checks https://modelcontextprotocol.io/specification/2026-07-28/basic/transports/stdio:
// servers "SHOULD exit promptly when their standard input is closed", so Run
// returns soon after the client closes its write end.
func TestWireRunReturnsOnInputClose(t *testing.T) {
	db, err := store.Open(filepath.Join(t.TempDir(), "memory.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	cr, sw := io.Pipe()
	sr, cw := io.Pipe()
	t.Cleanup(func() { _ = cr.Close(); _ = cw.Close() })
	done := make(chan error, 1)
	go func() {
		done <- newServer(memory.New(db), "p", nil).Run(context.Background(), &mcp.IOTransport{Reader: sr, Writer: sw})
	}()
	w := &wire{t: t, in: cw, lines: pump(cr)}
	result(t, w.do("server/discover", nil, modernMeta(modern)))
	if err := cw.Close(); err != nil {
		t.Fatal(err)
	}
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("Run did not return within 3s of the client closing its input")
	}
}

// Checks https://modelcontextprotocol.io/specification/2026-07-28/basic/transports/stdio:
// after a cancellation the server "MUST NOT send any further messages for it".
// At most one reply to the call may arrive before the barrier reply, and nothing
// after it.
func TestWireNoMessageAfterCancellation(t *testing.T) {
	w := newWire(t, nil)
	const callID = 100
	w.send(callID, "tools/call", map[string]any{
		"name":      "mem_search",
		"arguments": map[string]any{"query": "canary"},
		"_meta":     modernMeta(modern),
	})
	w.notify("notifications/cancelled", map[string]any{"requestId": callID, "reason": "test"})
	const pingID = 101
	w.send(pingID, "server/discover", map[string]any{"_meta": modernMeta(modern)}) // 2026-07-28 has no ping: the server answers it -32601

	forCall := 0
	for {
		resp := w.readResponse("barrier reply")
		id, _ := resp["id"].(float64)
		if int(id) == pingID {
			if _, ok := resp["error"]; ok {
				t.Fatalf("barrier request failed: %v", resp)
			}
			break
		}
		if int(id) != callID {
			t.Fatalf("unexpected message before barrier reply: %v", resp)
		}
		forCall++
	}
	if forCall > 1 {
		t.Errorf("%d messages for the cancelled call, want at most 1", forCall)
	}
	w.assertSilent("after the barrier reply")
}

// Checks https://modelcontextprotocol.io/specification/2026-07-28/server/utilities/logging:
// the server "MUST NOT emit notifications/message" for a request that does not
// include a logLevel, and memorycard emits none.
func TestWireNoLogNotifications(t *testing.T) {
	w := newWire(t, nil)
	meta := modernMeta(modern)
	var lines [][]byte
	step := func(method string, params map[string]any) {
		w.nextID++
		p := map[string]any{"_meta": meta}
		for k, v := range params {
			p[k] = v
		}
		w.send(w.nextID, method, p)
		for {
			raw := w.readLine(method)
			lines = append(lines, raw)
			var m map[string]any
			if err := json.Unmarshal(raw, &m); err != nil {
				t.Fatalf("not JSON: %s", raw)
			}
			if id, ok := m["id"].(float64); ok && int(id) == w.nextID {
				return
			}
		}
	}
	step("server/discover", nil)
	step("tools/list", nil)
	step("tools/call", map[string]any{"name": "mem_save", "arguments": map[string]any{"title": "t", "body": "b"}})
	step("tools/call", map[string]any{"name": "mem_get", "arguments": map[string]any{"id": 987654}})
	for _, raw := range lines {
		var m map[string]any
		_ = json.Unmarshal(raw, &m)
		if m["method"] == "notifications/message" {
			t.Errorf("notifications/message emitted: %s", raw)
		}
	}
	w.assertSilent("after the last reply")
}
