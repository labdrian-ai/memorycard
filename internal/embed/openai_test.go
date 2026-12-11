package embed

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

const testKey = "sk-TESTKEY-123456"

func openaiFor(t *testing.T, url, key string, dim int) *OpenAI {
	t.Helper()
	e, err := Config{Provider: "openai", Model: "text-embedding-3-small", URL: url, APIKey: key, Dim: dim}.New()
	if err != nil {
		t.Fatal(err)
	}
	return e.(*OpenAI)
}

type oaReq struct {
	Model          string   `json:"model"`
	Input          []string `json:"input"`
	EncodingFormat string   `json:"encoding_format"`
	Dimensions     *int     `json:"dimensions"`
}

// echoServer answers every request with one vector per input, vector[0] = the
// text's number, and records the requests.
func echoServer(t *testing.T, reqs *[]oaReq, auths *[]string, shuffle bool) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/embeddings" || r.Method != http.MethodPost {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		}
		var q oaReq
		json.NewDecoder(r.Body).Decode(&q)
		*reqs = append(*reqs, q)
		*auths = append(*auths, r.Header.Get("Authorization"))
		var data []map[string]any
		for i, in := range q.Input {
			var n int
			fmt.Sscan(in, &n)
			data = append(data, map[string]any{"index": i, "embedding": []float32{float32(n), 1}})
		}
		if shuffle {
			for i, j := 0, len(data)-1; i < j; i, j = i+1, j-1 {
				data[i], data[j] = data[j], data[i]
			}
		}
		json.NewEncoder(w).Encode(map[string]any{"data": data})
	}))
}

func TestOpenAIRequestShape(t *testing.T) {
	var reqs []oaReq
	var auths []string
	srv := echoServer(t, &reqs, &auths, false)
	defer srv.Close()

	o := openaiFor(t, srv.URL+"//", testKey, 256)
	if o.Model() != "openai:text-embedding-3-small@256" {
		t.Errorf("Model = %q", o.Model())
	}
	if _, err := o.Embed(context.Background(), []string{"1", "2"}, KindQuery); err != nil {
		t.Fatal(err)
	}
	q := reqs[0]
	if q.Model != "text-embedding-3-small" || q.EncodingFormat != "float" || len(q.Input) != 2 || q.Dimensions == nil || *q.Dimensions != 256 {
		t.Errorf("body = %+v", q)
	}
	if auths[0] != "Bearer "+testKey {
		t.Errorf("Authorization = %q", auths[0])
	}

	// No key, no dimension: neither header nor field; kind changes nothing.
	reqs, auths = nil, nil
	o = openaiFor(t, srv.URL, "", 0)
	if o.Model() != "openai:text-embedding-3-small" {
		t.Errorf("Model = %q", o.Model())
	}
	o.Embed(context.Background(), []string{"1"}, KindDocument)
	o.Embed(context.Background(), []string{"1"}, KindQuery)
	if auths[0] != "" || reqs[0].Dimensions != nil {
		t.Errorf("auth %q dims %v", auths[0], reqs[0].Dimensions)
	}
	if fmt.Sprint(reqs[0]) != fmt.Sprint(reqs[1]) {
		t.Errorf("kind changed the body: %v vs %v", reqs[0], reqs[1])
	}
}

func TestOpenAIOrdersByIndex(t *testing.T) {
	var reqs []oaReq
	var auths []string
	srv := echoServer(t, &reqs, &auths, true)
	defer srv.Close()
	vecs, err := openaiFor(t, srv.URL, "", 0).Embed(context.Background(), []string{"10", "20", "30"}, KindDocument)
	if err != nil {
		t.Fatal(err)
	}
	if len(vecs) != 3 || vecs[0][0] != 10 || vecs[1][0] != 20 || vecs[2][0] != 30 {
		t.Errorf("vectors = %v", vecs)
	}
}

func TestOpenAISplitsInBatchesOf100(t *testing.T) {
	var reqs []oaReq
	var auths []string
	srv := echoServer(t, &reqs, &auths, true)
	defer srv.Close()
	texts := make([]string, 250)
	for i := range texts {
		texts[i] = fmt.Sprint(i)
	}
	vecs, err := openaiFor(t, srv.URL, "", 0).Embed(context.Background(), texts, KindDocument)
	if err != nil {
		t.Fatal(err)
	}
	if len(reqs) != 3 || len(reqs[0].Input) != 100 || len(reqs[1].Input) != 100 || len(reqs[2].Input) != 50 {
		t.Fatalf("%d requests", len(reqs))
	}
	for i, v := range vecs {
		if int(v[0]) != i {
			t.Fatalf("vector %d = %v", i, v)
		}
	}
}

