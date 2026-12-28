// Package redaction finds credentials by shape and replaces them by a marker.
// Memory saving, session ingest and the hosted embedders share it.
package redaction

import (
	"regexp"
	"slices"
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
// lines of an encrypted or PGP key and runs of base64, also when numbered,
// quoted, commented, joined with + or printed with escaped line breaks. A
// shorter last piece goes too when it ends its line, or is padded.
const (
	pemBreak = `(?:\r?\n|\\r\\n|\\n)`
	pemQuote = "\"'`"
	pemB64   = `[A-Za-z0-9+/=]`
	// What grep prints before a line of context: "k.pem-" or "k.pem-12-".
	pemFile = pemBreak + `[\w./\-]{1,200}-`
)

var (
	pemBegin = regexp.MustCompile(`-----BEGIN [A-Z0-9 ]+-----`)
	pemEnd   = regexp.MustCompile(`-----END [A-Z0-9 ]+-----`)
	pemPiece = regexp.MustCompile(`^(?:` + pemFile + `|\\[nrt]|//|\.\.\.|…|\d{1,6}[ \t:|→\-]+|[\s>|,\\+#*;()\[\]{}\-` + pemQuote + `])*` +
		`(?:(?:Proc-Type|DEK-Info|Version|Comment|Hash|Charset|MessageID): [^\r\n\\]*|` + pemB64 + `{16,}|` + pemB64 + `{4,}(?:\.\.\.|…))`)
	pemPadded = regexp.MustCompile(`^[ \t]+(?:[A-Za-z0-9+/]+={1,2}|[A-Za-z+/]*[0-9+/][A-Za-z0-9+/]{2,})`)
	pemShort  = regexp.MustCompile(`^(?:` + pemFile + `|` + pemBreak + `)[ \t>|#+*\-` + pemQuote + `]*(?:\d{1,6}[ \t:|→\-]+)?` + pemB64 + `+`)
	pemClosed = regexp.MustCompile(`^(?:[` + pemQuote + `]|\\["']|[ \t,;+)\\]*(?:` + pemBreak + `|$))`)
	pemCut    = regexp.MustCompile(`^[ \t]*` + pemB64 + `+(?:\.\.\.|…)?\s*$`)
)

func pemSpans(s string) [][2]int {
	begins := pemBegin.FindAllStringIndex(s, -1)
	ends := pemEnd.FindAllStringIndex(s, -1)
	var spans [][2]int
	for k, h := range begins {
		limit := len(s)
		if k+1 < len(begins) {
			limit = begins[k+1][0]
		}
		for len(ends) > 0 && ends[0][0] < h[1] {
			ends = ends[1:]
		}
		end := h[1] + pemLength(s[h[1]:limit])
		if len(ends) > 0 && ends[0][0] < limit {
			end = ends[0][1]
		}
		spans = append(spans, [2]int{h[0], end})
	}
	return spans
}

// pemLength is how much of s, which follows a header with no end, is its key.
func pemLength(s string) int {
	n := 0
	for {
		p := pemPiece.FindStringIndex(s[n:])
		if p == nil {
			break
		}
		n += p[1]
	}
	if n > 0 {
		if p := pemPadded.FindStringIndex(s[n:]); p != nil {
			n += p[1]
		}
	}
	if p := pemShort.FindStringIndex(s[n:]); p != nil && pemClosed.MatchString(s[n+p[1]:]) {
		n += p[1]
	}
	if pemCut.MatchString(s[n:]) {
		n = len(s)
	}
	return n
}

// shapes find credentials that need no name. The group is what goes; what is
// around it ("Bearer ", the URL scheme and user) stays, so the text still says
// what was removed. The prefixes of GitLab, Slack, Stripe and Google are from
// each provider's documentation, checked 2026-12-23.
var shapes = []*regexp.Regexp{
	regexp.MustCompile(`\b(eyJ[A-Za-z0-9_\-]+\.eyJ[A-Za-z0-9_\-]+\.[A-Za-z0-9_\-]*)`),
	regexp.MustCompile(`\b[A-Za-z][A-Za-z0-9+.\-]*://[^\s/:@]+:([^\s/@]+)@`),
	regexp.MustCompile(`(?i)\bBearer\s+([A-Za-z0-9._~+/=\-]{8,})`),
	regexp.MustCompile(`\b(gh[pousr]_[A-Za-z0-9]{20,}|github_pat_[A-Za-z0-9_]{20,})`),
	regexp.MustCompile(`\b(sk-[A-Za-z0-9_\-]{16,})`),
	regexp.MustCompile(`\b(AKIA[0-9A-Z]{16})\b`),
	regexp.MustCompile(`\b(gl(?:pat|dt|rt)-[A-Za-z0-9_.\-]{16,})`),
	regexp.MustCompile(`\b((?:xox[a-z](?:\.xox[a-z])?|xapp)-[A-Za-z0-9\-]{10,})`),
	regexp.MustCompile(`\b([rs]k_(?:live|test)_[A-Za-z0-9]{10,})`),
	regexp.MustCompile(`\b(AIza[A-Za-z0-9_\-]{30,})`),
}

// The rules of a name and its value. A name holds, or for a colon ends in, KEY,
// PASSWORD, SECRET or TOKEN in any case. In doubt the value is a credential, so
// ordinary text such as "topic key: x" goes too. The markup around a bold or
// quoted name is kept.
const (
	holdsWord = `\b[A-Za-z0-9_.\-]*(?i:key|password|passwd|secret|token)[A-Za-z0-9_.\-]*`
	endsWord  = `\b[A-Za-z0-9_.\-]*(?i:key|password|passwd|secret|token)`
	colon     = "[\"'`*_\\\\]{0,4}[ \\t]?:[ \\t\"'`*_\\\\]*"
	oneWord   = "([^\\s\"'`]+)"
	equals    = `\s*:?={1,3}>?\s*`
	inDouble  = `((?:[^"\\\n]|\\.)+\\?)"`
	inSingle  = `((?:[^'\\\n]|\\.|'')+\\?)'`
)

var (
	quoted        = regexp.MustCompile(`(` + holdsWord + `"?\s*:\s*")` + inDouble)
	quotedEscaped = regexp.MustCompile(`(` + holdsWord + `\\"\s*:\s*\\")([^"\\\n]+)\\"`)
	quotedSingle  = regexp.MustCompile(`(` + endsWord + `'?[ \t]*:[ \t]*')` + inSingle)
	quotedTicks   = regexp.MustCompile("(" + endsWord + "`?[ \\t]*:[ \\t]*`)([^`\\n]+)`")
	// A password may hold spaces, so it takes the rest of the line.
	colonLine = regexp.MustCompile(`(\b[A-Za-z0-9_.\-]*(?i:password|passwd)` + colon + `)([^:\r\n][^\r\n]*)`)
	colonWord = regexp.MustCompile(`(\b[A-Za-z0-9_.\-]*(?i:secret|key|token)` + colon + `)` + oneWord)
	// NAME=value, name := value, name == value, 'name' => value and
	// name: type = value.
	assignment     = regexp.MustCompile(`(` + holdsWord + `(?:[ \t]*:[ \t]*[A-Za-z0-9_.\[\]<>]+)?[` + pemQuote + `]?` + equals + `\\?[` + pemQuote + `]?)` + oneWord)
	assignedDouble = regexp.MustCompile(`(` + holdsWord + `(?:[ \t]*:[ \t]*[A-Za-z0-9_.\[\]<>]+)?["']?` + equals + `")` + inDouble)
	assignedSingle = regexp.MustCompile(`(` + holdsWord + `(?:[ \t]*:[ \t]*[A-Za-z0-9_.\[\]<>]+)?["']?` + equals + `')` + inSingle)
	// An upper-case name that goes on after the word, such as API_KEY_PROD, or
	// has its value on the next line.
	upperColon = regexp.MustCompile(`(\b[A-Z0-9_]*(?:KEY|PASSWORD|PASSWD|SECRET|TOKEN)[A-Z0-9_]*:\s*)([^\s"']{4,})`)

	secretName   = regexp.MustCompile(`(?i)password|passwd|secret`)
	number       = regexp.MustCompile(`^[0-9]+[,;.)\]}]*$`)
	ordinaryName = regexp.MustCompile(`(?i)(?:^|[^a-z])(?:mon|tur|don|hot|hoc|joc|whis|lac)key[^a-z]*$`)
)

// colonValue is how much of what follows a name and its colon is the value to
// redact, 0 for none. A quote before the value ends it, unless it is escaped or
// doubled; a backtick does not, since it is prose that may go on. "Key::new" is
// code, and "|" starts a block of YAML.
func colonValue(name, value string) int {
	if q := name[len(name)-1]; q == '"' || q == '\'' {
		value = value[:closing(value, q, strings.HasSuffix(name[:len(name)-1], `\`))]
	}
	if value == "" {
		return 0
	}
	switch {
	case strings.HasSuffix(name, ":") && value[0] == ':', ordinaryName.MatchString(name):
		return 0
	case len(value) <= 2 && !strings.ContainsFunc(value, func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }):
		return 0
	}
	return len(value)
}

// closing is where the quote q ends value, its length when none does. When the
// opening quote was escaped, an escaped one ends the value.
func closing(value string, q byte, escaped bool) int {
	for i := 0; i < len(value); i++ {
		switch {
		case value[i] == '\\' && i+1 < len(value):
			if escaped && value[i+1] == q {
				return i
			}
			i++
		case value[i] == q && q == '\'' && i+1 < len(value) && value[i+1] == q:
			i++
		case value[i] == q:
			return i
		}
	}
	return len(value)
}

// assigned is colonValue for an assignment. A plain number is a count, such as
// max_tokens=4096, unless the name says it is a password or a secret.
func assigned(name, value string) int {
	if number.MatchString(value) && !secretName.MatchString(name) {
		return 0
	}
	return len(strings.TrimSuffix(value, `\`)) // the backslash of an escaped quote
}

func always(_, value string) int { return len(value) }

func notOrdinary(name, value string) int {
	if ordinaryName.MatchString(name) {
		return 0
	}
	return len(value)
}

var valueRules = []struct {
	re     *regexp.Regexp               // its groups are the name and the value
	redact func(name, value string) int // how much of the value goes
}{
	{quoted, always},
	{quotedEscaped, always},
	{quotedSingle, notOrdinary},
	{quotedTicks, notOrdinary},
	{colonLine, colonValue},
	{colonWord, colonValue},
	{assignment, assigned},
	{assignedDouble, assigned},
	{assignedSingle, assigned},
	{upperColon, always},
}

const longName = 100

func valueSpans(s string) [][2]int {
	var spans [][2]int
	for _, r := range valueRules {
		for from := 0; from < len(s); {
			m := r.re.FindStringSubmatchIndex(s[from:])
			if m == nil {
				break
			}
			n := r.redact(s[from+m[2]:from+m[3]], s[from+m[4]:from+m[5]])
			if n > 0 {
				spans = append(spans, [2]int{from + m[4], from + m[4] + n})
			}
			// A value may end in the next name. Only its end is read again: the
			// rest is redacted, and reading it all takes the square of its length.
			from += m[4] + max(0, n-longName)
		}
	}
	return spans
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
// "session ingest", the hosted embedders and the reports of "repeats" and "usage" do.
// <private> blocks go too.
func Redact(s string) string {
	// <private> goes first: a rule could take its opening tag as a value. The
	// other rules read the same text and what any of them finds is redacted, so
	// none can take away the name another needs.
	s = Private(s)
	spans := append(pemSpans(s), valueSpans(s)...)
	for _, re := range shapes {
		for _, m := range re.FindAllStringSubmatchIndex(s, -1) {
			spans = append(spans, [2]int{m[2], m[3]})
		}
	}
	slices.SortFunc(spans, func(a, b [2]int) int { return a[0] - b[0] })
	var b strings.Builder
	last := 0
	for i := 0; i < len(spans); {
		start, end := spans[i][0], spans[i][1]
		for i++; i < len(spans) && spans[i][0] <= end; i++ {
			end = max(end, spans[i][1])
		}
		b.WriteString(s[last:start])
		b.WriteString(Marker)
		last = end
	}
	return b.String() + s[last:]
}
