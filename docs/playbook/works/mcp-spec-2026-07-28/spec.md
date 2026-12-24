# mcp-spec-2026-07-28

Learned: 2026-12-10

## What and why

memorycard's MCP server must comply with the current MCP specification, version 2026-07-28, while clients still on older versions keep working (mcp-spec-2026-07-28-3). go-sdk v1.8.0 already negotiates 2026-07-28; this work raises it to v1.9.0, which fixes server-side compliance, and proves compliance with tests at the wire level instead of trusting the SDK (mcp-spec-2026-07-28-2). For v0.5.

Every requirement below is quoted from the official specification at https://modelcontextprotocol.io/ (mcp-spec-2026-07-28-1), read on 2026-12-05.

## Requirements the server must meet

From https://modelcontextprotocol.io/specification/2026-07-28 (pages named by path):

- `server/discover`: "Servers **MUST** implement it." The result holds `resultType`, `supportedVersions`, `capabilities`, `ttlMs`, `cacheScope`; servers "**SHOULD** include" `io.modelcontextprotocol/serverInfo` in `_meta` (server/discover, schema).
- Versions: "Every request carries its protocol version, and the server accepts or rejects each request independently." For an unsupported version it "**MUST** respond with an UnsupportedProtocolVersionError listing the versions it does support" (code `-32022`). A server "**MAY** implement both behaviors", legacy `initialize` and modern (basic/versioning).
- A request missing required `_meta` fields "is malformed; the server **MUST** reject it with JSON-RPC error code `-32602`" (basic).
- `resultType`: "The `result` **MUST** include a `resultType` field"; memorycard only returns `"complete"` (basic).
- `tools/list`: "Servers MUST include caching hints" (`ttlMs >= 0`, `cacheScope`); memorycard sends `0` and `"public"` (server/utilities/caching, mcp-spec-2026-07-28-4). "Servers **SHOULD** return tools in a deterministic order" (server/tools).
- `tools/call`: errors from a tool are "reported in tool results with `isError: true`"; an unknown tool is a JSON-RPC error `-32602` (server/tools).
- Tool names: 1 to 128 characters of `A-Z a-z 0-9 _ - .`; `inputSchema` "**MUST** be a valid JSON Schema object (not `null`)" with root `"type": "object"` (server/tools).
- stdio: "The server **MUST NOT** write anything to its `stdout` that is not a valid MCP message"; messages "**MUST NOT** contain embedded newlines"; servers "**SHOULD** exit promptly when their standard input is closed"; after a cancellation the server "**MUST NOT** send any further messages for it" (basic/transports/stdio).
- Logging is deprecated; the server "**MUST NOT** emit `notifications/message` for a request that does not include" `io.modelcontextprotocol/logLevel` (server/utilities/logging). memorycard emits none.

