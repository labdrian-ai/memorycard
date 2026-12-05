# Product

## What it does

A persistent memory for coding agents that lives on the developer's machine: one Go binary and one SQLite file, served over MCP and a CLI. Agents save memories (decisions, fixes, discoveries, session summaries) and search them by meaning, across sessions and across agents, with no service or cloud account (audit-2026-12-04-2).

## For whom

Developers who use coding agents: Claude Code, Codex, OpenCode, Pi, and any other MCP client (audit-2026-12-04-2).

## Rules

- Never silently degraded: when the embedder is down, search falls back to lexical search and says so (`mode: lexical`); a long note is saved in parts, never truncated (audit-2026-12-04-2).
- Honest about confidence: results for a question the store knows nothing about are flagged `confidence: low` (audit-2026-12-04-2).
- No services beyond the local embedder: no daemon, no network except the local ollama (audit-2026-12-04-2).
