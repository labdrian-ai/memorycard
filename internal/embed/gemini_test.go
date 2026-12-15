package embed

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func geminiFor(t *testing.T, url, key string, dim int) *Gemini {
	t.Helper()
	e, err := Config{Provider: "gemini", Model: "gemini-embedding-2", URL: url, APIKey: key, Dim: dim}.New()
	if err != nil {
		t.Fatal(err)
	}
	return e.(*Gemini)
}

type gmReq struct {
	Requests []struct {
		Model   string `json:"model"`
		Content struct {
			Parts []struct {
				Text string `json:"text"`
			} `json:"parts"`
		} `json:"content"`
		EmbedContentConfig *struct {
			OutputDimensionality *int `json:"outputDimensionality"`
		} `json:"embedContentConfig"`
	} `json:"requests"`
}

type gmSeen struct {
	reqs  []gmReq
	raws  []string
	auths []string
	paths []string
	query []string
}

// gemEcho answers every request with one vector per entry, vector[0] = the
// number ending the text; its length is the requested dimension, else 2.
func gemEcho(t *testing.T, seen *gmSeen) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("unexpected method %s", r.Method)
		}
		raw, _ := io.ReadAll(r.Body)
		var q gmReq
		json.Unmarshal(raw, &q)
		seen.reqs = append(seen.reqs, q)
		seen.raws = append(seen.raws, string(raw))
		seen.auths = append(seen.auths, r.Header.Get("x-goog-api-key"))
		seen.paths = append(seen.paths, r.URL.EscapedPath())
		seen.query = append(seen.query, r.URL.RawQuery)
		var embs []map[string]any
		for _, e := range q.Requests {
			var n int
			text := e.Content.Parts[0].Text
			fmt.Sscan(text[strings.LastIndex(text, " ")+1:], &n)
			size := 2
			if e.EmbedContentConfig != nil {
				size = *e.EmbedContentConfig.OutputDimensionality
			}
			v := make([]float32, size)
			v[0] = float32(n)
			embs = append(embs, map[string]any{"values": v})
		}
		json.NewEncoder(w).Encode(map[string]any{"embeddings": embs})
	}))
}

func TestGeminiRequestShape(t *testing.T) {
	var seen gmSeen
	srv := gemEcho(t, &seen)
	defer srv.Close()

	g := geminiFor(t, srv.URL+"//", testKey, 256)
	if g.Model() != "gemini:gemini-embedding-2@256" {
		t.Errorf("Model = %q", g.Model())
	}
	vecs, err := g.Embed(context.Background(), []string{"1", "2"}, KindDocument)
	if err != nil {
		t.Fatal(err)
	}
	if len(vecs[0]) != 256 {
		t.Errorf("vector length %d", len(vecs[0]))
	}
	if seen.paths[0] != "/models/gemini-embedding-2:batchEmbedContents" || seen.query[0] != "" {
		t.Errorf("path %q query %q", seen.paths[0], seen.query[0])
	}
	if seen.auths[0] != testKey {
		t.Errorf("x-goog-api-key = %q", seen.auths[0])
	}
	q := seen.reqs[0]
	if len(q.Requests) != 2 {
		t.Fatalf("%d entries, want one per text", len(q.Requests))
	}
	for i, e := range q.Requests {
		if e.Model != "models/gemini-embedding-2" || len(e.Content.Parts) != 1 || e.EmbedContentConfig == nil || *e.EmbedContentConfig.OutputDimensionality != 256 {
			t.Errorf("entry %d = %+v", i, e)
		}
	}
	if strings.Contains(seen.raws[0], "taskType") || strings.Contains(seen.raws[0], testKey) {
		t.Errorf("body = %s", seen.raws[0])
	}

	// No key, no dimension: no header and no embedContentConfig.
	seen = gmSeen{}
	g = geminiFor(t, srv.URL, "", 0)
	if g.Model() != "gemini:gemini-embedding-2" {
		t.Errorf("Model = %q", g.Model())
	}
	if _, err := g.Embed(context.Background(), []string{"1"}, KindDocument); err != nil {
		t.Fatal(err)
	}
	if seen.auths[0] != "" || strings.Contains(seen.raws[0], "embedContentConfig") {
		t.Errorf("auth %q body %s", seen.auths[0], seen.raws[0])
	}
}

