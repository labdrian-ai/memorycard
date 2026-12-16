# memorycard

A local-first persistent episodic memory for coding agents: one Go binary, one SQLite file, six MCP tools, search by meaning with a keyword boost.
Owner: Adrian Labrador (labdrian-ai).

## Open work

[session-episode](works/session-episode/spec.md) is accepted ([session-episode-4](works/session-episode/decisions.md)) and no unit is built: one memory per Claude Code session, saved when the session ends and with no model call. Next: build U1, on the branch `feat/session-episode`.

`embed-providers` (OpenAI and Gemini next to ollama) was merged in pull request [#46](https://github.com/labdrian-ai/memorycard/pull/46), released as `v0.7.0`, then `v0.7.1` for [embed-providers-19](works/embed-providers/decisions.md) (only active memories are sent), and installed on the owner's machine on 2026-12-15 ([embed-providers-18](works/embed-providers/decisions.md)). Open in it: U6, so the hosted models have no thresholds; a 429 retry resends a call of over 100 texts; only `bge-m3` and `bge-m3:latest` have thresholds; `captureTitle` can store part of a `<private>` block in a title.

[topic-index](works/topic-index/spec.md)'s hook is on Andres Frei's local branch `feat/topic-index-hook` and waits for the owner, from issue [#41](https://github.com/labdrian-ai/memorycard/issues/41): its `permissionDecision: "allow"`, whether it leaves out `reviewer` and `auditor`, and whether the `about` event stays. Also open: whether `names`, `about` and `review` read `global` memories, and the measurement of the name extraction (the spec's "The review of the pull request #42"). Further chunks of long memories stay pending, since `embed` was stopped once the pending memories had a vector ([visible-on-save-4](works/visible-on-save/decisions.md)).

Next, in order:

1. `memorycard usage` and `memorycard duplicates` were read on 2026-12-14, one week into the log, over every project: 31 repeats in 25 groups, and 2242 of 2279 learnings never returned. Archiving is the owner's call.
2. After session-episode, which is the episode per session, the last axis of the improvement is still to be defined: the playbook work as an episode ([audit-2026-12-06-1](works/audit-2026-12-06/decisions.md)).

Also open: in the overlay repository, which of "verify first" or "no preamble" wins in the owner rules, and the CodeGraph and Remote operation sections as skills ([audit-2026-12-13-6](works/audit-2026-12-13/decisions.md)); the missing-`_meta` fault is go-sdk issue [#1583](https://github.com/modelcontextprotocol/go-sdk/issues/1583); when it is answered, unskip or drop `TestWireMissingMetaIsInvalidParams` ([mcp-spec-2026-07-28-8](works/mcp-spec-2026-07-28/decisions.md)).

## Pages

- [product](product.md): what memorycard does and its rules.
- [technology](technology.md): the stack, how a change is checked, delivery and versions.
- [skills](skills.md): the tools used for each job of building it.
- [works](works/): each work with its decisions and, when it had one, its spec. The first nine predate the playbook ([audit-2026-12-06-2](works/audit-2026-12-06/decisions.md)).

Last audit: 2026-12-13, after work plugin-version-guard. Contradictions: 3, resolved: 3.
