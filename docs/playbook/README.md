# memorycard

A local-first persistent episodic memory for coding agents: one Go binary, one SQLite file, six MCP tools, search by meaning with a keyword boost.
Owner: Adrian Labrador (labdrian-ai).

## Open work

[measure-and-clean](works/measure-and-clean/spec.md), the first axis of the audit ([audit-2026-12-06-1](works/audit-2026-12-06/decisions.md)): a log of what search returns and what the agent opens, and a gate in `capture` against near-duplicate learnings. Accepted 2026-12-07; U1 (schema v5 and the writing of the log), U2 (the read-only `usage` verb) and U3 (the read-only `duplicates` verb and the threshold, 0.89) are done on branch `feat/measure-and-clean`. Next: unit U4, the gate in `capture`; first ask the owner the question under "Open" in the spec (the gate can skip a correction).

## Pages

- [product](product.md): what memorycard does and its rules.
- [technology](technology.md): the stack, how a change is checked, delivery and versions.
- [skills](skills.md): the tools used for each job of building it.
- [works](works/): the nine works built before the playbook, each with its spec and its decisions. They were the feature documents of `odd/tasks/` of this repository, moved here on 2026-12-06 ([audit-2026-12-06-2](works/audit-2026-12-06/decisions.md)).

Last audit: 2026-12-07, after work resolve-import-key. Contradictions: 6, resolved: 6.
