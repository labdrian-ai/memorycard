# memorycard

A local-first persistent episodic memory for coding agents: one Go binary, one SQLite file, six MCP tools, search by meaning with a keyword boost.
Owner: Adrian Labrador (labdrian-ai).

## Open work

[embed-providers](works/embed-providers/spec.md): the embedding provider becomes a setting (ollama, OpenAI, Gemini). Defined by Andres Frei on 2026-12-11, on the branch `feat/embed-providers`. U1 and U2 are built. Until U4 is built, do not run this branch with a hosted provider on a real store: `embed` would send every memory, unredacted. Next: U3, Gemini, which reuses the shared helpers of `internal/embed/http.go`; then U4, whose load is evaluated before its brief. Before the pull request, `CONTRIBUTING.md` asks for an issue that agrees the approach with Adrian Labrador, since it adds a feature, a table and an exception to "no cloud account"; not opened yet. U6 needs the owner's OpenAI and Gemini keys.

`v0.5.1` ([visible-on-save](works/visible-on-save/spec.md), pull requests [#36](https://github.com/labdrian-ai/memorycard/pull/36) and [#37](https://github.com/labdrian-ai/memorycard/pull/37)) was released and installed on the owner's machine on 2026-12-10, with backups of the store and the 0.5.0 binary under `~/.memorycard/`. `embed` was stopped once the pending memories had a vector, so further chunks of long memories stay pending ([visible-on-save-4](works/visible-on-save/decisions.md)).

Next, in order:

1. After one or two weeks of log (a proposed period, not decided), read `memorycard usage` and `memorycard duplicates`; archiving is the owner's call. The log started on 2026-12-07, so not before 2026-12-14.
2. Then define the next axis of the improvement, the playbook work as an episode or the episode per session ([audit-2026-12-06-1](works/audit-2026-12-06/decisions.md)).

Also open: the missing-`_meta` fault is go-sdk issue [#1583](https://github.com/modelcontextprotocol/go-sdk/issues/1583); when it is answered, unskip or drop `TestWireMissingMetaIsInvalidParams` ([mcp-spec-2026-07-28-8](works/mcp-spec-2026-07-28/decisions.md)).

## Pages

- [product](product.md): what memorycard does and its rules.
- [technology](technology.md): the stack, how a change is checked, delivery and versions.
- [skills](skills.md): the tools used for each job of building it.
- [works](works/): the nine works built before the playbook, each with its spec and its decisions. They were the feature documents of `odd/tasks/` of this repository, moved here on 2026-12-06 ([audit-2026-12-06-2](works/audit-2026-12-06/decisions.md)).

Last audit: 2026-12-07, after work resolve-import-key. Contradictions: 6, resolved: 6.