func TestGeminiModelIsPathEscaped(t *testing.T) {
	var seen gmSeen
	srv := gemEcho(t, &seen)
	defer srv.Close()
	e, _ := Config{Provider: "gemini", Model: "a/b?c#d", URL: srv.URL}.New()
	if _, err := e.Embed(context.Background(), []string{"1"}, KindDocument); err != nil {
		t.Fatal(err)
	}
	if seen.paths[0] != "/models/a%2Fb%3Fc%23d:batchEmbedContents" || seen.query[0] != "" {
		t.Errorf("path %q query %q", seen.paths[0], seen.query[0])
	}
	if seen.reqs[0].Requests[0].Model != "models/a/b?c#d" {
		t.Errorf("model = %q", seen.reqs[0].Requests[0].Model)
	}
}

func TestGeminiPrefixOfEachKind(t *testing.T) {
	var seen gmSeen
	srv := gemEcho(t, &seen)
	defer srv.Close()
	g := geminiFor(t, srv.URL, "", 0)
	g.Embed(context.Background(), []string{"7"}, KindQuery)
	g.Embed(context.Background(), []string{"7"}, KindDocument)
	if got := seen.reqs[0].Requests[0].Content.Parts[0].Text; got != "task: search result | query: 7" {
		t.Errorf("query text = %q", got)
	}
	if got := seen.reqs[1].Requests[0].Content.Parts[0].Text; got != "title: none | text: 7" {
		t.Errorf("document text = %q", got)
	}
}

func TestGeminiKeepsOrderAndSplitsInBatchesOf100(t *testing.T) {
	var seen gmSeen
	srv := gemEcho(t, &seen)
	defer srv.Close()
	texts := make([]string, 250)
	for i := range texts {
		texts[i] = fmt.Sprint(i)
	}
	vecs, err := geminiFor(t, srv.URL, "", 0).Embed(context.Background(), texts, KindDocument)
	if err != nil {
		t.Fatal(err)
	}
	if len(seen.reqs) != 3 || len(seen.reqs[0].Requests) != 100 || len(seen.reqs[1].Requests) != 100 || len(seen.reqs[2].Requests) != 50 {
		t.Fatalf("%d requests", len(seen.reqs))
	}
	for i, v := range vecs {
		if int(v[0]) != i {
			t.Fatalf("vector %d = %v", i, v)
		}
	}
}

func TestGeminiBatchFailureFailsAll(t *testing.T) {
	var n atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if n.Add(1) == 2 {
			http.Error(w, "boom", 500)
			return
		}
		var q gmReq
		json.NewDecoder(r.Body).Decode(&q)
		var embs []map[string]any
		for range q.Requests {
			embs = append(embs, map[string]any{"values": []float32{1}})
		}
		json.NewEncoder(w).Encode(map[string]any{"embeddings": embs})
	}))
	defer srv.Close()
	vecs, err := geminiFor(t, srv.URL, "", 0).Embed(context.Background(), make([]string, 150), KindDocument)
	if !errors.Is(err, ErrUnavailable) || vecs != nil {
		t.Errorf("vecs %d err %v", len(vecs), err)
	}
}

func TestGeminiNoTextsNoRequest(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("request for no texts")
	}))
	defer srv.Close()
	vecs, err := geminiFor(t, srv.URL, "", 0).Embed(context.Background(), nil, KindDocument)
	if err != nil || len(vecs) != 0 {
		t.Errorf("vecs %v err %v", vecs, err)
	}
}

