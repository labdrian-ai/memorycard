package mcpserver

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"path/filepath"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/labdrian-ai/memorycard/internal/memory"
	"github.com/labdrian-ai/memorycard/internal/store"
)

// wire drives a server from newServer with raw JSON-RPC lines over a pipe
// pair, so a test checks the bytes a client would see.
type wire struct {
	t      *testing.T
	in     io.Writer
	out    *bufio.Reader
	nextID int
}

// newWire starts a server on a temp store with the given update notice.
func newWire(t *testing.T, n *updateNotice) *wire {
	t.Helper()
	db, err := store.Open(filepath.Join(t.TempDir(), "memory.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	cr, sw := io.Pipe() // server writes, client reads
	sr, cw := io.Pipe() // client writes, server reads
	ctx, cancel := context.WithCancel(context.Background())
	ss, err := newServer(memory.New(db), "p", n).Connect(ctx, &mcp.IOTransport{Reader: sr, Writer: sw}, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = cw.Close()
		_ = cr.Close()
		cancel()
		_ = ss.Close()
	})
	return &wire{t: t, in: cw, out: bufio.NewReader(cr)}
}

// modernMeta is the _meta every 2026-07-28 request carries.
func modernMeta(version string) map[string]any {
	return map[string]any{
		"io.modelcontextprotocol/protocolVersion":    version,
		"io.modelcontextprotocol/clientInfo":         map[string]any{"name": "wire-test", "version": "v0"},
		"io.modelcontextprotocol/clientCapabilities": map[string]any{},
	}
}

// do sends one request line and returns the raw response object.
// params may be nil; meta, when non-nil, is placed in params._meta.
func (w *wire) do(method string, params map[string]any, meta map[string]any) map[string]any {
	w.t.Helper()
	w.nextID++
	p := map[string]any{}
	for k, v := range params {
		p[k] = v
	}
	if meta != nil {
		p["_meta"] = meta
	}
	line, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": w.nextID, "method": method, "params": p})
	if err != nil {
		w.t.Fatal(err)
	}
	if _, err := w.in.Write(append(line, '\n')); err != nil {
		w.t.Fatal(err)
	}
	raw, err := w.out.ReadBytes('\n')
	if err != nil {
		w.t.Fatalf("read response to %s: %v", method, err)
	}
	var resp map[string]any
	if err := json.Unmarshal(raw, &resp); err != nil {
		w.t.Fatalf("response to %s is not JSON: %v\n%s", method, err, raw)
	}
	w.t.Logf("%s -> %s", method, raw)
	return resp
}

// result returns the result object of a successful response.
func result(t *testing.T, resp map[string]any) map[string]any {
	t.Helper()
	if e, ok := resp["error"]; ok {
		t.Fatalf("JSON-RPC error: %v", e)
	}
	r, ok := resp["result"].(map[string]any)
	if !ok {
		t.Fatalf("no result object: %v", resp)
	}
	return r
}

// errorOf returns the error object of a failed response.
func errorOf(t *testing.T, resp map[string]any) map[string]any {
	t.Helper()
	e, ok := resp["error"].(map[string]any)
	if !ok {
		t.Fatalf("no error object: %v", resp)
	}
	return e
}
