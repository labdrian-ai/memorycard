# memorycard

A local-first persistent episodic memory for coding agents: one Go binary, one SQLite file, six MCP tools, search by meaning with a keyword boost.
Owner: Adrian Labrador (labdrian-ai).

## Open work

The work [topic-index](works/topic-index/spec.md) (the index of a memory by the names it holds) is closed and delivered in two pull requests ([topic-index-17](works/topic-index/decisions.md)). The first, `names`, `about` and `review`, was merged on 2026-12-14 as [#42](https://github.com/labdrian-ai/memorycard/pull/42), released as `v0.6.0` (pull request [#43](https://github.com/labdrian-ai/memorycard/pull/43)) and installed on the owner's machine the same day, built from the tag, with backups of the store and the 0.5.2 binary under `~/.memorycard/`. The second, the plugin's hook, is on the local branch `feat/topic-index-hook` and waits for the owner to decide three points of his answer to issue [#41](https://github.com/labdrian-ai/memorycard/issues/41): whether the hook answers with `permissionDecision: "allow"`, whether it leaves out `reviewer` and `auditor`, and the `about` event in the usage log, already merged. Also open: whether the three verbs read memories of scope `global` as `search` does, and the measurement of the name extraction ([the review of #42](works/topic-index/spec.md)). `embed` was stopped once the pending memories had a vector, so further chunks of long memories stay pending ([visible-on-save-4](works/visible-on-save/decisions.md)).

The work `embed-providers` (spec on that branch) waits on its own branch `feat/embed-providers`, not merged: U1 to U5 built, U6 (measuring the thresholds) paused.

Next, in order:

1. After one or two weeks of log (a proposed period, not decided), read `memorycard usage` and `memorycard duplicates`; archiving is the owner's call. The log started on 2026-12-07, so not before 2026-12-14.
2. Then define the next axis of the improvement, the playbook work as an episode or the episode per session ([audit-2026-12-06-1](works/audit-2026-12-06/decisions.md)).

Also open: in the overlay repository, which of "verify first" or "no preamble" wins in the owner rules, and the CodeGraph and Remote operation sections as skills ([audit-2026-12-13-6](works/audit-2026-12-13/decisions.md)); the missing-`_meta` fault is go-sdk issue [#1583](https://github.com/modelcontextprotocol/go-sdk/issues/1583); when it is answered, unskip or drop `TestWireMissingMetaIsInvalidParams` ([mcp-spec-2026-07-28-8](works/mcp-spec-2026-07-28/decisions.md)).

## Pages

- [product](product.md): what memorycard does and its rules.
- [technology](technology.md): the stack, how a change is checked, delivery and versions.
- [skills](skills.md): the tools used for each job of building it.
- [works](works/): each work with its decisions and, when it had one, its spec. The first nine were built before the playbook as the feature documents of `odd/tasks/` of this repository, and moved here on 2026-12-06 ([audit-2026-12-06-2](works/audit-2026-12-06/decisions.md)).

Last audit: 2026-12-13, after work plugin-version-guard. Contradictions: 3, resolved: 3.
