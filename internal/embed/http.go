package embed

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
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

const maxErrorBody = 4 << 10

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
		if key != "" && strings.Contains(err.Error(), key) {
			// net/http quotes a malformed response, which may echo the key.
			return fmt.Errorf("%w: malformed response", ErrUnavailable)
		}
		return fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return statusError(resp, key)
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 64<<20)).Decode(out); err != nil {
		return fmt.Errorf("%w: bad response", ErrUnavailable) // the decoder's text can quote the body
	}
	return nil
}

func statusError(resp *http.Response, key string) error {
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, maxErrorBody))
	var env struct {
		Error struct {
			Code any    `json:"code"`
			Type string `json:"type"`
		} `json:"error"`
	}
	var parsed struct {
		Error json.RawMessage `json:"error"`
	}
	if json.Unmarshal(raw, &parsed) == nil {
		json.Unmarshal(parsed.Error, &env.Error) // tolerate any shape
	}
	code, _ := env.Error.Code.(string)
	if !errorCode.MatchString(code) || (key != "" && strings.Contains(code, key)) {
		code = ""
	}
	msg := fmt.Sprintf(": HTTP %d", resp.StatusCode)
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		msg += ": the API key was refused"
	}
	if code != "" {
		msg += " (" + code + ")"
	}
	if resp.StatusCode != http.StatusTooManyRequests {
		return fmt.Errorf("%w%s", ErrUnavailable, msg)
	}
	return &RateLimitError{
		RetryAfter: retryAfter(resp.Header.Get("Retry-After")),
		Useless:    useless429[code] || env.Error.Type == "insufficient_quota",
		msg:        ErrUnavailable.Error() + msg,
	}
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
// error: a vector is never assigned to the wrong text.
func orderVectors(indexes []int, vectors [][]float32, texts int) ([][]float32, error) {
	if err := checkCount(len(vectors), texts); err != nil {
		return nil, err
	}
	out := make([][]float32, texts)
	for i, ix := range indexes {
		if ix < 0 || ix >= texts || out[ix] != nil {
			return nil, errors.New("embedder returned an invalid index")
		}
		if len(vectors[i]) == 0 {
			return nil, errors.New("embedder returned an empty vector")
		}
		out[ix] = vectors[i]
	}
	return out, nil
}
