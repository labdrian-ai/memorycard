# Playbook wiki

The source of truth for this repository: what the product is, the decisions behind it, and the work in progress. It holds only what the code does not say; for how the code is built, read the code.

Project owner: Andres Frei.

Every statement is Decided (a row of a work's `decisions.md`, with the decider's words), Proposed (waiting for the owner), or Open.

## The product

memorycard is a local-first persistent memory for coding agents: one Go binary and one SQLite file, served over MCP and a CLI, so agents save and search memories by meaning across sessions and agents, with no service or cloud account (audit-2026-12-04-2). [product.md](product.md) says what it does.

## Open work

[claude-code-plugin](works/claude-code-plugin/spec.md): memorycard's own Claude Code plugin. Next: the live check of U1 and U3 (needs the `memorycard` binary installed), then close.

Last audit: 2026-12-04, after work none (adoption). Contradictions: 1 found, 1 resolved.

## Pages

| Page | What it holds |
|------|---------------|
| [product.md](product.md) | What the product does, for whom, and the rules decided |
| [technology.md](technology.md) | Each technology, why it was chosen, delivery, and versioning |
| [skills.md](skills.md) | The skill the agent uses for each job of this repository |
| `works/<work>/` | Per work: `spec.md`, its definition and units, and `decisions.md` |

The wiki started on 2026-12-04, from scratch; the earlier process folder `odd/` was deleted and git keeps it (audit-2026-12-04-1).
