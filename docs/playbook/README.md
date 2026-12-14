# memorycard

A local-first persistent episodic memory for coding agents: one Go binary, one SQLite file, six MCP tools, search by meaning with a keyword boost.
Owner: Adrian Labrador (labdrian-ai).

## Open work

The work [topic-index](works/topic-index/spec.md) (the index of a memory by the names it holds) is closed on 2026-12-14. Adrian Labrador answered issue [#41](https://github.com/labdrian-ai/memorycard/issues/41) and rejected nothing; it is delivered in two pull requests ([topic-index-17](works/topic-index/decisions.md)): `names`, `about` and `review` on the branch `feat/topic-index`, then the plugin's hook on `feat/topic-index-hook`, after he decides three points (the spec's "The answer to issue #41"). Neither is pushed. Next: the owner's go to push the first and open its pull request. Open: the hook for `reviewer` and `auditor`.

The work `embed-providers` (spec on that branch) waits on its own branch `feat/embed-providers`, not merged: U1 to U5 built, U6 (measuring the thresholds) paused.

Then, in order:

1. Read `memorycard usage` and `memorycard duplicates`; archiving is the owner's call.
2. Define the next axis: the playbook work as an episode, or the episode per session ([audit-2026-12-06-1](works/audit-2026-12-06/decisions.md)).

Also open: go-sdk issue [#1583](https://github.com/modelcontextprotocol/go-sdk/issues/1583) on the missing `_meta`; when answered, unskip or drop `TestWireMissingMetaIsInvalidParams` ([mcp-spec-2026-07-28-8](works/mcp-spec-2026-07-28/decisions.md)).

## Pages

- [product](product.md): what memorycard does and its rules.
- [technology](technology.md): the stack, how a change is checked, delivery and versions.
- [skills](skills.md): the tools used for each job of building it.
- [works](works/): each work with its spec and its decisions; the nine built before the playbook were moved from `odd/tasks/` on 2026-12-06 ([audit-2026-12-06-2](works/audit-2026-12-06/decisions.md)).

Last audit: 2026-12-07, after work resolve-import-key. Contradictions: 6, resolved: 6.