func TestOpenAIBatchFailureFailsAll(t *testing.T) {
	var n atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if n.Add(1) == 2 {
			http.Error(w, "boom", 500)
			return
		}
		var q oaReq
		json.NewDecoder(r.Body).Decode(&q)
		var data []map[string]any
		for i := range q.Input {
			data = append(data, map[string]any{"index": i, "embedding": []float32{1}})
		}
		json.NewEncoder(w).Encode(map[string]any{"data": data})
	}))
	defer srv.Close()
	texts := make([]string, 150)
	vecs, err := openaiFor(t, srv.URL, "", 0).Embed(context.Background(), texts, KindDocument)
	if !errors.Is(err, ErrUnavailable) || vecs != nil {
		t.Errorf("vecs %d err %v", len(vecs), err)
	}
}

func TestOpenAINoTextsNoRequest(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("request for no texts")
	}))
	defer srv.Close()
	vecs, err := openaiFor(t, srv.URL, "", 0).Embed(context.Background(), nil, KindDocument)
	if err != nil || len(vecs) != 0 {
		t.Errorf("vecs %v err %v", vecs, err)
	}
}

func TestOpenAIBadDataIsAnError(t *testing.T) {
	good := map[string]any{"index": 0, "embedding": []float32{1}}
	cases := map[string][]map[string]any{
		"too few":        {good},
		"too many":       {good, {"index": 1, "embedding": []float32{1}}, {"index": 2, "embedding": []float32{1}}},
		"repeated index": {good, {"index": 0, "embedding": []float32{2}}},
		"index too big":  {good, {"index": 2, "embedding": []float32{2}}},
		"negative index": {good, {"index": -1, "embedding": []float32{2}}},
		"empty vector":   {good, {"index": 1, "embedding": []float32{}}},
		"missing vector": {good, {"index": 1}},
	}
	for name, data := range cases {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			json.NewEncoder(w).Encode(map[string]any{"data": data})
		}))
		vecs, err := openaiFor(t, srv.URL, "", 0).Embed(context.Background(), []string{"a", "b"}, KindDocument)
		srv.Close()
		if err == nil || vecs != nil {
			t.Errorf("%s: vecs %v err %v", name, vecs, err)
		}
	}
}

// failServer answers every request with the status, headers and body.
func failServer(status int, hdr map[string]string, body string) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		for k, v := range hdr {
			w.Header().Set(k, v)
		}
		w.WriteHeader(status)
		w.Write([]byte(body))
	}))
}

func embedErr(t *testing.T, url, key string) error {
	t.Helper()
	_, err := openaiFor(t, url, key, 0).Embed(context.Background(), []string{"a"}, KindDocument)
	if err == nil {
		t.Fatal("no error")
	}
	if !errors.Is(err, ErrUnavailable) {
		t.Errorf("%v is not ErrUnavailable", err)
	}
	return err
}

func TestOpenAIKeyRefused(t *testing.T) {
	for _, st := range []int{401, 403} {
		srv := failServer(st, nil, `{"error":{"code":"invalid_api_key"}}`)
		err := embedErr(t, srv.URL, testKey)
		srv.Close()
		if !strings.Contains(err.Error(), "API key was refused") || !strings.Contains(err.Error(), fmt.Sprint(st)) {
			t.Errorf("%d: %v", st, err)
		}
	}
}

func TestOpenAIServerErrors(t *testing.T) {
	for _, st := range []int{500, 503, 404} {
		srv := failServer(st, nil, "<html>internal secret details</html>")
		err := embedErr(t, srv.URL, testKey)
		srv.Close()
		if !strings.Contains(err.Error(), fmt.Sprint(st)) || strings.Contains(err.Error(), "secret details") {
			t.Errorf("%d: %v", st, err)
		}
		var rl *RateLimitError
		if errors.As(err, &rl) {
			t.Errorf("%d is a rate limit error", st)
		}
	}
}

