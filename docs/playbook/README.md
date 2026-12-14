# memorycard

A local-first persistent episodic memory for coding agents: one Go binary, one SQLite file, six MCP tools, search by meaning with a keyword boost.
Owner: Adrian Labrador (labdrian-ai).

## Open work

[topic-index](works/topic-index/spec.md): memorycard indexes each memory by the names it holds, to tell a subagent what is known about its task and to list the memories worth reading together. Accepted by Andres Frei on 2026-12-13, on the branch `feat/topic-index`. Issue [#41](https://github.com/labdrian-ai/memorycard/issues/41) asks Adrian Labrador to agree the approach, as `CONTRIBUTING.md` asks; opened on 2026-12-13, not answered yet, so the branch is local and not pushed ([topic-index-6](works/topic-index/decisions.md)). Built: U1a (name extraction), U1b (`names`) and U2 (`about`), with the link values decided. Decided since: what a group of `review` is, and that the topic key's name links alone ([topic-index-10 and 11](works/topic-index/decisions.md)). Next, one after the other: U3a (links and groups), U3b (`review`), U4 (the plugin's hook).

The work `embed-providers` (spec on that branch) waits on its own branch `feat/embed-providers`, not merged: U1 to U5 built, U6 (measuring the thresholds) paused.

Then, in order:

1. Read `memorycard usage` and `memorycard duplicates`; archiving is the owner's call.
2. Define the next axis: the playbook work as an episode, or the episode per session ([audit-2026-12-06-1](works/audit-2026-12-06/decisions.md)).

Also open: go-sdk issue [#1583](https://github.com/modelcontextprotocol/go-sdk/issues/1583) on the missing `_meta`; when answered, unskip or drop `TestWireMissingMetaIsInvalidParams` ([mcp-spec-2026-07-28-8](works/mcp-spec-2026-07-28/decisions.md)).

## Pages

- [product](product.md): what memorycard does and its rules.
- [technology](technology.md): the stack, how a change is checked, delivery and versions.
- [skills](skills.md): the tools used for each job of building it.
- [works](works/): the nine works built before the playbook, each with its spec and its decisions. They were the feature documents of `odd/tasks/` of this repository, moved here on 2026-12-06 ([audit-2026-12-06-2](works/audit-2026-12-06/decisions.md)).

Last audit: 2026-12-07, after work resolve-import-key. Contradictions: 6, resolved: 6.
