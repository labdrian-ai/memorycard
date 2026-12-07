# Technology

| Technology | Version | Why |
|------------|---------|-----|
| Go | 1.27.3 (`go.mod`) | One static binary, no runtime to install (audit-2026-12-04-3) |
| modernc.org/sqlite | 1.61.0 | Pure Go: one SQLite file and no cgo, so CI builds with `CGO_ENABLED=0` and releases cross-compile (audit-2026-12-04-3) |
| modelcontextprotocol/go-sdk | 1.9.0 | Speaks MCP, so any MCP client uses it (audit-2026-12-04-3); v1.9.0 for its server-side compliance with MCP 2026-07-28 (mcp-spec-2026-07-28-2) |
| ollama + `bge-m3` | optional, local | Dense retrieval across languages; without it, BM25 lexical search, reported as `mode: lexical` (audit-2026-12-04-3) |
| Claude Code plugin format | `plugin/`, `.claude-plugin/marketplace.json` | One `/plugin install` sets up the MCP server and the hooks, instead of `claude mcp add` and hand-written hooks (claude-code-plugin-1, claude-code-plugin-4) |
| goreleaser | v2, on a `v*` tag | Release archives per platform (audit-2026-12-04-3) |

## Checks

A change passes what CI runs: `go vet ./...`, `go test ./...`, and `CGO_ENABLED=0 go build ./cmd/memorycard` (`.github/workflows/ci.yml`). Whether a change to retrieval must also be measured with the benchmarks is Open.

Delivery default: one branch and one pull request per work (audit-2026-12-04-4).

Versioning: semver tags `v*`; the binary's version comes from the tag through `-ldflags`, and the tag triggers the release. A tag is made after several works together, when the owner asks (audit-2026-12-04-5). The plugin's `plugin.json` version equals the binary's tag and is raised in the release commit (claude-code-plugin-4); until then, the README says which binary the plugin on `main` needs (claude-code-plugin-8).
