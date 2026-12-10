# claude-code-plugin

Learned: 2026-12-10

## What and why

memorycard ships its own Claude Code plugin, so one `/plugin install` sets it up in Claude Code instead of a manual `claude mcp add` and hand-written hooks. The plugin knows nothing of playbook, and playbook knows nothing of memorycard (claude-code-plugin-1). The repository is the plugin's marketplace (claude-code-plugin-4):

```sh
/plugin marketplace add labdrian-ai/memorycard
/plugin install memorycard@memorycard
```

It brings five pieces (claude-code-plugin-2):

1. **MCP server** `memorycard mcp`.
2. **Session summaries:** PostCompact runs `memorycard session ingest --from claude-postcompact`.
3. **Pending embeddings:** `memorycard embed` runs in the background (`"async": true`) at session start, since ingest and capture can leave memories without a vector.
4. **Digest at start:** SessionStart prints `memorycard context` for the session's project (at most 2 KB, under the hook output cap of 10,000 characters).
5. **Subagents' learnings** (claude-code-plugin-3): SubagentStart injects, as `additionalContext`, an instruction to end the final report with a `## Key Learnings` numbered list (or no block when nothing was learned); the subagent's final text is then captured with the existing `capture` rules (items under 60 characters skipped, the same input twice adds nothing).
   - Where the final text comes from: SubagentStop's `last_assistant_message`, and, since a subagent that hands back with the `SubagentHandback` tool delivers its report there and not in `last_assistant_message`, PostToolUse on `SubagentHandback` (`tool_input.message`). Both are read; `capture`'s content-hash topic keys keep a report seen twice as one memory.
   - `capture` reads text today, not a hook event: a new input form (`--from claude-subagent`) reads either event's JSON on stdin, takes the text, and resolves the project from the event's `cwd` (or the transcript, as `--transcript` does).

Every hook does nothing and exits 0 when the `memorycard` binary is not on `PATH`. The MCP server then shows as failed in `/mcp`, which is Claude Code's own behaviour.

## Facts the design rests on

Checked on 2026-12-04 in the current Claude Code docs:

- A plugin declares MCP servers in `.mcp.json` at its root or in `plugin.json`. A plugin's server that runs the same command as a server the user added (`claude mcp add`) counts as a duplicate, and the user's wins. https://code.claude.com/docs/en/mcp.md
- A marketplace's plugin `source` is a path relative to the folder holding `.claude-plugin/`. A `version` in the plugin's manifest keeps users on it until it changes; without one, every commit is a new version. https://code.claude.com/docs/en/plugins/create-marketplace.md, https://code.claude.com/docs/en/plugins/loading.md
- PostCompact receives `compact_summary`. SessionStart stdout reaches Claude, capped at 10,000 characters. SubagentStart can inject `additionalContext` into the subagent. SubagentStop receives `last_assistant_message`, which since v2.1.271 is not the report a `SubagentHandback` delivers. `"async": true` runs a command hook in the background. https://code.claude.com/docs/en/hooks.md
- Observed live on 2026-12-05 (Claude Code, interactive session): a subagent that hands back fires PostToolUse(`SubagentHandback`) with `tool_input.message`, `agent_id`, `agent_type`, `cwd`, and the parent's `transcript_path`, but no `agent_transcript_path`; its SubagentStop then carries no `last_assistant_message`, so the report is captured once. The subagent's transcript sits at `<parent transcript without .jsonl>/subagents/agent-<agent_id>.jsonl`; this layout is not documented, so `capture` uses it only when the file exists (claude-code-plugin-6).
- Measured on 2026-12-10 (`v0.5.1`): the two capture hooks run at the same time on one report save it once, in 203 of 203 runs on throwaway stores, with an embedder answering at once, after 0.3 s, and after 11 s (past the 10 s timeout of `capture`). A save looks up the topic key and the content hash inside its immediate transaction.
- `${CLAUDE_PLUGIN_ROOT}` resolves in hook commands and in a stdio MCP server's config. https://code.claude.com/docs/en/plugins/manifest-reference.md

## Out of scope

- Installing the `memorycard` binary or ollama: the plugin connects the binary, it does not ship it.
- Other agents (Codex, OpenCode, Pi): their setup stays as the README gives it.
- Playbook's use of a memory tool: a separate work in the playbook repository.
- Windows: hooks run through `sh`; whether the plugin supports Windows is Open.

## Technology and skills

- The Claude Code plugin format (plugin manifest, marketplace manifest, hooks, MCP config). No new Go dependency.
- Versioning: `plugin.json` carries a `version` equal to the binary's release tag, raised in the same commit that prepares a release, so installed users update with the binary (claude-code-plugin-4).
- Skills: none needed. The `claude-code-guide` agent answers questions on the docs while building.

## Check

The work is done when:

- CI passes (`go vet ./...`, `go test ./...`, `CGO_ENABLED=0 go build ./cmd/memorycard`), with tests for `capture --from claude-subagent`.
- `claude plugin validate` passes on the repository.
- Each hook script has an offline test: it exits 0 and prints nothing with no `memorycard` on `PATH`, and with a stub `memorycard` it calls the expected verb with the event on stdin.
- Live, on the owner's machine, with the plugin installed from a local checkout of the marketplace and a scratch `MEMORYCARD_DB`:
  - `/mcp` shows the server connected and its six tools;
  - a session start shows the digest;
  - a `/compact` leaves one `session_summary` memory;
  - a subagent run that learns something leaves `learning` memories.
- The README's "Connect your agent" section gives the plugin as the way for Claude Code, with the manual `claude mcp add` kept as the alternative.

## Units

| # | Unit | Check | State |
|---|------|-------|-------|
| U1 | Marketplace and plugin manifests, the MCP server, and the hooks for pieces 2, 3 and 4, each guarded by `command -v memorycard`; README section | `claude plugin validate`; offline hook tests; live: `/mcp` connected, digest at start, `/compact` saves a summary | Done |
| U2 | `memorycard capture --from claude-subagent`: reads a SubagentStop or a PostToolUse(`SubagentHandback`) event on stdin and captures its text | `go test ./internal/cli/...` with both event shapes, an event with no block, malformed JSON (exit 0, reason on stderr), and the project taken from `cwd` | Done |
| U2b | One project resolution: the CLI's `a.project()` and the MCP server use `project.ResolveMain` (claude-code-plugin-7) | `go test ./...` with a worktree with no `origin`: `project`, `save`, `context`, and the MCP server resolve the main checkout's name | Done |
| U3 | Piece 5 wiring: SubagentStart instruction, SubagentStop and PostToolUse(`SubagentHandback`) hooks calling U2; version in `plugin.json` | Offline hook tests; live: a subagent run leaves `learning` memories, and one report seen by both hooks is saved once; check which fields PostToolUse(`SubagentHandback`) carries inside a subagent and route its project by the subagent's transcript when it can (claude-code-plugin-6) | Done |

Delivery: one branch and one pull request per work (audit-2026-12-06-4).
