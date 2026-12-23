# memorycard

A local-first persistent episodic memory for coding agents: one Go binary, one SQLite file, six MCP tools, search by meaning with a keyword boost.
Owner: Adrian Labrador (labdrian-ai).

## Open work

- [wait-and-leftovers](works/wait-and-leftovers/spec.md): merged on 2026-12-23 in pull request [#66](https://github.com/labdrian-ai/memorycard/pull/66), for `v0.11.0`; what it leaves out is in its spec.
- [recall-and-loss](works/recall-and-loss/spec.md): merged on 2026-12-23 in pull request [#64](https://github.com/labdrian-ai/memorycard/pull/64), for `v0.10.0`; what is left is in its spec.
- [repeated-questions](works/repeated-questions/spec.md): closed on 2026-12-17; pull request [#55](https://github.com/labdrian-ai/memorycard/pull/55), with the fixes of its review of 2026-12-21, merged that day and installed as `v0.9.0`; two decisions are left in its spec. U3, closing a topic, is defined again only if `repeats`, run by hand, fills with topics already seen ([repeated-questions-7](works/repeated-questions/decisions.md)).
- [session-episode](works/session-episode/spec.md): installed as `v0.8.0`; one check is left in its spec.
- [embed-providers](works/embed-providers/spec.md): U6b and two faults in stored titles are left in its spec.
- [topic-index](works/topic-index/spec.md): the hook, on the local branch `feat/topic-index-hook`, waits for Adrian Labrador (issue #41).
- [measure-and-clean](works/measure-and-clean/spec.md): archiving what `usage` and `duplicates` show is the owner's call.
- Further chunks of long memories ([visible-on-save-4](works/visible-on-save/decisions.md)).
- To define: the playbook work as an episode ([audit-2026-12-06-1](works/audit-2026-12-06/decisions.md)).
- Overlay repository: two owner rules and two sections as skills ([audit-2026-12-13-6](works/audit-2026-12-13/decisions.md)).
- When go-sdk issue [#1583](https://github.com/modelcontextprotocol/go-sdk/issues/1583) is answered, unskip or drop `TestWireMissingMetaIsInvalidParams` ([mcp-spec-2026-07-28-8](works/mcp-spec-2026-07-28/decisions.md)).

## Pages

[product](product.md), [technology](technology.md), [skills](skills.md), and [works](works/), each work's decisions and spec; the first nine predate the playbook ([audit-2026-12-06-2](works/audit-2026-12-06/decisions.md)).

Last audit: 2026-12-17, after work repeated-questions. Contradictions: 0, resolved: 0.
