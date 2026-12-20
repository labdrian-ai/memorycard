# memorycard

A local-first persistent episodic memory for coding agents: one Go binary, one SQLite file, six MCP tools, search by meaning with a keyword boost.
Owner: Adrian Labrador (labdrian-ai).

## Open work

- [session-episode](works/session-episode/spec.md), installed as `v0.8.0` on 2026-12-17, binary and plugin. Left: not yet seen, a session started after the install leaving its `session/<id>` memory when it ends; and on or after 2026-12-18, run `memorycard session backfill --dir ~/.claude --dir ~/.claude-instances/playbook --dir ~/.claude-instances/rea` once more, since the run at the install left out 18 sessions written in the 24 hours before it.
- [embed-providers](works/embed-providers/decisions.md): U6b is open, so `gemini-embedding-2`, and a model with a dimension set, have no thresholds (`bge-m3` and `text-embedding-3-small` have them); the usage text of `duplicates`, `capture` and `MEMORYCARD_EMBED_MODEL` still says the values are measured for `bge-m3` only; titles that `capture` stored before `captureTitle` redacted `<private>` blocks may hold part of one, and a `<private>` with no closing tag is redacted nowhere; finding and fixing them in a store is the owner's call.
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
