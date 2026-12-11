package embed

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/labdrian-ai/memorycard/internal/redaction"
)

// postJSON sends payload as a JSON POST to url and decodes the 200 response
// into out. Network failures, non-200 statuses and undecodable bodies are
// ErrUnavailable.
func postJSON(ctx context.Context, client *http.Client, url string, headers map[string]string, payload, out any) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 256))
		return fmt.Errorf("%w: HTTP %d %s", ErrUnavailable, resp.StatusCode, strings.TrimSpace(string(msg)))
	}
	if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
		return fmt.Errorf("%w: bad response: %v", ErrUnavailable, err)
	}
	return nil
}

// checkCount fails when the embedder returned a different number of vectors
// than texts.
func checkCount(vectors, texts int) error {
	if vectors != texts {
		return fmt.Errorf("embedder returned %d vectors for %d texts", vectors, texts)
	}
	return nil
}

// RateLimitError is a 429 from a hosted provider. It matches ErrUnavailable.
type RateLimitError struct {
	// RetryAfter is the wait the server asked for with Retry-After; 0 when
	// absent or invalid, never negative.
	RetryAfter time.Duration
	// Useless is true when retrying cannot help: the credit, the spend limit
	// or the quota is exhausted.
	Useless bool
	msg     string
}

func (e *RateLimitError) Error() string { return e.msg }

// Is makes a RateLimitError match ErrUnavailable.
func (e *RateLimitError) Is(target error) bool { return target == ErrUnavailable }

// hostedClient is the HTTP client of the hosted providers: it never follows a
// redirect, so a 3xx is an error status like any other.
func hostedClient() *http.Client {
	return &http.Client{
		Timeout:       60 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

// maxErrorBody bounds how much of an error body is read: a google.rpc body
// with details is longer than a few KiB, and a truncated body does not parse.
const maxErrorBody = 64 << 10

var errorCode = regexp.MustCompile(`^[a-z0-9_]{1,64}$`)

// useless429 lists the error codes of a 429 that waiting does not fix
// (OpenAI documentation, checked 2026-12-11).
var useless429 = map[string]bool{
	"credit_balance_exhausted":          true,
	"organization_spend_limit_exceeded": true,
	"project_spend_limit_exceeded":      true,
	"api_key_spend_limit_exceeded":      true,
	"organization_usage_limit_exceeded": true,
	"insufficient_quota":                true,
}

// postHosted is postJSON for hosted providers. Its errors never hold the key,
// the URL or the response body: only the status and a safe error code. Network
// failures, every status but 200 and undecodable bodies are ErrUnavailable; a
// 429 is a *RateLimitError.
func postHosted(ctx context.Context, client *http.Client, endpoint, key string, headers map[string]string, payload, out any) error {
	return postHostedWith(ctx, client, endpoint, key, headers, nil, payload, out)
}

// postHostedWith is postHosted for a provider with error codes of its own:
// extraUseless lists the codes of a 429 that waiting does not fix, on top of
// the shared ones.
func postHostedWith(ctx context.Context, client *http.Client, endpoint, key string, headers map[string]string, extraUseless map[string]bool, payload, out any) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return errors.New("cannot encode the request")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return errors.New("invalid embedding URL")
	}
	req.Header.Set("Content-Type", "application/json")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := client.Do(req)
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err // the *url.Error itself prints the URL
		}
		if !safeNetworkError(err) || (key != "" && strings.Contains(err.Error(), key)) {
			// net/http quotes a malformed response, which may echo the key
			// or the text sent.
			return fmt.Errorf("%w: malformed response", ErrUnavailable)
		}
		return fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return statusError(resp, key, extraUseless)
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 64<<20)).Decode(out); err != nil {
		return fmt.Errorf("%w: bad response", ErrUnavailable) // the decoder's text can quote the body
	}
	return nil
}

// safeNetworkError reports whether the text of err comes from the network, TLS
// or the context, and so never quotes what the server answered.
func safeNetworkError(err error) bool {
	var ne net.Error
	var cert *tls.CertificateVerificationError
	return errors.As(err, &ne) || errors.As(err, &cert) ||
		errors.Is(err, context.Canceled) || errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF)
}

