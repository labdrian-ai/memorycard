# memorycard

A local-first persistent episodic memory for coding agents: one Go binary, one SQLite file, six MCP tools, search by meaning with a keyword boost.
Owner: Adrian Labrador (labdrian-ai).

## Open work

[embed-providers](works/embed-providers/spec.md): the embedding provider becomes a setting (ollama, OpenAI, Gemini), on the branch `feat/embed-providers`. U1 to U5 are built. U6 is paused: both providers work with real calls and invented texts; nothing of the store has been sent. Open: which memories to send to measure (the store grew from 536 to 1264, mostly one project). Before the pull request, `CONTRIBUTING.md` asks for an issue that agrees the approach with Adrian Labrador; not opened yet.

Then, in order:

1. From 2026-12-14 (a proposed date; on Andres Frei's machine the log starts on 2026-12-13, with 0.5.1, so from 2026-12-27), read `memorycard usage` and `memorycard duplicates`; archiving is the owner's call.
2. Define the next axis: the playbook work as an episode, or the episode per session ([audit-2026-12-06-1](works/audit-2026-12-06/decisions.md)).

Also open:

- `captureTitle` cuts a title before `<private>` blocks are replaced, so a cut inside a block stores private text in the title (U4b keeps it from a hosted provider).
- Missing `_meta`, go-sdk issue [#1583](https://github.com/modelcontextprotocol/go-sdk/issues/1583): when answered, unskip or drop `TestWireMissingMetaIsInvalidParams` ([mcp-spec-2026-07-28-8](works/mcp-spec-2026-07-28/decisions.md)).
- Further chunks of long memories stay pending ([visible-on-save-4](works/visible-on-save/decisions.md)).

## Pages

- [product](product.md): what memorycard does and its rules.
- [technology](technology.md): the stack, how a change is checked, delivery and versions.
- [skills](skills.md): the tools used for each job of building it.
- [works](works/): every work, each with its spec and its decisions. The nine older than the playbook came from `odd/tasks/` ([audit-2026-12-06-2](works/audit-2026-12-06/decisions.md)).

Last audit: 2026-12-07, after work resolve-import-key. Contradictions: 6, resolved: 6.
