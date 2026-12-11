# memorycard

A local-first persistent episodic memory for coding agents: one Go binary, one SQLite file, six MCP tools, search by meaning with a keyword boost.
Owner: Adrian Labrador (labdrian-ai).

## Open work

[embed-providers](works/embed-providers/spec.md): the embedding provider becomes a setting (ollama, OpenAI, Gemini). Defined by Andres Frei on 2026-12-11, on the branch `feat/embed-providers`. U1 to U4b are built, and U4c with a record of the first use that decisions 13 and 14 replace by a mark per memory. Until U4d is built, do not run this branch with a hosted provider on a real store: `embed` of one model replaces the vectors of another. Next: finish U4c, then U4d (no overwriting). Before the pull request, `CONTRIBUTING.md` asks for an issue that agrees the approach with Adrian Labrador; not opened yet. U6 needs the owner's OpenAI and Gemini keys.

`v0.5.1` ([visible-on-save](works/visible-on-save/spec.md)) was released and installed on the owner's machine on 2026-12-10, with backups of the store and the 0.5.0 binary under `~/.memorycard/`. Further chunks of long memories stay pending ([visible-on-save-4](works/visible-on-save/decisions.md)).

Next, in order:

1. After one or two weeks of log (a proposed period, not decided), read `memorycard usage` and `memorycard duplicates`; archiving is the owner's call. The log started on 2026-12-07, so not before 2026-12-14.
2. Then define the next axis of the improvement, the playbook work as an episode or the episode per session ([audit-2026-12-06-1](works/audit-2026-12-06/decisions.md)).

Also open: `capture` cuts a learning's title before `<private>` blocks are replaced, so a cut inside a block stores private text in the title (`captureTitle`, found on 2026-12-11; U4b keeps it from a hosted provider, the stored title is not fixed).

Also open: the missing-`_meta` fault is go-sdk issue [#1583](https://github.com/modelcontextprotocol/go-sdk/issues/1583); when it is answered, unskip or drop `TestWireMissingMetaIsInvalidParams` ([mcp-spec-2026-07-28-8](works/mcp-spec-2026-07-28/decisions.md)).

## Pages

- [product](product.md): what memorycard does and its rules.
- [technology](technology.md): the stack, how a change is checked, delivery and versions.
- [skills](skills.md): the tools used for each job of building it.
- [works](works/): every work, each with its spec and its decisions. The nine older than the playbook came from `odd/tasks/` ([audit-2026-12-06-2](works/audit-2026-12-06/decisions.md)).

Last audit: 2026-12-07, after work resolve-import-key. Contradictions: 6, resolved: 6.
