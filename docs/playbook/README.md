# memorycard

A local-first persistent episodic memory for coding agents: one Go binary, one SQLite file, six MCP tools, search by meaning with a keyword boost.
Owner: Adrian Labrador (labdrian-ai).

## Open work

The work [topic-index](works/topic-index/spec.md) (the index of a memory by the names it holds) is closed on 2026-12-14 and delivered in two pull requests ([topic-index-17](works/topic-index/decisions.md)): `names`, `about` and `review` in pull request [#42](https://github.com/labdrian-ai/memorycard/pull/42), merged on 2026-12-14 with Adrian Labrador's review fixes ([topic-index-18](works/topic-index/decisions.md)), then the plugin's hook on the local branch `feat/topic-index-hook`. Open, for him to decide in issue [#41](https://github.com/labdrian-ai/memorycard/issues/41): the hook's "allow" and the hook for `reviewer` and `auditor` (points 2 and 7 of the spec's "The answer to issue #41").

`v0.5.2` ([plugin-version-guard](works/plugin-version-guard/spec.md), pull request [#39](https://github.com/labdrian-ai/memorycard/pull/39)) was released on 2026-12-13: its tag push was the first to run the guard on a real tag, and the release workflow passed. It was installed on the owner's machine the same day, built from the tag, with backups of the store and the 0.5.1 binary under `~/.memorycard/`. `embed` was stopped once the pending memories had a vector, so further chunks of long memories stay pending ([visible-on-save-4](works/visible-on-save/decisions.md)).

[embed-providers](works/embed-providers/spec.md): the embedding provider becomes a setting (ollama, OpenAI, Gemini), on the branch `feat/embed-providers`, which holds `main` up to `v0.6.0` since 2026-12-14 and passes the checks. U1 to U5 are built. U6 is paused: both providers work with real calls and invented texts; this work has sent nothing of the store. Open: which memories to send to measure. Issue [#45](https://github.com/labdrian-ai/memorycard/issues/45), opened on 2026-12-14, asks Adrian Labrador to agree the approach and proposes four pull requests; the branch is pushed so he can read the spec. U6 and the pull requests wait for his answer ([embed-providers-17](works/embed-providers/decisions.md)).

Next, in order:

1. After one or two weeks of log (a proposed period, not decided), read `memorycard usage` and `memorycard duplicates`; archiving is the owner's call. The log started on 2026-12-07, so not before 2026-12-14.
2. Then define the next axis of the improvement, the playbook work as an episode or the episode per session ([audit-2026-12-06-1](works/audit-2026-12-06/decisions.md)).

Also open: in the overlay repository, which of "verify first" or "no preamble" wins in the owner rules, and the CodeGraph and Remote operation sections as skills ([audit-2026-12-13-6](works/audit-2026-12-13/decisions.md)); the missing-`_meta` fault is go-sdk issue [#1583](https://github.com/modelcontextprotocol/go-sdk/issues/1583); when it is answered, unskip or drop `TestWireMissingMetaIsInvalidParams` ([mcp-spec-2026-07-28-8](works/mcp-spec-2026-07-28/decisions.md)).

Also open, from `embed-providers`: `captureTitle` cuts a title before `<private>` blocks are replaced, so a cut inside a block stores private text in the title (U4b keeps it from a hosted provider).

## Pages

- [product](product.md): what memorycard does and its rules.
- [technology](technology.md): the stack, how a change is checked, delivery and versions.
- [skills](skills.md): the tools used for each job of building it.
- [works](works/): each work with its decisions and, when it had one, its spec. The first nine were built before the playbook as the feature documents of `odd/tasks/` of this repository, and moved here on 2026-12-06 ([audit-2026-12-06-2](works/audit-2026-12-06/decisions.md)).

Last audit: 2026-12-13, after work plugin-version-guard. Contradictions: 3, resolved: 3.