Facts about go-sdk, checked in its source on 2026-12-05: v1.8.0 and v1.9.0 negotiate 2024-11-05 to 2026-07-28 (`mcp/shared.go`); a tool handler's Go error becomes a `CallToolResult` with `isError: true` (`mcp/server.go`); v1.9.0's release notes list no change to `NewServer`, `AddTool`, or receiving middleware (https://github.com/modelcontextprotocol/go-sdk/releases/tag/v1.9.0).

## Out of scope

- Streamable HTTP, sessions, `subscriptions/listen`: memorycard serves stdio only.
- MRTR (`input_required`), sampling, elicitation, roots, resources, prompts: memorycard uses none.
- A long cache TTL (mcp-spec-2026-07-28-4) and narrowing the accepted versions (mcp-spec-2026-07-28-3).
- Official extensions (https://modelcontextprotocol.io/extensions/overview: "Extensions are always disabled by default and require explicit opt-in"). Tasks, Events, MCP Apps, Server Cards, and the auth extensions do not apply to a local stdio server whose tools finish in under a second.
- Open: serving a memorycard skill through the Skills extension (`io.modelcontextprotocol/skills`, Beta, SEP-2640), to be decided when clients and go-sdk support it; go-sdk v1.9.0 has only the generic `AddExtension` (mcp-spec-2026-07-28-6).

## Technology and skills

- go-sdk v1.8.0 → v1.9.0; `technology.md` updated in the same commit. No new dependency.
- Skills: none needed.

## Units

| Unit | What | Check | State |
|------|------|-------|-------|
| U1 | Raise `github.com/modelcontextprotocol/go-sdk` to v1.9.0 (`go get`, `go mod tidy`); update the go-sdk row of `technology.md`. | CI passes (`go vet ./...`, `go test ./...`, `CGO_ENABLED=0 go build ./cmd/memorycard`). | Done |
| U2 | A wire-level harness in `internal/mcpserver`: the server built by `newServer`, driven by raw JSON-RPC lines over an in-memory or pipe transport. Tests under 2026-07-28: `server/discover`; `tools/list` with `resultType`, `ttlMs: 0`, `cacheScope: "public"`, six tools in the same order on two calls, valid names and object `inputSchema`; `tools/call` success with `resultType: "complete"`, a handler error as `isError: true`, an unknown tool as `-32602`; an unsupported version as `-32022` listing supported versions; the update notice still appended; and finding (a) of the review of 2026-12-07 (mcp-spec-2026-07-28-6), seen live on v1.8.0: a request without the required `_meta` and without `initialize` must be rejected with `-32602` (basic). Fix in memorycard what fails; a failure that lies in go-sdk is reported to the owner, not patched. | The new tests pass in CI; each test names the spec page it checks. | Done; finding (a) is intended behaviour of go-sdk and has no test (mcp-spec-2026-07-28-13) |
| U3 | Tests with the U2 harness under 2025-11-25: `initialize`, then `tools/list` and `tools/call`. | The new tests pass in CI; each test names the spec page it checks. | Done |
| U4 | Findings (b) and (c) of the review of 2026-12-07 (mcp-spec-2026-07-28-6): `newServer` declares explicit capabilities, so (b) no `capabilities.logging`, since Logging is deprecated, "New implementations **SHOULD NOT** adopt it" (server/utilities/logging), and memorycard emits no log; (c) `tools.listChanged` not `true`, since the tool list never changes. Tested with the U2 harness under 2026-07-28 and 2025-11-25. | The new tests pass in CI; each test names the spec page it checks. Live: Claude Code with the plugin shows the server connected and its six tools in `/mcp`. | Done; live check passed on 2026-12-07 |
| U5 | stdio requirements (basic/transports/stdio, server/utilities/logging) with the U2 harness, under 2026-07-28 (mcp-spec-2026-07-28-9): the server's `Run` returns promptly once the client closes its input; a `tools/call` followed by `notifications/cancelled` for it and a `server/discover` gets no message for that request after the `server/discover` reply, and at most one reply before it (go-sdk v1.9.0 answers `ping` under 2026-07-28 with "\"ping\" is not supported in the new protocol", `mcp/server.go:2252`); no `notifications/message` is ever sent. Each read in the harness gets a deadline, so a missing reply fails the test instead of hanging the run. | The new tests pass in CI; each test names the spec page it checks. | Done |

Finding (a) on go-sdk v1.9.0: a `tools/list` with no `_meta` and no `initialize` gets `-32600` ("method \"tools/list\" is invalid during session initialization") from the legacy initialization gate in `ServerSession.handle` (`mcp/server.go:2284`), because `validateRequestMeta` (`mcp/shared.go:646`) takes a missing `_meta` as a legacy request. The spec's versioning page does not cover this case for a dual-era server; the basic page's literal rule asks for `-32602`. Reported as https://github.com/modelcontextprotocol/go-sdk/issues/1583 (mcp-spec-2026-07-28-8) and closed on 2026-12-11 as intentional: on a server that serves both eras, such a request looks the same as a legacy client calling before `initialize`, and only `io.modelcontextprotocol/protocolVersion` in `_meta` opts a request into 2026-07-28; once it does, a missing required field gets `-32602`, which `TestWireMissingClientCapabilitiesIsInvalidParams` checks. The skipped test `TestWireMissingMetaIsInvalidParams` was removed on 2026-12-24 (mcp-spec-2026-07-28-13).

U2 builds on U1; U3 and U4 build on U2 and change different files, so they can be built at the same time (mcp-spec-2026-07-28-7).

After close, go-sdk was raised to v1.9.1 (mcp-spec-2026-07-28-11): it fixes a v1.9.0 regression where an integer tool argument written as `1.0` or `1e0` passed schema validation and then failed to unmarshal into `int64` (`mem_get`'s `id`); `TestWireIntegerArgumentInFractionalForm` checks it. Finding (a) is unchanged in v1.9.1 (`mcp/shared.go:646-648`, `mcp/server.go:2281-2289`).

## Check

The work is done when U1 to U5 pass their checks and `technology.md` says go-sdk v1.9.0 or later.

Delivery: one branch and one pull request per work (audit-2026-12-06-4): branch `feat/mcp-spec-2026-07-28`, cut from `feat/claude-code-plugin` and merged with `origin/main` after its v0.4.0 (measure-and-clean); both works ship as v0.5.0.