func TestGeminiBadDataIsAnError(t *testing.T) {
	v := func(n int) map[string]any { return map[string]any{"values": make([]float32, n)} }
	cases := []struct {
		name string
		dim  int
		embs []map[string]any
	}{
		{"too few", 0, []map[string]any{v(2)}},
		{"too many", 0, []map[string]any{v(2), v(2), v(2)}},
		{"empty vector", 0, []map[string]any{v(2), v(0)}},
		{"missing values", 0, []map[string]any{v(2), {}}},
		{"wrong dimension", 4, []map[string]any{v(4), v(3)}},
		{"all wrong dimension", 4, []map[string]any{v(2), v(2)}},
	}
	for _, c := range cases {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			json.NewEncoder(w).Encode(map[string]any{"embeddings": c.embs})
		}))
		vecs, err := geminiFor(t, srv.URL, "", c.dim).Embed(context.Background(), []string{"a", "b"}, KindDocument)
		srv.Close()
		if err == nil || vecs != nil {
			t.Errorf("%s: vecs %v err %v", c.name, vecs, err)
		}
	}
}

func geminiErr(t *testing.T, url, key string) error {
	t.Helper()
	_, err := geminiFor(t, url, key, 0).Embed(context.Background(), []string{"a"}, KindDocument)
	if err == nil {
		t.Fatal("no error")
	}
	if !errors.Is(err, ErrUnavailable) {
		t.Errorf("%v is not ErrUnavailable", err)
	}
	return err
}

func TestGeminiKeyRefused(t *testing.T) {
	for _, st := range []int{401, 403} {
		srv := failServer(st, nil, `{"error":{"code":"invalid_api_key"}}`)
		err := geminiErr(t, srv.URL, testKey)
		srv.Close()
		if !strings.Contains(err.Error(), "API key was refused") || !strings.Contains(err.Error(), fmt.Sprint(st)) {
			t.Errorf("%d: %v", st, err)
		}
	}
	const rpc400 = `{"error":{"code":400,"status":"INVALID_ARGUMENT","message":"API key not valid","details":[{"@type":"type.googleapis.com/google.rpc.ErrorInfo","reason":"API_KEY_INVALID"}]}}`
	srv := failServer(400, nil, rpc400)
	err := geminiErr(t, srv.URL, testKey)
	srv.Close()
	if !strings.Contains(err.Error(), "API key was refused") || !strings.Contains(err.Error(), "400") || strings.Contains(err.Error(), "API_KEY_INVALID") {
		t.Errorf("400 API_KEY_INVALID: %v", err)
	}
	for _, body := range []string{
		`{"error":{"code":400,"status":"INVALID_ARGUMENT","details":[{"reason":"SOMETHING_ELSE"}]}}`,
		`{"error":{"code":"invalid_argument"}}`,
		`{"error":{"details":"API_KEY_INVALID"}}`,
		``,
	} {
		srv := failServer(400, nil, body)
		err := geminiErr(t, srv.URL, testKey)
		srv.Close()
		if strings.Contains(err.Error(), "refused") || !strings.Contains(err.Error(), "400") {
			t.Errorf("plain 400 %s: %v", body, err)
		}
	}
	// The reason on another status does not say refused.
	srv = failServer(500, nil, rpc400)
	err = geminiErr(t, srv.URL, testKey)
	srv.Close()
	if strings.Contains(err.Error(), "refused") {
		t.Errorf("500: %v", err)
	}
}

func TestGeminiServerErrors(t *testing.T) {
	for _, st := range []int{500, 503, 404} {
		srv := failServer(st, nil, "<html>internal secret details</html>")
		err := geminiErr(t, srv.URL, testKey)
		srv.Close()
		var rl *RateLimitError
		if !strings.Contains(err.Error(), fmt.Sprint(st)) || strings.Contains(err.Error(), "secret details") || errors.As(err, &rl) {
			t.Errorf("%d: %v", st, err)
		}
	}
}

