# Security policy

## Supported versions

Security fixes go into the latest release. Older releases are not patched.

## Reporting a vulnerability

Please report vulnerabilities privately through GitHub:
[Report a vulnerability](https://github.com/labdrian-ai/memorycard/security/advisories/new).
Do not open a public issue for a security problem.

Include what you found, how to reproduce it, and the version (`memorycard
version`). You will get an answer within 7 days. Once a fix is released, the
advisory is published with credit to the reporter, unless you prefer otherwise.

## Scope

memorycard runs locally. It reads and writes one SQLite file
(`MEMORYCARD_DB`, default `~/.memorycard/memory.db`) and makes network calls
only to the embedder: by default ollama (`MEMORYCARD_OLLAMA_URL`, default
`http://localhost:11434`), or the hosted provider you set (`api.openai.com` or
`generativelanguage.googleapis.com` unless `MEMORYCARD_EMBED_URL` names another
host). ollama also follows `MEMORYCARD_EMBED_URL` and gets the text as it is, wherever its URL points; a `MEMORYCARD_EMBED_URL` of another
machine is refused unless `MEMORYCARD_EMBED_PROVIDER` is set by name.

A hosted provider (`openai` or `gemini`, unless its URL is a loopback address)
receives the text of the memories it embeds (title and body) and of your search
queries, and the API key in a request header. Detectable credentials are
replaced by `[REDACTED]` in what is sent, by shape, so a credential it does not
recognise is sent, and one in a memory over 64 KB cut between two parts, or by
the title an import derives for them, may be too. The stored text is not changed. Memories saved or edited without it
(before you chose it, with ollama or no embedder in between, for another model
or server, or imported) are held: they are not sent until you run
`memorycard embed --send-stored`, which says how many and to which host first
and sends what was stored when it started. Only active memories are sent: an archived or superseded one is not.
Memories saved or edited while it is configured, and queries, are sent. A hosted provider
does not follow redirects, and no error or output holds the key. Reports that
matter most:

- reading or writing files other than the database and the paths you pass on
  the command line (for example `import engram <path>`);
- network traffic to anything other than the configured embedder, or memory
  text sent to a hosted provider before `--send-stored`;
- crashes or corruption caused by crafted input to the MCP tools or the CLI.
