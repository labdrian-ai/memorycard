# memorycard

A local-first persistent episodic memory for coding agents: one Go binary, one SQLite file, six MCP tools, search by meaning with a keyword boost.
Owner: Adrian Labrador (labdrian-ai).

## Open work

Nothing is being built. The release `v0.5.2` is prepared on the branch `chore/release-0.5.2` (the version raised in `plugin.json` and `README.md`, on top of the work [plugin-version-guard](works/plugin-version-guard/spec.md) and the audit of 2026-12-13) and waits for the owner's push, pull request, merge and tag; the tag push is the first to run the guard of `plugin-version-guard`. `v0.5.1` ([visible-on-save](works/visible-on-save/spec.md), pull requests [#36](https://github.com/labdrian-ai/memorycard/pull/36) and [#37](https://github.com/labdrian-ai/memorycard/pull/37)) was released and installed on the owner's machine on 2026-12-10, with backups of the store and the 0.5.0 binary under `~/.memorycard/`. `embed` was stopped once the pending memories had a vector, so further chunks of long memories stay pending ([visible-on-save-4](works/visible-on-save/decisions.md)).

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