func TestGeminiBadJSON(t *testing.T) {
	srv := failServer(200, nil, `{"embeddings": [SECRETBODY`)
	defer srv.Close()
	err := geminiErr(t, srv.URL, testKey)
	if !strings.Contains(err.Error(), "bad response") || strings.Contains(err.Error(), "SECRETBODY") {
		t.Errorf("%v", err)
	}
}

const (
	rpcPerMinute = `{"error":{"code":429,"status":"RESOURCE_EXHAUSTED","message":"quota","details":[{"@type":"type.googleapis.com/google.rpc.QuotaFailure","violations":[{"quotaId":"EmbedContentRequestsPerMinutePerProjectPerModel"}]},{"@type":"type.googleapis.com/google.rpc.RetryInfo","retryDelay":"34s"}]}}`
	rpcPerDay    = `{"error":{"code":429,"status":"RESOURCE_EXHAUSTED","message":"quota","details":[{"@type":"type.googleapis.com/google.rpc.QuotaFailure","violations":[{"quotaId":"EmbedContentRequestsPerMinute"},{"quotaId":"EmbedContentRequestsPerDayPerProjectPerModel-FreeTier"}]},{"@type":"type.googleapis.com/google.rpc.RetryInfo","retryDelay":"34s"}]}}`
)

func TestGeminiRateLimits(t *testing.T) {
	cases := []struct {
		name    string
		hdr     map[string]string
		body    string
		after   time.Duration
		useless bool
		text    string // what the error text must hold
	}{
		{"code rate_limit_exceeded", nil, `{"error":{"code":"rate_limit_exceeded","message":"m"}}`, 0, false, "rate_limit_exceeded"},
		{"code too_many_requests", nil, `{"error":{"code":"too_many_requests"}}`, 0, false, "too_many_requests"},
		{"code quota_exceeded", nil, `{"error":{"code":"quota_exceeded","message":"m"}}`, 0, true, "quota_exceeded"},
		{"rpc per minute", nil, rpcPerMinute, 34 * time.Second, false, ""},
		{"rpc per day", nil, rpcPerDay, 34 * time.Second, true, ""},
		{"header wins", map[string]string{"Retry-After": "7"}, rpcPerMinute, 7 * time.Second, false, ""},
		{"fractional delay", nil, strings.Replace(rpcPerMinute, "34s", "1.5s", 1), 1500 * time.Millisecond, false, ""},
		{"negative delay", nil, strings.Replace(rpcPerMinute, "34s", "-5s", 1), 0, false, ""},
		{"invalid delay", nil, strings.Replace(rpcPerMinute, "34s", "soon", 1), 0, false, ""},
		{"huge delay", nil, strings.Replace(rpcPerMinute, "34s", "99999999999999999999s", 1), 0, false, ""},
		{"delay without unit", nil, strings.Replace(rpcPerMinute, "34s", "34", 1), 0, false, ""},
		{"delay not a string", nil, strings.Replace(rpcPerMinute, `"34s"`, `34`, 1), 0, false, ""},
		{"malformed detail keeps the code", nil, `{"error":{"code":"quota_exceeded","details":"oops"}}`, 0, true, "quota_exceeded"},
		{"malformed details entries", nil, `{"error":{"code":"rate_limit_exceeded","details":[1,"x",null,{"violations":"no","retryDelay":5},{"violations":[3,{"quotaId":7}]}]}}`, 0, false, "rate_limit_exceeded"},
		{"one bad violation, one PerDay", nil, `{"error":{"details":[{"violations":[3,{"quotaId":"XPerDayY"}]}]}}`, 0, true, ""},
		{"PerDay on a 429 only in violations", nil, `{"error":{"details":[{"reason":"PerDay"}]}}`, 0, false, ""},
		{"code kept with a bad type", nil, `{"error":{"code":"quota_exceeded","type":5,"details":[{"retryDelay":"3s"}]}}`, 3 * time.Second, true, "quota_exceeded"},
		{"no body", nil, ``, 0, false, ""},
	}
	for _, c := range cases {
		srv := failServer(429, c.hdr, c.body)
		err := geminiErr(t, srv.URL, testKey)
		srv.Close()
		var rl *RateLimitError
		if !errors.As(err, &rl) {
			t.Errorf("%s: %v is not a RateLimitError", c.name, err)
			continue
		}
		if rl.RetryAfter != c.after || rl.Useless != c.useless {
			t.Errorf("%s: RetryAfter %v Useless %v, want %v %v", c.name, rl.RetryAfter, rl.Useless, c.after, c.useless)
		}
		if !strings.Contains(err.Error(), "429") || (c.text != "" && !strings.Contains(err.Error(), c.text)) {
			t.Errorf("%s: %v", c.name, err)
		}
	}
}

