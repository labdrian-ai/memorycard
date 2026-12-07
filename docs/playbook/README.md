# Playbook wiki

The source of truth for this repository: what the product is, the decisions behind it, and the work in progress. It holds only what the code does not say; for how the code is built, read the code.

Project owner: Andres Frei.

Every statement is Decided (a row of a work's `decisions.md`, with the decider's words), Proposed (waiting for the owner), or Open.

## The product

memorycard is a local-first persistent memory for coding agents: one Go binary and one SQLite file, served over MCP and a CLI, so agents save and search memories by meaning across sessions and agents, with no service or cloud account (audit-2026-12-04-2). [product.md](product.md) says what it does.

## Open work

- Deliver v0.4.0: branch `feat/claude-code-plugin` and annotated tag `v0.4.0` (on `64f2f11`) exist only locally. The GitHub account `andresfrei` has no write access to `labdrian-ai/memorycard`, which another person administers, and `gh` is not installed. Next: the owner gets Write access or makes a fork, then push the branch and tag and open the pull request to `main`.
- v0.5, work [mcp-spec-2026-07-28](works/mcp-spec-2026-07-28/spec.md): comply with MCP specification 2026-07-28. Spec accepted (mcp-spec-2026-07-28-5). U1 done (go-sdk v1.9.0) on branch `feat/mcp-spec-2026-07-28`, cut from `feat/claude-code-plugin`. U2 done; finding (a) is a go-sdk fault whose issue the owner opens (mcp-spec-2026-07-28-8). U3 done; U4 built. Next: the live check of U4 (Claude Code with the plugin shows the server connected and its six tools in `/mcp`), then close the work.

Last audit: 2026-12-05, after work claude-code-plugin. Contradictions: 1 found, 1 resolved.

## Pages

| Page | What it holds |
|------|---------------|
| [product.md](product.md) | What the product does, for whom, and the rules decided |
| [technology.md](technology.md) | Each technology, why it was chosen, delivery, and versioning |
| [skills.md](skills.md) | The skill the agent uses for each job of this repository |
| `works/<work>/` | Per work: `spec.md`, its definition and units, and `decisions.md` |

The wiki started on 2026-12-04, from scratch; the earlier process folder `odd/` was deleted and git keeps it (audit-2026-12-04-1).
