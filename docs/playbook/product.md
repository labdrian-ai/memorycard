# Product

## What it does

A persistent memory for coding agents that lives on the developer's machine: one Go binary and one SQLite file, served over MCP and a CLI. Agents save memories (decisions, fixes, discoveries, session summaries) and search them by meaning, across sessions and across agents, with no service or cloud account (audit-2026-12-04-2).

## For whom

Developers who use coding agents: Claude Code, Codex, OpenCode, Pi, and any other MCP client (audit-2026-12-04-2).

## Claude Code plugin

Claude Code installs memorycard as a plugin from this repository, which is its own marketplace (claude-code-plugin-4). The plugin has no tie to playbook, and playbook stays tool-agnostic (claude-code-plugin-1). It brings the MCP server, a session summary on each compaction, background embedding at session start, and the project digest at session start (claude-code-plugin-2). It also asks each subagent to end with a `## Key Learnings` list, and saves those items as memories (claude-code-plugin-3). Each hook does nothing when the binary is missing (claude-code-plugin-2). The plugin ships no binary, and other agents keep their manual setup (claude-code-plugin-5). The plugin is optional: automatic capture is Claude Code only for now, and nothing may restrict memorycard's use from other harnesses, which keep the MCP tools and the CLI (claude-code-plugin-9). Whether the plugin supports Windows is Open.

## MCP compliance

The MCP server complies with the MCP specification 2026-07-28, checked against the official documentation at https://modelcontextprotocol.io/ (mcp-spec-2026-07-28-1), with wire-level tests that drive it under 2026-07-28 and 2025-11-25 (mcp-spec-2026-07-28-2). It accepts every protocol version go-sdk supports, 2024-11-05 to 2026-07-28, legacy `initialize` included, so older clients keep working (mcp-spec-2026-07-28-3). `tools/list` and `server/discover` carry `ttlMs: 0` and `cacheScope: "public"` (mcp-spec-2026-07-28-4). The server declares only the `tools` capability: no deprecated `logging`, and no `tools.listChanged`, since its tool list never changes (mcp-spec-2026-07-28-6). A request with no `_meta` and no `initialize` gets `-32600` from go-sdk v1.9.0 instead of the spec's `-32602`; it is a go-sdk fault, its test stays skipped, and the owner opens the issue upstream (mcp-spec-2026-07-28-8). Serving a memorycard skill through the MCP Skills extension is Open until clients and go-sdk support it (mcp-spec-2026-07-28-6).

## Rules

- Never silently degraded: when the embedder is down, search falls back to lexical search and says so (`mode: lexical`); a long note is saved in parts, never truncated (audit-2026-12-04-2).
- Honest about confidence: results for a question the store knows nothing about are flagged `confidence: low` (audit-2026-12-04-2).
- A git worktree shares its main checkout's memory: the CLI, the MCP server, and the hooks resolve the project the same way; memories saved earlier under a worktree's folder name stay there (claude-code-plugin-7).
- No services beyond the local embedder: no daemon, no network except the local ollama (audit-2026-12-04-2).