func TestGeminiRetriesPerMinuteNotPerDay(t *testing.T) {
	for _, c := range []struct {
		body  string
		calls int32
	}{{rpcPerMinute, 2}, {rpcPerDay, 1}, {`{"error":{"code":"quota_exceeded"}}`, 1}} {
		var n atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if n.Add(1) == 1 {
				w.WriteHeader(429)
				w.Write([]byte(c.body))
				return
			}
			json.NewEncoder(w).Encode(map[string]any{"embeddings": []map[string]any{{"values": []float32{1}}}})
		}))
		r := WithRetry(geminiFor(t, srv.URL, "", 0), nil)
		var waits []time.Duration
		r.SetSleep(func(_ context.Context, d time.Duration) error { waits = append(waits, d); return nil })
		_, err := r.Embed(context.Background(), []string{"a"}, KindDocument)
		srv.Close()
		if n.Load() != c.calls || (c.calls == 2) != (err == nil) {
			t.Errorf("%.40s: %d calls, err %v", c.body, n.Load(), err)
		}
		if c.calls == 2 && (len(waits) != 1 || waits[0] < 34*time.Second) {
			t.Errorf("waits %v", waits)
		}
	}
}

func TestGeminiRedirectNotFollowed(t *testing.T) {
	var hits atomic.Int32
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { hits.Add(1) }))
	defer target.Close()
	for _, st := range []int{301, 302, 307, 308} {
		srv := failServer(st, map[string]string{"Location": target.URL + "/x"}, "")
		err := geminiErr(t, srv.URL, testKey)
		srv.Close()
		if !strings.Contains(err.Error(), fmt.Sprint(st)) {
			t.Errorf("%d: %v", st, err)
		}
	}
	if hits.Load() != 0 {
		t.Errorf("redirect target got %d requests", hits.Load())
	}
}

func TestGeminiNothingSecretInAnyError(t *testing.T) {
	const secret = "TOPSECRETVALUE"
	bodies := []string{
		testKey,
		`{"error":{"code":"` + testKey + `","message":"` + testKey + ` ` + secret + `"}}`,
		`{"error":{"code":429,"status":"` + secret + `","message":"` + secret + `","details":[` +
			`{"@type":"` + secret + `","reason":"` + secret + `","retryDelay":"` + secret + `","violations":[{"quotaId":"` + secret + `PerDay` + testKey + `"}]},` +
			`{"@type":"` + testKey + `","metadata":{"k":"` + secret + `"},"reason":"API_KEY_INVALID"}]}}`,
		`{"error":{"details":[{"reason":"API_KEY_INVALID","domain":"` + secret + `"}],"message":"` + secret + `"}}`,
		`{"error":{"code":"` + secret + `_with spaces","status":"` + secret + `"}}`,
		`{"error":{"details":"` + secret + `"}}`,
	}
	for _, st := range []int{400, 401, 403, 404, 429, 500, 302} {
		for _, b := range bodies {
			srv := failServer(st, map[string]string{"Location": "/x"}, b)
			err := geminiErr(t, srv.URL+"/v1beta", testKey)
			srv.Close()
			for _, s := range []string{testKey, secret, "PerDay", "message", "RESOURCE", "details", "quotaId", "googleapis"} {
				if strings.Contains(err.Error(), s) {
					t.Errorf("%d %s: %q in %v", st, b, s, err)
				}
			}
		}
	}
}

