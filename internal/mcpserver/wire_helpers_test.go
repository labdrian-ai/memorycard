package mcpserver

import (
	"bufio"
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

// wire drives a server from newServer with raw JSON-RPC lines over a pipe
// pair, so a test checks the bytes a client would see.
type wire struct {
	t      *testing.T
	in     io.Writer
	lines  chan string
	nextID int
}

// readTimeout bounds every wait for a line, so a missing reply fails the test.
const readTimeout = 5 * time.Second

// quietWindow is how long assertSilent waits for a line that must not come.
const quietWindow = 200 * time.Millisecond

// pump reads r line by line into a channel and closes it at EOF or error.
func pump(r io.Reader) chan string {
	ch := make(chan string, 64)
	go func() {
		defer close(ch)
		br := bufio.NewReader(r)
		for {
			l, err := br.ReadString('\n')
			if l != "" {
				ch <- l
			}
			if err != nil {
				return
			}
		}
	}()
	return ch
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
	return &wire{t: t, in: cw, lines: pump(cr)}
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
	w.send(w.nextID, method, p)
	return w.readResponse(method)
}

// readLine returns the next raw line from the server, failing the test if none
// arrives within readTimeout or the stream ends.
func (w *wire) readLine(what string) []byte {
	w.t.Helper()
	select {
	case l, ok := <-w.lines:
		if !ok {
			w.t.Fatalf("stream ended while waiting for %s", what)
		}
		w.t.Logf("%s -> %s", what, l)
		return []byte(l)
	case <-time.After(readTimeout):
		w.t.Fatalf("no line within %v while waiting for %s", readTimeout, what)
	}
	return nil
}

// readResponse reads one line and decodes it as a JSON object.
func (w *wire) readResponse(what string) map[string]any {
	w.t.Helper()
	raw := w.readLine(what)
	var resp map[string]any
	if err := json.Unmarshal(raw, &resp); err != nil {
		w.t.Fatalf("response to %s is not JSON: %v\n%s", what, err, raw)
	}
	return resp
}

// send writes a request line with the given id without reading a reply.
func (w *wire) send(id any, method string, params map[string]any) {
	w.t.Helper()
	w.writeJSON(map[string]any{"jsonrpc": "2.0", "id": id, "method": method, "params": params})
}

func (w *wire) writeJSON(v map[string]any) {
	w.t.Helper()
	line, err := json.Marshal(v)
	if err != nil {
		w.t.Fatal(err)
	}
	if _, err := w.in.Write(append(line, '\n')); err != nil {
		w.t.Fatal(err)
	}
}

// assertSilent fails if any line arrives within quietWindow.
func (w *wire) assertSilent(what string) {
	w.t.Helper()
	select {
	case l, ok := <-w.lines:
		if ok {
			w.t.Fatalf("unexpected line %s: %s", what, l)
		}
	case <-time.After(quietWindow):
	}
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
