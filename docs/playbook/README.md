# memorycard

A local-first persistent episodic memory for coding agents: one Go binary, one SQLite file, six MCP tools, search by meaning with a keyword boost.
Owner: Adrian Labrador (labdrian-ai).

## Open work

No work open. [measure-and-clean](works/measure-and-clean/spec.md) closed on 2026-12-07, merged in pull request #31 and tagged `v0.4.0`; that build was installed on the owner's machine the same day, so the usage log starts then.

Next, in order:

1. After one or two weeks of log (a proposed period, not decided), read `memorycard usage` and `memorycard duplicates`; archiving is the owner's call.
2. Then define the next axis of the improvement, the playbook work as an episode or the episode per session ([audit-2026-12-06-1](works/audit-2026-12-06/decisions.md)).

Also open, from Andres Frei's branch `feat/mcp-spec-2026-07-28`, merged with `main` after v0.4.0:

- Works [claude-code-plugin](works/claude-code-plugin/spec.md) and [mcp-spec-2026-07-28](works/mcp-spec-2026-07-28/spec.md), closed and to be shipped as v0.5.0; the pull request to `main` and the tag are the owners' call.
- Andres Frei opens the go-sdk issue for the missing-`_meta` fault. ([mcp-spec-2026-07-28-8](works/mcp-spec-2026-07-28/decisions.md))

## Pages

- [product](product.md): what memorycard does and its rules.
- [technology](technology.md): the stack, how a change is checked, delivery and versions.
- [skills](skills.md): the tools used for each job of building it.
- [works](works/): the nine works built before the playbook, each with its spec and its decisions. They were the feature documents of `odd/tasks/` of this repository, moved here on 2026-12-06 ([audit-2026-12-06-2](works/audit-2026-12-06/decisions.md)).

Last audit: 2026-12-07, after work resolve-import-key. Contradictions: 6, resolved: 6.