// statusError maps a non-200 response to an error. The text holds only the
// status and a safe error code. Two body shapes are read, both tolerantly (a
// part that does not parse is skipped, never losing what was read before):
//
//	{"error":{"code":"insufficient_quota","type":"..."}}          OpenAI, documented
//	{"error":{"code":429,"details":[{"@type":"...QuotaFailure",
//	  "violations":[{"quotaId":"...PerDay..."}]},
//	  {"@type":"...RetryInfo","retryDelay":"34s"}]}}               google.rpc
//
// The google.rpc shape (used by Gemini) is recalled, not documented: it is to
// be confirmed with a real call in U6 of embed-providers.
func statusError(resp *http.Response, key string, extraUseless map[string]bool) error {
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, maxErrorBody))
	var env struct {
		Code any    `json:"code"`
		Type string `json:"type"`
	}
	var parsed struct {
		Error json.RawMessage `json:"error"`
	}
	if json.Unmarshal(raw, &parsed) == nil {
		json.Unmarshal(parsed.Error, &env) // tolerate any shape
	}
	d := rpcDetails(parsed.Error)
	code, _ := env.Code.(string)
	if !errorCode.MatchString(code) || (key != "" && strings.Contains(code, key)) {
		code = ""
	}
	msg := fmt.Sprintf(": HTTP %d", resp.StatusCode)
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden ||
		(resp.StatusCode == http.StatusBadRequest && d.keyInvalid) {
		msg += ": the API key was refused"
	}
	if code != "" {
		msg += " (" + code + ")"
	}
	if resp.StatusCode != http.StatusTooManyRequests {
		return fmt.Errorf("%w%s", ErrUnavailable, msg)
	}
	after := retryAfter(resp.Header.Get("Retry-After"))
	if after == 0 {
		after = d.retryDelay
	}
	return &RateLimitError{
		RetryAfter: after,
		Useless:    useless429[code] || extraUseless[code] || env.Type == "insufficient_quota" || d.perDay,
		msg:        ErrUnavailable.Error() + msg,
	}
}

// rpcInfo is what statusError reads from the details of a google.rpc error.
type rpcInfo struct {
	keyInvalid bool          // a detail with reason API_KEY_INVALID
	perDay     bool          // a quota violation whose id says PerDay
	retryDelay time.Duration // from a RetryInfo; 0 when absent or invalid
}

// rpcDetails reads error.details; whatever does not parse is skipped.
func rpcDetails(errorBody json.RawMessage) rpcInfo {
	var info rpcInfo
	var e struct {
		Details []json.RawMessage `json:"details"`
	}
	if json.Unmarshal(errorBody, &e) != nil && e.Details == nil {
		return info
	}
	for _, raw := range e.Details {
		var d struct {
			Reason     string            `json:"reason"`
			RetryDelay string            `json:"retryDelay"`
			Violations []json.RawMessage `json:"violations"`
		}
		json.Unmarshal(raw, &d) // a wrongly typed field leaves the others
		if d.Reason == "API_KEY_INVALID" {
			info.keyInvalid = true
		}
		for _, v := range d.Violations {
			var q struct {
				QuotaID string `json:"quotaId"`
			}
			if json.Unmarshal(v, &q) == nil && strings.Contains(q.QuotaID, "PerDay") {
				info.perDay = true
			}
		}
		if info.retryDelay == 0 {
			info.retryDelay = protoDuration(d.RetryDelay)
		}
	}
	return info
}

// protoDuration reads a JSON duration such as "34s" or "1.5s"; 0 when invalid
// or negative.
func protoDuration(v string) time.Duration {
	if !strings.HasSuffix(v, "s") {
		return 0
	}
	d, err := time.ParseDuration(v)
	if err != nil || d < 0 {
		return 0
	}
	return d
}

// retryAfter reads Retry-After as integer seconds or an HTTP date; 0 when
// absent or invalid.
func retryAfter(v string) time.Duration {
	v = strings.TrimSpace(v)
	if v == "" {
		return 0
	}
	if n, err := strconv.ParseInt(v, 10, 64); err == nil {
		if n < 0 || n > int64(math.MaxInt64/time.Second) {
			return 0
		}
		return time.Duration(n) * time.Second
	}
	if t, err := http.ParseTime(v); err == nil {
		if d := time.Until(t); d > 0 {
			return d
		}
	}
	return 0
}

// orderVectors puts the vectors of a response in the order of their index. A
// wrong count, an index repeated or out of range, or an empty vector is an
// error: a vector is never assigned to the wrong text. The error is
// ErrUnavailable, so search falls back to words.
func orderVectors(indexes []int, vectors [][]float32, texts int) ([][]float32, error) {
	if err := checkCount(len(vectors), texts); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	out := make([][]float32, texts)
	for i, ix := range indexes {
		if ix < 0 || ix >= texts || out[ix] != nil {
			return nil, fmt.Errorf("%w: embedder returned an invalid index", ErrUnavailable)
		}
		if len(vectors[i]) == 0 {
			return nil, fmt.Errorf("%w: embedder returned an empty vector", ErrUnavailable)
		}
		out[ix] = vectors[i]
	}
	return out, nil
}

// redactAll returns texts with every detectable credential replaced, as a new
// slice: the caller's is never changed. It is the last line of defence of the
// hosted providers, and the only one for queries.
func redactAll(texts []string) []string {
	out := make([]string, len(texts))
	for i, t := range texts {
		out[i] = redaction.Redact(t)
	}
	return out
}

// hostOf is the host and port of rawURL, without userinfo, path or query.
func hostOf(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return ""
	}
	return strings.ToLower(u.Host)
}
