# memorycard

A local-first persistent episodic memory for coding agents: one Go binary, one SQLite file, six MCP tools, search by meaning with a keyword boost.
Owner: Adrian Labrador (labdrian-ai).

## Open work

- [session-episode](works/session-episode/spec.md), merged in [#52](https://github.com/labdrian-ai/memorycard/pull/52), the past sessions loaded. Next, on branch `chore/release-0.8.0`, where the release commit is made: push, pull request and merge, tag `v0.8.0` (goreleaser creates the GitHub release, so the notes go in with `gh release edit`), and install it, binary and plugin; each is the owner's call. New sessions get no episode until then. After the install, run `memorycard session backfill --dir ~/.claude --dir ~/.claude-instances/playbook --dir ~/.claude-instances/rea` once for the sessions in between.
- [embed-providers](works/embed-providers/decisions.md), installed as `v0.7.1`: U6 is open, so hosted models have no thresholds (only `bge-m3` has); a 429 retry resends a call of over 100 texts; `captureTitle` can store part of a `<private>` block in a title.
- [topic-index](works/topic-index/spec.md): the hook waits for the owner on Andres Frei's local branch `feat/topic-index-hook` (issue [#41](https://github.com/labdrian-ai/memorycard/issues/41)): its `permissionDecision: "allow"`, whether it leaves out `reviewer` and `auditor`, whether the `about` event stays. Also open: whether `names`, `about` and `review` read `global` memories, and the measurement of the name extraction.
- Further chunks of long memories are pending ([visible-on-save-4](works/visible-on-save/decisions.md)).
- On 2026-12-14 `usage` and `duplicates` showed 31 repeats, and 2242 of 2279 learnings never returned. Archiving is the owner's call.
- After session-episode, to define: the playbook work as an episode ([audit-2026-12-06-1](works/audit-2026-12-06/decisions.md)).
- Overlay repository: "verify first" or "no preamble" in the owner rules, and the CodeGraph and Remote operation sections as skills ([audit-2026-12-13-6](works/audit-2026-12-13/decisions.md)).
- When go-sdk issue [#1583](https://github.com/modelcontextprotocol/go-sdk/issues/1583) is answered, unskip or drop `TestWireMissingMetaIsInvalidParams` ([mcp-spec-2026-07-28-8](works/mcp-spec-2026-07-28/decisions.md)).

## Pages

- [product](product.md): what memorycard does and its rules.
- [technology](technology.md): stack, checks, delivery and versions.
- [skills](skills.md): the tools for each job of building it.
- [works](works/): each work's decisions and spec. The first nine predate the playbook ([audit-2026-12-06-2](works/audit-2026-12-06/decisions.md)).

Last audit: 2026-12-13, after work plugin-version-guard. Contradictions: 3, resolved: 3.
