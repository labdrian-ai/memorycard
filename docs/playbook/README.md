# memorycard

A local-first persistent episodic memory for coding agents: one Go binary, one SQLite file, six MCP tools, search by meaning with a keyword boost.
Owner: Adrian Labrador (labdrian-ai).

## Open work

Nothing is being built. [topic-index](works/topic-index/spec.md) shipped `names`, `about` and `review` in `v0.6.0`, installed on the owner's machine on 2026-12-14. Its second pull request, the plugin's hook, is on Andres Frei's local branch `feat/topic-index-hook` and waits for the owner to decide, from the review on issue [#41](https://github.com/labdrian-ai/memorycard/issues/41): whether the hook answers with `permissionDecision: "allow"`, whether it leaves out `reviewer` and `auditor`, and whether the `about` event, already merged, stays in the usage log. Also open: whether the three verbs read `global` memories as `search` does, and the measurement of the name extraction (the spec's "The review of the pull request #42").

`embed-providers` waits on `feat/embed-providers`, not merged: U1 to U5 built, U6 (measuring the thresholds) paused. Further chunks of long memories stay pending, since `embed` was stopped once the pending memories had a vector ([visible-on-save-4](works/visible-on-save/decisions.md)).

Next, in order:

1. `memorycard usage` and `memorycard duplicates` were read on 2026-12-14, one week into the log, over every project: 31 repeats in 25 groups, and 2242 of 2279 learnings never returned. Archiving is the owner's call.
2. Define the next axis of the improvement, the playbook work as an episode or the episode per session ([audit-2026-12-06-1](works/audit-2026-12-06/decisions.md)).

Also open: in the overlay repository, which of "verify first" or "no preamble" wins in the owner rules, and the CodeGraph and Remote operation sections as skills ([audit-2026-12-13-6](works/audit-2026-12-13/decisions.md)); the missing-`_meta` fault is go-sdk issue [#1583](https://github.com/modelcontextprotocol/go-sdk/issues/1583); when it is answered, unskip or drop `TestWireMissingMetaIsInvalidParams` ([mcp-spec-2026-07-28-8](works/mcp-spec-2026-07-28/decisions.md)).

Also open, from `embed-providers`: `captureTitle` cuts a title before `<private>` blocks are replaced, so a cut inside a block stores private text in the title (U4b keeps it from a hosted provider).

## Pages

- [product](product.md): what memorycard does and its rules.
- [technology](technology.md): the stack, how a change is checked, delivery and versions.
- [skills](skills.md): the tools used for each job of building it.
- [works](works/): each work with its decisions and, when it had one, its spec. The first nine predate the playbook ([audit-2026-12-06-2](works/audit-2026-12-06/decisions.md)).

Last audit: 2026-12-13, after work plugin-version-guard. Contradictions: 3, resolved: 3.