func TestGeminiConnectionRefusedHidesURLAndKey(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	url := strings.Replace(srv.URL, "http://", "http://user:PASSWORD9@", 1) + "/v1beta/PATHTOKEN"
	srv.Close()
	err := geminiErr(t, url, testKey)
	for _, s := range []string{"PASSWORD9", "user", "PATHTOKEN", testKey, "http://"} {
		if strings.Contains(err.Error(), s) {
			t.Errorf("%q in %v", s, err)
		}
	}
}

func TestGeminiMalformedResponseHidesTheKey(t *testing.T) {
	for name, raw := range map[string]string{
		"status line": testKey + "\r\n\r\n",
		"header":      "HTTP/1.1 200 OK\r\n" + testKey + "\r\n\r\n",
		"location":    "HTTP/1.1 302 Found\r\nLocation: http://%zz" + testKey + "\r\nContent-Length: 0\r\n\r\n",
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			c, _, err := w.(http.Hijacker).Hijack()
			if err != nil {
				t.Error(err)
				return
			}
			c.Write([]byte(raw))
			c.Close()
		}))
		err := geminiErr(t, srv.URL, testKey)
		srv.Close()
		if strings.Contains(err.Error(), testKey) {
			t.Errorf("%s: the key is in %v", name, err)
		}
	}
}

func TestGeminiHugeErrorBodyIsBounded(t *testing.T) {
	srv := failServer(500, nil, strings.Repeat("x", 10<<20))
	defer srv.Close()
	geminiErr(t, srv.URL, "")
}

// A google.rpc body with long details is longer than the old 4 KiB bound and
// must still parse.
func TestGeminiLongErrorBodyStillParses(t *testing.T) {
	pad := `{"@type":"type.googleapis.com/google.rpc.Help","links":[{"description":"` + strings.Repeat("x", 8<<10) + `"}]},`
	body := strings.Replace(rpcPerDay, `"details":[`, `"details":[`+pad, 1)
	srv := failServer(429, nil, body)
	defer srv.Close()
	var rl *RateLimitError
	if err := geminiErr(t, srv.URL, ""); !errors.As(err, &rl) || !rl.Useless {
		t.Errorf("%v", err)
	}
}

func TestGeminiQueryTimeout(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(300 * time.Millisecond)
		json.NewEncoder(w).Encode(map[string]any{"embeddings": []map[string]any{{"values": []float32{1}}}})
	}))
	defer srv.Close()

	g := geminiFor(t, srv.URL, "", 0)
	if g.queryTimeout != 10*time.Second {
		t.Errorf("default query timeout = %v", g.queryTimeout)
	}
	if g.hosted {
		t.Error("a loopback URL is not hosted")
	}
	g.queryTimeout = 50 * time.Millisecond
	if _, err := g.Embed(context.Background(), []string{"a"}, KindQuery); err != nil {
		t.Errorf("loopback query: %v", err)
	}
	g.hosted = true
	if _, err := g.Embed(context.Background(), []string{"a"}, KindQuery); !errors.Is(err, ErrUnavailable) {
		t.Errorf("hosted query: %v, want a timeout", err)
	}
	if _, err := g.Embed(context.Background(), []string{"a"}, KindDocument); err != nil {
		t.Errorf("hosted document: %v", err)
	}
}

func TestGeminiHostedFlagFollowsConfig(t *testing.T) {
	e, err := Config{Provider: "gemini", Model: "m", URL: "https://generativelanguage.googleapis.com/v1beta", APIKey: "k"}.New()
	if err != nil {
		t.Fatal(err)
	}
	if g := e.(*Gemini); !g.hosted || g.queryTimeout != 10*time.Second || g.HTTP.Timeout != 60*time.Second {
		t.Errorf("hosted %v timeouts %v %v", g.hosted, g.queryTimeout, g.HTTP.Timeout)
	}
}
