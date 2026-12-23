// Package redaction finds credentials by shape and replaces them by a marker.
// Memory saving, session ingest and the hosted embedders share it.
package redaction

import (
	"regexp"
	"strings"
	"unicode"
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

// A PEM block that ends goes whole. One with no end may be a header named in
// prose, so it takes only what follows while it looks like a key: the header
// lines of an encrypted or PGP key, runs of base64, and one shorter line of
// base64 right after them, also when quoted, indented or with escaped line
// breaks.
var (
	pemBegin = regexp.MustCompile(`-----BEGIN [A-Z0-9 ]+-----`)
	pemEnd   = regexp.MustCompile(`-----END [A-Z0-9 ]+-----`)
	pemPiece = regexp.MustCompile("^(?:\\\\[nr]|[\\s\"'`>|,\\\\])*" +
		`(?:(?:Proc-Type|DEK-Info|Version|Comment|Hash|Charset|MessageID): [^\r\n\\]*|[A-Za-z0-9+/=]{16,})`)
	pemShort = regexp.MustCompile(`^((?:\r?\n|\\r\\n|\\n)[ \t>|]*[A-Za-z0-9+/=]+)(?:["',\s\\]|$)`)
	pemLine  = regexp.MustCompile(`^(?:\r?\n|\\r\\n|\\n|$)`)
)

func redactPEM(s string) string {
	var b strings.Builder
	for {
		h := pemBegin.FindStringIndex(s)
		if h == nil {
			b.WriteString(s)
			return b.String()
		}
		b.WriteString(s[:h[0]])
		b.WriteString(Marker)
		s = s[h[1]:]
		end, next := pemEnd.FindStringIndex(s), pemBegin.FindStringIndex(s)
		if end != nil && (next == nil || end[0] < next[0]) {
			s = s[end[1]:]
			continue
		}
		for {
			p := pemPiece.FindStringIndex(s)
			if p == nil {
				break
			}
			s = s[p[1]:]
		}
		// The last line of a key is shorter, and has to be the whole line.
		if m := pemShort.FindStringSubmatchIndex(s); m != nil && pemLine.MatchString(strings.TrimLeft(s[m[3]:], `"', `+"\t")) {
			s = s[m[3]:]
		}
	}
}

// secretPatterns find credentials by shape. Each match is replaced by
// Marker, keeping the leading group (the variable name, "Bearer ",
// the URL scheme and user) so the text still says what was removed.
var secretPatterns = []struct {
	re   *regexp.Regexp
	repl string
}{
	{regexp.MustCompile(`\beyJ[A-Za-z0-9_\-]+\.eyJ[A-Za-z0-9_\-]+\.[A-Za-z0-9_\-]*`), Marker},
	{regexp.MustCompile(`(\b[A-Za-z][A-Za-z0-9+.\-]*://[^\s/:@]+:)[^\s/@]+@`), `${1}` + Marker + `@`},
	{regexp.MustCompile(`(?i)(\bBearer\s+)[A-Za-z0-9._~+/=\-]{8,}`), `${1}` + Marker},
	{regexp.MustCompile(`\b(?:gh[pousr]_[A-Za-z0-9]{20,}|github_pat_[A-Za-z0-9_]{20,})`), Marker},
	{regexp.MustCompile(`\bsk-[A-Za-z0-9_\-]{16,}`), Marker},
	{regexp.MustCompile(`\bAKIA[0-9A-Z]{16}\b`), Marker},
	// Prefixes from each provider's documentation, checked 2026-12-23.
	{regexp.MustCompile(`\bgl(?:pat|dt|rt)-[A-Za-z0-9_.\-]{16,}`), Marker},
	{regexp.MustCompile(`\b(?:xox[a-z](?:\.xox[a-z])?|xapp)-[A-Za-z0-9\-]{10,}`), Marker},
	{regexp.MustCompile(`\b[rs]k_(?:live|test)_[A-Za-z0-9]{10,}`), Marker},
	{regexp.MustCompile(`\bAIza[A-Za-z0-9_\-]{30,}`), Marker},
	{regexp.MustCompile(`(?i)(\b[A-Za-z0-9_.\-]*(?:key|password|passwd|secret|token)[A-Za-z0-9_.\-]*"?\s*:\s*")[^"\n]+"`), `${1}` + Marker + `"`},
	// NAME: value with an upper-case name that goes on after the word, such as
	// API_KEY_PROD, or with the value on the next line. The names that end in
	// the word are in colonValues.
	{regexp.MustCompile(`(\b[A-Z0-9_]*(?:KEY|PASSWORD|PASSWD|SECRET|TOKEN)[A-Z0-9_]*:\s*)[^\s"']{4,}`), `${1}` + Marker},
}

// NAME: value on one line, in any case. In doubt it is a credential: ordinary
// text such as "topic key: x" goes too. A password may hold spaces, so it takes
// the rest of the line; the others take one word. "key" and "token" have to be a
// word of the name, so "monkey: x" stays. The markup of a bold or quoted name
// is kept.
const (
	colon  = "[\"'`*_]{0,3}[ \\t]?:[ \\t\"'`*_]*)"
	inName = `\b[A-Za-z0-9_.\-]*`
)

var (
	colonLine = regexp.MustCompile(`(` + inName + `(?i:password|passwd)` + colon + `([^\r\n]+)`)
	colonWord = regexp.MustCompile(`((?:` + inName + `(?i:secret)` +
		`|` + inName + `(?i:api|access|auth|client|private)(?i:key|token)` +
		`|` + inName + `[a-z0-9](?:Key|Token)` +
		`|\b(?:[A-Za-z0-9_.\-]*[_.\-])?(?i:key|token))` + colon + "([^\\s\"'`]+)")
)

func redactColon(re *regexp.Regexp, s string) string {
	return replaceGroups(re, s, func(name, value string) bool {
		if re == colonWord && !strings.ContainsFunc(value, func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }) {
			return false // punctuation, such as the "|" of YAML
		}
		// "Key::new" is code. A quoted value was replaced before, and what
		// follows its closing quote is not part of it.
		return !(strings.HasSuffix(name, ":") && value[0] == ':') && !strings.HasPrefix(value, Marker+`"`)
	})
}