func TestOpenAIBadJSON(t *testing.T) {
	srv := failServer(200, nil, `{"data": [SECRETBODY`)
	defer srv.Close()
	err := embedErr(t, srv.URL, testKey)
	if !strings.Contains(err.Error(), "bad response") || strings.Contains(err.Error(), "SECRETBODY") || strings.Contains(err.Error(), "invalid") {
		t.Errorf("%v", err)
	}
}

func TestOpenAIRateLimitRetryAfter(t *testing.T) {
	future := time.Now().Add(90 * time.Second).UTC().Format(http.TimeFormat)
	past := time.Now().Add(-90 * time.Second).UTC().Format(http.TimeFormat)
	cases := []struct {
		hdr      string
		min, max time.Duration
	}{
		{"7", 7 * time.Second, 7 * time.Second},
		{"0", 0, 0},
		{future, 60 * time.Second, 90 * time.Second},
		{past, 0, 0},
		{"", 0, 0},
		{"soon", 0, 0},
		{"-5", 0, 0},
		{"99999999999999999999", 0, 0},
	}
	for _, c := range cases {
		hdr := map[string]string{}
		if c.hdr != "" {
			hdr["Retry-After"] = c.hdr
		}
		srv := failServer(429, hdr, `{"error":{"code":"rate_limit_exceeded","type":"requests"}}`)
		err := embedErr(t, srv.URL, testKey)
		srv.Close()
		var rl *RateLimitError
		if !errors.As(err, &rl) {
			t.Fatalf("%q: %v is not a RateLimitError", c.hdr, err)
		}
		if rl.RetryAfter < c.min || rl.RetryAfter > c.max || rl.Useless {
			t.Errorf("%q: RetryAfter %v Useless %v", c.hdr, rl.RetryAfter, rl.Useless)
		}
		if !strings.Contains(err.Error(), "429") || !strings.Contains(err.Error(), "rate_limit_exceeded") {
			t.Errorf("%v", err)
		}
	}
}

func TestOpenAIRateLimitUseless(t *testing.T) {
	bodies := map[string]bool{
		`{"error":{"code":"credit_balance_exhausted"}}`:          true,
		`{"error":{"code":"organization_spend_limit_exceeded"}}`: true,
		`{"error":{"code":"project_spend_limit_exceeded"}}`:      true,
		`{"error":{"code":"api_key_spend_limit_exceeded"}}`:      true,
		`{"error":{"code":"organization_usage_limit_exceeded"}}`: true,
		`{"error":{"code":"insufficient_quota"}}`:                true,
		`{"error":{"type":"insufficient_quota","code":null}}`:    true,
		`{"error":{"type":"insufficient_quota","code":429}}`:     true,
		`{"error":{"code":"rate_limit_exceeded"}}`:               false,
		`{"error":{"code":"slow_down"}}`:                         false,
		`{"error":{"code":"something_new"}}`:                     false,
		`{"error":{"code":null,"type":"requests"}}`:              false,
		`{"error":{"code":42}}`:                                  false,
		`{"error":"plain string"}`:                               false,
		`not json at all`:                                        false,
		``:                                                       false,
	}
	for body, useless := range bodies {
		srv := failServer(429, nil, body)
		err := embedErr(t, srv.URL, testKey)
		srv.Close()
		var rl *RateLimitError
		if !errors.As(err, &rl) || rl.Useless != useless {
			t.Errorf("%s: %v useless=%v want %v", body, err, rl != nil && rl.Useless, useless)
		}
		if strings.Contains(err.Error(), "plain string") || strings.Contains(err.Error(), "not json") {
			t.Errorf("%s: body leaked: %v", body, err)
		}
	}
}

func TestOpenAIRedirectNotFollowed(t *testing.T) {
	var hits atomic.Int32
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { hits.Add(1) }))
	defer target.Close()
	for _, st := range []int{301, 302, 307, 308} {
		srv := failServer(st, map[string]string{"Location": target.URL + "/embeddings"}, "")
		err := embedErr(t, srv.URL, testKey)
		srv.Close()
		if !strings.Contains(err.Error(), fmt.Sprint(st)) {
			t.Errorf("%d: %v", st, err)
		}
	}
	if hits.Load() != 0 {
		t.Errorf("redirect target got %d requests", hits.Load())
	}
}

