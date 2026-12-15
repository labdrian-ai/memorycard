# Technology

Versions are those of `go.mod` on 2026-12-13.

## Stack

- **Go 1.27.3, one binary, no cgo.** Pure-Go SQLite (`modernc.org/sqlite` v1.61.0) with FTS5, so the release is a single binary and CI builds with `CGO_ENABLED=0`. ([memorycard-v0-episodic-2](works/memorycard-v0-episodic/decisions.md))
- **MCP server: the official `github.com/modelcontextprotocol/go-sdk` v1.9.1.** Open: no decision of the owner records why this SDK. v1.9.0 for its server-side compliance with MCP 2026-07-28 ([mcp-spec-2026-07-28-2](works/mcp-spec-2026-07-28/decisions.md)), then v1.9.1 for its fix of integer tool arguments written as `1.0` or `1e0` ([mcp-spec-2026-07-28-11](works/mcp-spec-2026-07-28/decisions.md)).
- **Claude Code plugin format.** `plugin/` and `.claude-plugin/marketplace.json`: one `/plugin install` sets up the MCP server and the hooks. ([claude-code-plugin-1](works/claude-code-plugin/decisions.md), [claude-code-plugin-4](works/claude-code-plugin/decisions.md))
- **Embedder: a local ollama with `bge-m3` by default, optional;** OpenAI or Gemini as a setting, over plain `net/http` ([embed-providers-18](works/embed-providers/decisions.md)). Without it search falls back to BM25 and says `mode: lexical`. Open: no decision of the owner records the choice of `bge-m3`; `MEMORYCARD_EMBED_MODEL` changes it.
- **Benchmarks.** LongMemEval_S runs through `cmd/mc-bench` (retrieval) and `cmd/mc-qa` (end-to-end); LoCoMo runs only through `cmd/mc-qa` with `-dataset locomo`. The end-to-end reader and judge is `gpt-6.1-sol` through the Codex CLI. ([longmemeval-benchmark-10](works/longmemeval-benchmark/decisions.md)) Benchmark embeddings are cached by content, in a decorator the production code does not use. ([longmemeval-benchmark-1](works/longmemeval-benchmark/decisions.md))

## How a change is checked

Checks: `go vet ./...`, `go test ./...` and `CGO_ENABLED=0 go build ./cmd/memorycard`, the three steps of `.github/workflows/ci.yml`. A change to retrieval is also measured with `cmd/mc-accept` on the gold sets `gold`, `gold2`, `gold3` and `gold5` in `~/memorycard-lab/`, with `-include-old=false -project @target -hybrid`: run the base build and the branch, each on its own copy of the store, and compare. ([audit-2026-12-07-1](works/audit-2026-12-07/decisions.md)) A change that must leave an existing command as it was is also checked by running that command with the base build and with the new one, each on a scratch store: stdout, stderr and exit code are identical. ([audit-2026-12-07-2](works/audit-2026-12-07/decisions.md)) A change to the plugin or the MCP server is also checked live in Claude Code, with the plugin installed from a local checkout and a scratch `MEMORYCARD_DB`: `/mcp` shows the server connected and its six tools, a session start shows the digest, a `/compact` leaves one session summary, and a subagent that learns something leaves learnings. ([audit-2026-12-10-2](works/audit-2026-12-10/decisions.md)) A change to a rule of name extraction (`internal/names`) changes the numbers of the spec of `topic-index`: it is measured on a store copy before `internal/names/testdata/shapes.json` is edited. ([topic-index-5](works/topic-index/decisions.md), [topic-index-16](works/topic-index/decisions.md)) No test or measurement touches the real store `~/.memorycard/memory.db`; they work on a copy made with `.backup`. ([audit-2026-12-06-5](works/audit-2026-12-06/decisions.md))

## Delivery and versions

Tagging does not install. Installing a release on the owner's machine means: back up the store with `.backup` and the old binary under `~/.memorycard/`, build from the tagged checkout and replace `~/.local/bin/memorycard` with an atomic rename, then restart every agent, because a running MCP server keeps the old binary. If the Codex hooks changed, re-trust them. ([audit-2026-12-07-4](works/audit-2026-12-07/decisions.md))

Delivery default: one branch and one pull request per work. ([audit-2026-12-06-4](works/audit-2026-12-06/decisions.md))

Versioning: Open. The plugin's `plugin.json` version equals the binary's tag and is raised in the release commit. ([claude-code-plugin-4](works/claude-code-plugin/decisions.md)) What exists today: git tags `vX.Y.Z` on the repository root, and a push of a `v*` tag runs `.github/workflows/release.yml`, which runs the tests and `goreleaser`. A test in `internal/plugintest` fails that run when `plugin.json`'s version differs from the tag without its `v` ([plugin-version-guard-1](works/plugin-version-guard/decisions.md)); before tagging, check it with `RELEASE_TAG=vX.Y.Z go test ./internal/plugintest`.