// NAME=value, where NAME holds KEY, PASSWORD, SECRET or TOKEN in any case. A
// plain number is a count, such as max_tokens=4096, unless the name says it is
// a password or a secret.
var (
	assignment = regexp.MustCompile("(?i)(\\b[A-Za-z0-9_.\\-]*(?:key|password|passwd|secret|token)[A-Za-z0-9_.\\-]*\\s*=\\s*[\"'`]?)([^\\s\"'`]+)")
	secretName = regexp.MustCompile(`(?i)password|passwd|secret`)
	number     = regexp.MustCompile(`^[0-9]+[,;.)\]}]*$`)
)

func redactAssignments(s string) string {
	return replaceGroups(assignment, s, func(name, value string) bool {
		return secretName.MatchString(name) || !number.MatchString(value)
	})
}

// replaceGroups replaces the second group of each match by Marker when redact
// says so for its two groups.
func replaceGroups(re *regexp.Regexp, s string, redact func(name, value string) bool) string {
	var b strings.Builder
	last := 0
	for _, m := range re.FindAllStringSubmatchIndex(s, -1) {
		if redact(s[m[2]:m[3]], s[m[4]:m[5]]) {
			b.WriteString(s[last:m[4]])
			b.WriteString(Marker)
			last = m[5]
		}
	}
	return b.String() + s[last:]
}

// Blank reports whether s holds nothing but white space and
// redaction markers, so saving it would store no information.
func Blank(s string) bool {
	return strings.TrimSpace(strings.ReplaceAll(s, Marker, "")) == ""
}

// Redact replaces credentials in s by the redaction marker: PEM blocks, JWTs,
// passwords inside URLs, bearer tokens, the tokens of GitHub, GitLab, Slack,
// Stripe, Google, AWS and OpenAI, and the values that a name with KEY, PASSWORD,
// SECRET or TOKEN gives with = or a colon. When in doubt it redacts. The save
// path does not call it; commands that ingest untrusted text, such as
// "session ingest", and the hosted embedders do. <private> blocks go too.
func Redact(s string) string {
	s = redactPEM(s)
	for _, p := range secretPatterns {
		s = p.re.ReplaceAllString(s, p.repl)
	}
	s = redactColon(colonWord, redactColon(colonLine, s))
	return Private(redactAssignments(s))
}