func TestOpenAIConnectionRefusedHidesURLAndKey(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	url := strings.Replace(srv.URL, "http://", "http://user:PASSWORD9@", 1) + "/v1/PATHTOKEN"
	srv.Close()
	err := embedErr(t, url, testKey)
	for _, s := range []string{"PASSWORD9", "user", "PATHTOKEN", testKey, "http://"} {
		if strings.Contains(err.Error(), s) {
			t.Errorf("%q in %v", s, err)
		}
	}
}

func TestOpenAINothingSecretInAnyError(t *testing.T) {
	const secret = "TOPSECRETVALUE"
	bodies := []string{
		testKey,
		`{"error":{"code":"` + testKey + `","message":"` + testKey + ` ` + secret + `"}}`,
		`{"error":{"code":"has_` + strings.ToLower(testKey) + `"}}`,
		`{"error":{"code":"` + secret + `_with spaces","message":"` + secret + `"}}`,
		`{"error":{"code":"` + strings.Repeat("a", 65) + `"}}`,
		`{"error":{"code":"UPPER"}}`,
		`{"error":{"message":"` + secret + `","type":"` + secret + `"}}`,
		`{"detail":"` + secret + `"}`,
	}
	for _, st := range []int{400, 401, 403, 404, 429, 500, 302} {
		for _, b := range bodies {
			srv := failServer(st, map[string]string{"Location": "/x"}, b)
			err := embedErr(t, srv.URL+"/v1", testKey)
			srv.Close()
			for _, s := range []string{testKey, secret, "user:", "message", strings.Repeat("a", 65)} {
				if strings.Contains(err.Error(), s) {
					t.Errorf("%d %s: %q in %v", st, b, s, err)
				}
			}
		}
	}
	// A clean code is kept.
	srv := failServer(400, nil, `{"error":{"code":"context_length_exceeded"}}`)
	defer srv.Close()
	if err := embedErr(t, srv.URL, testKey); !strings.Contains(err.Error(), "context_length_exceeded") {
		t.Errorf("%v", err)
	}
	// An undecodable success body does not quote the key either.
	srv2 := failServer(200, nil, testKey+" not json")
	defer srv2.Close()
	if err := embedErr(t, srv2.URL, testKey); strings.Contains(err.Error(), testKey) {
		t.Errorf("%v", err)
	}
}

func TestOpenAIHugeErrorBodyIsBounded(t *testing.T) {
	srv := failServer(500, nil, strings.Repeat("x", 10<<20))
	defer srv.Close()
	embedErr(t, srv.URL, "")
}

func TestOpenAIQueryTimeout(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(300 * time.Millisecond)
		json.NewEncoder(w).Encode(map[string]any{"data": []map[string]any{{"index": 0, "embedding": []float32{1}}}})
	}))
	defer srv.Close()

	o := openaiFor(t, srv.URL, "", 0)
	if o.queryTimeout != 10*time.Second {
		t.Errorf("default query timeout = %v", o.queryTimeout)
	}
	if o.hosted {
		t.Error("a loopback URL is not hosted")
	}
	o.queryTimeout = 50 * time.Millisecond
	if _, err := o.Embed(context.Background(), []string{"a"}, KindQuery); err != nil {
		t.Errorf("loopback query: %v", err)
	}

	o.hosted = true
	if _, err := o.Embed(context.Background(), []string{"a"}, KindQuery); !errors.Is(err, ErrUnavailable) {
		t.Errorf("hosted query: %v, want a timeout", err)
	}
	if _, err := o.Embed(context.Background(), []string{"a"}, KindDocument); err != nil {
		t.Errorf("hosted document: %v", err)
	}
}

func TestOpenAIHostedFlagFollowsConfig(t *testing.T) {
	e, err := Config{Provider: "openai", Model: "m", URL: "https://api.openai.com/v1", APIKey: "k"}.New()
	if err != nil {
		t.Fatal(err)
	}
	if o := e.(*OpenAI); !o.hosted || o.queryTimeout != 10*time.Second || o.HTTP.Timeout != 60*time.Second {
		t.Errorf("hosted %v timeouts %v %v", o.hosted, o.queryTimeout, o.HTTP.Timeout)
	}
}

// net/http quotes what a server sent when it is not valid HTTP.
func TestOpenAIMalformedResponseHidesTheKey(t *testing.T) {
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
		err := embedErr(t, srv.URL, testKey)
		srv.Close()
		if strings.Contains(err.Error(), testKey) {
			t.Errorf("%s: the key is in %v", name, err)
		}
	}
}
