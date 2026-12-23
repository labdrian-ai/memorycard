// Package redaction finds credentials by shape and replaces them by a marker.
// Memory saving, session ingest and the hosted embedders share it.
package redaction

import (
	"regexp"
	"strings"
)

// Marker replaces what was removed.
const Marker = "[REDACTED]"

var privateTag = regexp.MustCompile(`(?s)<private>.*?</private>`)

// Private replaces <private>...</private> blocks by Marker.
func Private(s string) string { return privateTag.ReplaceAllString(s, Marker) }

// PrivateMultiline replaces only the <private> blocks that hold a line break. A
// caller that splits text by lines runs it first: a part that has one tag of a
// block and not the other can no longer be told to be private.
func PrivateMultiline(s string) string {
	return privateTag.ReplaceAllStringFunc(s, func(block string) string {
		if strings.Contains(block, "\n") {
			return Marker
		}
		return block
	})
}

// secretPatterns find credentials by shape. Each match is replaced by
// Marker, keeping the leading group (the variable name, "Bearer ",
// the URL scheme and user) so the text still says what was removed.
var secretPatterns = []struct {
	re   *regexp.Regexp
	repl string
}{
	{regexp.MustCompile(`(?s)-----BEGIN [A-Z0-9 ]+-----.*?(?:-----END [A-Z0-9 ]+-----|$)`), Marker},
	{regexp.MustCompile(`\beyJ[A-Za-z0-9_\-]+\.eyJ[A-Za-z0-9_\-]+\.[A-Za-z0-9_\-]*`), Marker},
	{regexp.MustCompile(`(\b[A-Za-z][A-Za-z0-9+.\-]*://[^\s/:@]+:)[^\s/@]+@`), `${1}` + Marker + `@`},
	{regexp.MustCompile(`(?i)(\bBearer\s+)[A-Za-z0-9._~+/=\-]{8,}`), `${1}` + Marker},
	{regexp.MustCompile(`\b(?:gh[pousr]_[A-Za-z0-9]{20,}|github_pat_[A-Za-z0-9_]{20,})`), Marker},
	{regexp.MustCompile(`\bsk-[A-Za-z0-9_\-]{16,}`), Marker},
	{regexp.MustCompile(`\bAKIA[0-9A-Z]{16}\b`), Marker},
	// NAME=value, where NAME holds KEY, PASSWORD, SECRET or TOKEN in any case.
	{regexp.MustCompile("(?i)(\\b[A-Za-z0-9_.\\-]*(?:key|password|passwd|secret|token)[A-Za-z0-9_.\\-]*\\s*=\\s*[\"'`]?)[^\\s\"'`]+"), `${1}` + Marker},
	// NAME: value, only for upper-case names or a quoted value, which is how
	// config and prose differ ("token: the next one" is left alone).
	{regexp.MustCompile(`(\b[A-Z0-9_]*(?:KEY|PASSWORD|PASSWD|SECRET|TOKEN)[A-Z0-9_]*:\s*)[^\s"']{4,}`), `${1}` + Marker},
	{regexp.MustCompile(`(?i)(\b[A-Za-z0-9_.\-]*(?:key|password|passwd|secret|token)[A-Za-z0-9_.\-]*"?\s*:\s*")[^"\n]+"`), `${1}` + Marker + `"`},
}

// Blank reports whether s holds nothing but white space and
// redaction markers, so saving it would store no information.
func Blank(s string) bool {
	return strings.TrimSpace(strings.ReplaceAll(s, Marker, "")) == ""
}

// Redact replaces credentials in s by the redaction marker: values in
// KEY, PASSWORD, SECRET and TOKEN assignments, bearer tokens, GitHub, OpenAI
// style and AWS keys, JWTs, PEM blocks and passwords inside URLs. The save
// path does not call it; commands that ingest untrusted text, such as
// "session ingest", and the hosted embedders do. <private> blocks go too.
func Redact(s string) string {
	for _, p := range secretPatterns {
		s = p.re.ReplaceAllString(s, p.repl)
	}
	return Private(s)
}
