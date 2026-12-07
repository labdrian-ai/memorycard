# Technology

Versions are those of `go.mod` on 2026-12-06.

## Stack

- **Go 1.27.3, one binary, no cgo.** Pure-Go SQLite (`modernc.org/sqlite` v1.61.0) with FTS5, so the release is a single binary and CI builds with `CGO_ENABLED=0`. ([memorycard-v0-episodic-2](works/memorycard-v0-episodic/decisions.md))
- **MCP server: the official `github.com/modelcontextprotocol/go-sdk` v1.8.0.** Open: no decision of the owner records why this SDK.
- **Embedder: a local ollama with `bge-m3`, optional.** Without it search falls back to BM25 and says `mode: lexical`. Open: no decision of the owner records the choice of `bge-m3`; `MEMORYCARD_EMBED_MODEL` changes it.
- **Benchmarks.** LongMemEval_S runs through `cmd/mc-bench` (retrieval) and `cmd/mc-qa` (end-to-end); LoCoMo runs only through `cmd/mc-qa` with `-dataset locomo`. The end-to-end reader and judge is `gpt-6.1-sol` through the Codex CLI. ([longmemeval-benchmark-10](works/longmemeval-benchmark/decisions.md)) Benchmark embeddings are cached by content, in a decorator the production code does not use. ([longmemeval-benchmark-1](works/longmemeval-benchmark/decisions.md))

## How a change is checked

Checks: `go vet ./...`, `go test ./...` and `CGO_ENABLED=0 go build ./cmd/memorycard`, the three steps of `.github/workflows/ci.yml`. A change to retrieval is also measured with `cmd/mc-accept` against the gold sets, on a copy of the store. No test or measurement touches the real store `~/.memorycard/memory.db`; they work on a copy made with `.backup`. ([audit-2026-12-06-5](works/audit-2026-12-06/decisions.md))

## Delivery and versions

Delivery default: one branch and one pull request per work. ([audit-2026-12-06-4](works/audit-2026-12-06/decisions.md))

Versioning: Open. What exists today: git tags `vX.Y.Z` on the repository root, and a push of a `v*` tag runs `.github/workflows/release.yml`, which runs the tests and `goreleaser`.
