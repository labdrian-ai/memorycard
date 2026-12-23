package redaction

import (
	"strings"
	"testing"
)

const (
	b64a = "MIIBOgIBAAJBAKj34GkxFhD90vcNLYLInFEXQ7w3Z9y8A1b2C3d4E5f6G7h8I9j0"
	b64b = "Zz11Yy22Xx33Ww44Vv55Uu66Tt77Ss88Rr99Qq00Pp11Oo22Nn33Mm44Ll55Kk66"
	head = "-----BEGIN RSA PRIVATE KEY-----"
	tail = "-----END RSA PRIVATE KEY-----"
)

// Every credential here is invented.
func TestRedact(t *testing.T) {
	for name, c := range map[string]struct{ in, want string }{
		// A private key with its end goes whole, whatever is inside.
		"pem":                      {"a " + head + "\n" + b64a + "\n" + tail + " z", "a [REDACTED] z"},
		"pem with odd lines":       {"a " + head + "\nsome note\n" + b64a + "\n" + tail + " z", "a [REDACTED] z"},
		"header, then a whole key": {"the " + head + " line is checked.\n" + head + "\n" + b64a + "\n" + tail + "\nz", "the [REDACTED] line is checked.\n[REDACTED]\nz"},

		// One with no end takes only what looks like a key.
		"header in prose":          {"the hook looks for " + head + " in text.\n\n7. Pending Tasks:\n   - one", "the hook looks for [REDACTED] in text.\n\n7. Pending Tasks:\n   - one"},
		"header in quotes":         {"looks for `" + head + "` in text", "looks for `[REDACTED]` in text"},
		"no end":                   {"a\n" + head + "\n" + b64a + "\n" + b64b + "\nx9Qk=\n\nThe rest of the text stays.", "a\n[REDACTED]\n\nThe rest of the text stays."},
		"no end, encrypted":        {head + "\nProc-Type: 4,ENCRYPTED\nDEK-Info: AES-128-CBC,0A1B2C3D\n\n" + b64a + "\n" + b64b + "\nand then prose", "[REDACTED]\nand then prose"},
		"no end, quoted":           {"> " + head + "\n> " + b64a + "\n> " + b64b + "\n> and prose", "> [REDACTED]\n> and prose"},
		"no end, indented":         {"key: |\n    " + head + "\n    " + b64a + "\n    " + b64b + "\nother: 1", "key: |\n    [REDACTED]\nother: 1"},
		"no end, escaped breaks":   {`"` + head + `\n` + b64a + `\n` + b64b + `\n", then prose`, `"[REDACTED]\n", then prose`},
		"no end, windows breaks":   {head + "\r\n" + b64a + "\r\n" + b64b + "\r\nand prose", "[REDACTED]\r\nand prose"},
		"no end, end of the text":  {head + "\n" + b64a + "\n" + b64b[:9], "[REDACTED]"},
		"no end, spaces for lines": {head + " " + b64a + " " + b64b + " and prose", "[REDACTED] and prose"},

		// Tokens with a fixed prefix.
		"gitlab":          {"use gl" + "pat-A1b2C3d4E5f6G7h8I9j0 now", "use [REDACTED] now"},
		"gitlab deploy":   {"gl" + "dt-A1b2C3d4E5f6G7h8I9j0", "[REDACTED]"},
		"gitlab runner":   {"gl" + "rt-A1b2C3d4E5f6G7h8I9j0", "[REDACTED]"},
		"slack bot":       {"xoxb-123456789012-ABCdefGHI end", "[REDACTED] end"},
		"slack user":      {"xoxp-123456789012-ABCdefGHI", "[REDACTED]"},
		"slack app":       {"xapp-1-A012-345-abcdef0123", "[REDACTED]"},
		"slack refresh":   {"xoxe-1-ABCdefGHI012345", "[REDACTED]"},
		"slack rotated":   {"xoxe.xoxp-1-ABCdefGHI012345", "[REDACTED]"},
		"stripe":          {"sk_live_A1b2C3d4E5f6 and rk_live_A1b2C3d4E5f6 and sk_test_A1b2C3d4E5f6", "[REDACTED] and [REDACTED] and [REDACTED]"},
		"google":          {"AIza" + strings.Repeat("Sy3dQ", 7) + " end", "[REDACTED] end"},
		"prefix in prose": {"tokens start with glpat- or xoxb- or sk_live_", "tokens start with glpat- or xoxb- or sk_live_"},

		// NAME: value. A password takes the line, the others one word.
		"password":              {"password: hunter2\nnext", "password: [REDACTED]\nnext"},
		"password, several":     {"password: correct horse battery\nnext", "password: [REDACTED]\nnext"},
		"password, capital":     {"DB Password: hunter2", "DB Password: [REDACTED]"},
		"password, upper case":  {"DB_PASSWORD: correct horse\nnext", "DB_PASSWORD: [REDACTED]\nnext"},
		"password, bold":        {"- **Password:** hunter2", "- **Password:** [REDACTED]"},
		"password, code":        {"`password`: hunter2", "`password`: [REDACTED]"},
		"password, quoted":      {`{"password": "correct horse", "user": "bob"}`, `{"password": "[REDACTED]", "user": "bob"}`},
		"password, a token":     {"password: ghp_" + strings.Repeat("A1b2", 6) + " tail", "password: [REDACTED]"},
		"passwd":                {"ldap_passwd: x1", "ldap_passwd: [REDACTED]"},
		"secret":                {"client_secret: abcd and more", "client_secret: [REDACTED] and more"},
		"secret, glued":         {"clientsecret: abcd", "clientsecret: [REDACTED]"},
		"api_key":               {"api_key: abcd1234 end", "api_key: [REDACTED] end"},
		"apiKey":                {"apiKey: abcd1234", "apiKey: [REDACTED]"},
		"apikey":                {"apikey: abcd1234", "apikey: [REDACTED]"},
		"x-api-key":             {"x-api-key: abcd1234", "x-api-key: [REDACTED]"},
		"access_token":          {"access_token: abcd1234", "access_token: [REDACTED]"},
		"secret_key":            {"aws_secret_access_key: abcd/1234", "aws_secret_access_key: [REDACTED]"},
		"bare key":              {"key: abcd", "key: [REDACTED]"},
		"bare token, capital":   {"Token: abcd.", "Token: [REDACTED]"},
		"token with bearer":     {"token: Bearer abcDEF123456xyz", "token: [REDACTED] [REDACTED]"},
		"no space":              {"token:abcd", "token:[REDACTED]"},
		"value on another line": {"Password:\nThe next paragraph.\n\ntoken:\n- a list", "Password:\nThe next paragraph.\n\ntoken:\n- a list"},
		"names that only look":  {"monkey: banana\nturkey: big\nkeys: a, b\ntokens: 500\nkeyboard: qwerty", "monkey: banana\nturkey: big\nkeys: a, b\ntokens: 500\nkeyboard: qwerty"},
		"a path of code":        {"Key::new and secret::Manager", "Key::new and secret::Manager"},

		// NAME=value: a plain number is let through, except for a password.
		"count of tokens":  {"max_tokens = 4096, then", "max_tokens = 4096, then"},
		"key number":       {"key=12", "key=12"},
		"password number":  {"password=123456", "password=[REDACTED]"},
		"secret number":    {"SECRET_KEY=123456", "SECRET_KEY=[REDACTED]"},
		"token with digit": {"token=4096a", "token=[REDACTED]"},
		"assignment":       {"export GH_TOKEN=tok123456789 end", "export GH_TOKEN=[REDACTED] end"},

		"plain text": {"nothing to hide here: 1, 2 and 3.", "nothing to hide here: 1, 2 and 3."},
	} {
		t.Run(name, func(t *testing.T) {
			got := Redact(c.in)
			if got != c.want {
				t.Errorf("Redact(%q)\n got %q\nwant %q", c.in, got, c.want)
			}
			if again := Redact(got); again != got {
				t.Errorf("a second pass changed %q to %q", got, again)
			}
		})
	}
}
