package memory

import "github.com/labdrian-ai/memorycard/internal/redaction"

// BlankAfterRedaction reports whether s holds nothing but white space and
// redaction markers, so saving it would store no information.
func BlankAfterRedaction(s string) bool { return redaction.Blank(s) }

// RedactSecrets replaces credentials in s by the redaction marker: values in
// KEY, PASSWORD, SECRET and TOKEN assignments, bearer tokens, GitHub, OpenAI
// style and AWS keys, JWTs, PEM blocks and passwords inside URLs. The save
// path does not call it; commands that ingest untrusted text, such as
// "session ingest", do.
func RedactSecrets(s string) string { return redaction.Redact(s) }
