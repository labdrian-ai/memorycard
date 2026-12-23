package embed

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestOllamaSendsOneTextPerRequest(t *testing.T) {
	var sent []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/embed" || r.Method != http.MethodPost {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		}
		var got struct {
			Model string   `json:"model"`
			Input []string `json:"input"`
		}
		json.NewDecoder(r.Body).Decode(&got)
		if got.Model != "bge-m3" || len(got.Input) != 1 {
			t.Errorf("request body = %+v, want one text", got)
		}
		sent = append(sent, got.Input...)
		json.NewEncoder(w).Encode(map[string]any{"embeddings": [][]float32{{float32(len(sent)), 7}}})
	}))
	defer srv.Close()

	o := NewOllama(srv.URL, "bge-m3")
	vecs, err := o.Embed(context.Background(), []string{"a", "b", "c"}, KindDocument)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(sent, "") != "abc" {
		t.Errorf("sent %q, want a, b, c in order", sent)
	}
	if len(vecs) != 3 || vecs[0][0] != 1 || vecs[1][0] != 2 || vecs[2][0] != 3 {
		t.Errorf("vectors = %v, want one per text in order", vecs)
	}
	if o.Model() != "bge-m3" {
		t.Errorf("Model() = %q", o.Model())
	}
}

func TestOllamaFailureInTheMiddleKeepsTheFirstOnes(t *testing.T) {
	n := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if n++; n == 2 {
			http.Error(w, "boom", http.StatusInternalServerError)
			return
		}
		json.NewEncoder(w).Encode(map[string]any{"embeddings": [][]float32{{float32(n)}}})
	}))
	defer srv.Close()
	vecs, err := NewOllama(srv.URL, "m").Embed(context.Background(), []string{"a", "b", "c"}, KindDocument)
	if !errors.Is(err, ErrUnavailable) || len(vecs) != 1 || vecs[0][0] != 1 {
		t.Errorf("vecs = %v, err = %v, want the first one and ErrUnavailable", vecs, err)
	}
	if n != 2 {
		t.Errorf("%d requests, want it to stop at the failure", n)
	}
}

func TestOllamaLimitsAQueryAndNotADocument(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Read the body, so the server notices a client that goes away.
		io.Copy(io.Discard, r.Body)
		select {
		case <-r.Context().Done():
			return
		case <-time.After(300 * time.Millisecond):
		}
		json.NewEncoder(w).Encode(map[string]any{"embeddings": [][]float32{{1}}})
	}))
	defer srv.Close()
	o := NewOllama(srv.URL, "m")
	if o.queryTimeout != 15*time.Second || o.HTTP.Timeout != 60*time.Second {
		t.Errorf("default timeouts: query %v, request %v", o.queryTimeout, o.HTTP.Timeout)
	}
	o.queryTimeout = 50 * time.Millisecond
	if _, err := o.Embed(context.Background(), []string{"q"}, KindQuery); !errors.Is(err, ErrUnavailable) {
		t.Errorf("slow query: err = %v, want ErrUnavailable", err)
	}
	if _, err := o.Embed(context.Background(), []string{"d"}, KindDocument); err != nil {
		t.Errorf("slow document: err = %v, want it to wait", err)
	}
}

func TestOllamaAppliesKindPrefixes(t *testing.T) {
	var got struct{ Input []string }
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewDecoder(r.Body).Decode(&got)
		json.NewEncoder(w).Encode(map[string]any{"embeddings": [][]float32{{1}}})
	}))
	defer srv.Close()

	o := NewOllama(srv.URL, "nomic-embed-text")
	o.DocPrefix, o.QueryPrefix = "search_document: ", "search_query: "
	o.Embed(context.Background(), []string{"x"}, KindQuery)
	if got.Input[0] != "search_query: x" {
		t.Errorf("query input = %q", got.Input[0])
	}
	o.Embed(context.Background(), []string{"x"}, KindDocument)
	if got.Input[0] != "search_document: x" {
		t.Errorf("document input = %q", got.Input[0])
	}
}

func TestOllamaUnavailable(t *testing.T) {
	down := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	url := down.URL
	down.Close() // nothing listens any more
	if _, err := NewOllama(url, "m").Embed(context.Background(), []string{"a"}, KindQuery); !errors.Is(err, ErrUnavailable) {
		t.Errorf("connection refused: err = %v, want ErrUnavailable", err)
	}

	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"error":"model not found"}`, http.StatusNotFound)
	}))
	defer bad.Close()
	if _, err := NewOllama(bad.URL, "m").Embed(context.Background(), []string{"a"}, KindQuery); !errors.Is(err, ErrUnavailable) {
		t.Errorf("HTTP 404: err = %v, want ErrUnavailable", err)
	}

	short := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{"embeddings": [][]float32{{1}, {2}}})
	}))
	defer short.Close()
	if _, err := NewOllama(short.URL, "m").Embed(context.Background(), []string{"a"}, KindQuery); err == nil {
		t.Error("mismatched embedding count must be an error")
	}
}
