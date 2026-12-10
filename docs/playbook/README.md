# memorycard

A local-first persistent episodic memory for coding agents: one Go binary, one SQLite file, six MCP tools, search by meaning with a keyword boost.
Owner: Adrian Labrador (labdrian-ai).

## Open work

[visible-on-save](works/visible-on-save/spec.md), a session summary is embedded when it is saved and pending memories are caught up, closed on 2026-12-10 and merged in pull request [#36](https://github.com/labdrian-ai/memorycard/pull/36) (merge commit `3a25ccc`). Released as `v0.5.1` the same day (release commit `8f6bf29`, pull request [#37](https://github.com/labdrian-ai/memorycard/pull/37), merge commit `3caffc6`) and installed on the owner's machine, by the owner's order; the store and the 0.5.0 binary were backed up under `~/.memorycard/` first. `embed` then gave the 237 pending memories a vector in 346 s and was stopped, so further chunks of long memories stay pending ([visible-on-save-4](works/visible-on-save/decisions.md)).

Before it, [measure-and-clean](works/measure-and-clean/spec.md) closed on 2026-12-07, merged in pull request #31 and tagged `v0.4.0`; that build was installed on the owner's machine the same day, so the usage log starts then.

Next, in order:

1. After one or two weeks of log (a proposed period, not decided), read `memorycard usage` and `memorycard duplicates`; archiving is the owner's call. The log started on 2026-12-07, so not before 2026-12-14.
2. Then define the next axis of the improvement, the playbook work as an episode or the episode per session ([audit-2026-12-06-1](works/audit-2026-12-06/decisions.md)).

Also open, from Andres Frei's branch `feat/mcp-spec-2026-07-28`:

- Works [claude-code-plugin](works/claude-code-plugin/spec.md) and [mcp-spec-2026-07-28](works/mcp-spec-2026-07-28/spec.md) are closed and merged into `main` in pull request [#33](https://github.com/labdrian-ai/memorycard/pull/33) on 2026-12-09 (merge commit `b76b188`), by the owner's order ([mcp-spec-2026-07-28-12](works/mcp-spec-2026-07-28/decisions.md)). Released as `v0.5.0` on 2026-12-09 (release commit `7cfb8ee`, pull request #35) and installed on the owner's machine the same day, by the owner's order; the store and the 0.4.0 binary were backed up under `~/.memorycard/` first.
- Open: the hooks `SubagentStop` and `PostToolUse(SubagentHandback)` both run async, and the test that the same report arriving through both is saved once runs them one after the other. Whether two concurrent runs, with a slow embedder, save it twice was not measured.
- The missing-`_meta` fault is go-sdk issue [#1583](https://github.com/modelcontextprotocol/go-sdk/issues/1583); when it is answered, unskip or drop `TestWireMissingMetaIsInvalidParams`. ([mcp-spec-2026-07-28-8](works/mcp-spec-2026-07-28/decisions.md))

## Pages

- [product](product.md): what memorycard does and its rules.
- [technology](technology.md): the stack, how a change is checked, delivery and versions.
- [skills](skills.md): the tools used for each job of building it.
- [works](works/): the nine works built before the playbook, each with its spec and its decisions. They were the feature documents of `odd/tasks/` of this repository, moved here on 2026-12-06 ([audit-2026-12-06-2](works/audit-2026-12-06/decisions.md)).

Last audit: 2026-12-07, after work resolve-import-key. Contradictions: 6, resolved: 6.
