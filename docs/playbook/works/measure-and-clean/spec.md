# measure-and-clean

Status: Accepted on 2026-12-07 ([measure-and-clean-6](decisions.md)); all four units done and the work closed on 2026-12-07. Branch: `feat/measure-and-clean`. Delivery: one branch and one pull request per work ([audit-2026-12-06-4](../audit-2026-12-06/decisions.md)).
Learned: 2026-12-07

## What and why

The first axis of the improvement of memorycard ([audit-2026-12-06-1](../audit-2026-12-06/decisions.md)), in two halves:

1. **Measure.** A log of what `search` and `context` return and what the agent opens, so there is a yardstick for later changes.
2. **Clean.** A gate in `capture` that skips a learning almost identical to one already stored, and a read-only list of the near-duplicates and never-returned learnings already there.

Why: today nothing says whether a memory is ever found. On a `.backup` copy of the store (2026-12-07), 2025 of 2065 active learnings have `use_count = 0`, but that counts only `get`, and a learning averages 176 characters, so a search snippet often shows most of it and the agent has no reason to open it. For learnings the signal is "returned", not "opened", and nothing records it.

## Decided

- The log is a table in the same store, schema v5. ([measure-and-clean-1](decisions.md))
- The log keeps the full query text. ([measure-and-clean-2](decisions.md))
- Near-duplicate: skip and name the matched memory. ([measure-and-clean-3](decisions.md))
- Low value is measured, not guessed by text rules. ([measure-and-clean-4](decisions.md))
- The work includes a read-only list of the near-duplicates already stored. ([measure-and-clean-5](decisions.md))
- The threshold of the gate is a cosine of 0.89. ([measure-and-clean-7](decisions.md))
- A learning with a number the similar memory lacks is saved: it may be a correction. ([measure-and-clean-8](decisions.md))
- `usage` lists the learnings the gate skipped. ([measure-and-clean-10](decisions.md))

## Proposed

Accepting the spec accepts these; each is a choice the owner has not been asked about.

- **Who writes the log.** The entry points (the MCP handlers and the CLI verbs `search`, `context`, `get`), not `memory.Service`, so `mc-bench`, `mc-accept` and the tests do not fill it.
- **An event** holds the time, the tool, the project, the query text, and either the returned ids with their rank or the opened id. A failed log write never fails the call.
- **Capture skips are logged** in the same table (item text, matched id, score), so the gate can be audited; without that a skipped item is gone.
- **The gate** compares against active memories of the same project, of any type. Without an embedder it does only the exact-content check it does today.
- **Two new CLI verbs, no new MCP tool.** The six MCP tools stay as they are: each definition costs context in every agent session. Provisional names: `usage` (the log summary and the learnings never returned) and `duplicates` (groups of near-duplicates already stored).
- **No retention** in this work. An estimate, not a measurement: 100 events a day at about 300 bytes is about 11 MB a year.

## Out of scope

The other two axes of the audit (the playbook work as an episode, the episode per session); archiving anything automatically; text rules for low value; an LLM judge in `capture`; changes to search ranking; a new MCP tool; pruning the log.

## Technology and skills

Same stack, no new dependency ([technology](../../technology.md)). No new skill.

## Done when

Every unit's check passes, and on a copy of the store `mc-accept` on the gold sets gives the same metrics as the base build, because logging must not change retrieval. `go vet ./...`, `go test ./...` and `CGO_ENABLED=0 go build ./cmd/memorycard` pass. No check touches `~/.memorycard/memory.db`; they work on a `.backup` copy ([audit-2026-12-06-5](../audit-2026-12-06/decisions.md)).

## Units

Each fits one short session. U3 and U4 depend on U1; U4 uses the threshold U3 measures; U2 can come any time after U1.

| Unit | What | Check |
|---|---|---|
| U1 | Schema v5 with the events table; the entry points write an event for `search`, `context` and `get`. | A migration test from v4 keeps every row. A test per tool: one event with project, query, returned ids with rank (or the opened id). A failing log write does not fail the call. `mc-bench` and `mc-accept` write no event. |
| U2 | `usage`, read-only: events per tool, returned against opened per memory, and the learnings never returned in a period. | Tests on a fixture store. The verb writes no row and does not touch `use_count`. |
| U3 | `duplicates`, read-only: groups of active learnings at or above a similarity; and the threshold the gate will use, chosen from the pairs of a store copy. | Tests on a fixture. The threshold is recorded as a decision with the numbers measured: pairs per band, and a sample of each band read by the owner. |
| U4 | The gate in `capture`: skip a near-duplicate and print `skipped (near-duplicate of #N): <title>`; count it in the closing line; log the skip. | Tests: a near-duplicate is skipped and names its id; a distinct learning is saved; with no embedder the result equals today's. The existing `capture` tests pass unchanged, except two fixtures ([measure-and-clean-9](decisions.md)). |

## Progress

- **U1: done, 2026-12-07.** `go vet ./...`, `go test ./...` and `CGO_ENABLED=0 go build ./cmd/memorycard` pass. On a `.backup` copy of the store (6281 memories) the migration from v4 to v5 kept every row and `search`, `get` and `context` each wrote one event. The reviewer read the change; its four findings were fixed. What U1 built, as Proposed choices the owner may change (not Decided):
  - The table is `events(id, at, tool, project, query, ids, digest, score)`; `ids` is a JSON array in the order shown, and `score` is there for the skips of U4.
  - A `context` call is one event: `ids` holds the digest lines, then the hits for the query, and `digest` counts the digest lines. A digest line is shown whether or not the query matches it, so U2 must not count it as a search finding the memory.
  - The log write waits at most one second for the store's write lock, so a long write by another process cannot hold up a search or a context.
  - A `<private>` block in a query is redacted in the log, as `save` does.
  - `mem_search` and `mem_context` stay declared read-only to clients although they now write the log.
- **U2: done, 2026-12-07.** `memorycard usage [--project P] [--since D] [--until D] [--limit N]`. `go vet ./...`, `go test ./...` and `CGO_ENABLED=0 go build ./cmd/memorycard` pass. Run on a `.backup` copy of the store it added no event and left `use_count` as it was. The reviewer found no counting error and three omissions that could mislead an archive decision; all three were fixed. Proposed choices the owner may change (not Decided):
  - "Returned" is a search result or a context query hit, never a digest line.
  - `--project` selects memories by their own project, so a search over every project counts for them; the events per tool are those made for the project.
  - "Never returned" covers the active learnings created by the end of the period. A line is marked `opened N`, `pinned` or `not embedded` when it is so; none of these removes it from the list.
  - Each list shows 20 lines by default, `--limit 0` shows all.
  - On that copy, 79 active learnings had no vector: a search by meaning cannot reach them until `memorycard embed` runs on the store, which no unit does.
- **U3: done, 2026-12-07.** `memorycard duplicates [--project P] [--min C] [--limit N]`. `go vet ./...` and `go test ./...` pass. Proposed choices the owner may change (not Decided):
  - Learnings are taken oldest first, and each repeats the first learning of an earlier group or starts its own, so a chain of small differences never joins two unlike learnings.
  - The list compares learnings with learnings only; the gate of U4 compares with active memories of any type. On the copy no learning at 0.89 or above had a closest memory of another type.
  - `duplicates` needs the embedder on, for the model name; it does not call it.
  - `Save` keeps its own `possible duplicate` hint at 0.97.
- **The threshold, measured on a `.backup` copy**, 1988 embedded active learnings (79 not embedded, and 142 other active memories without a vector, were left out). A pair is a learning and an older active memory of its project. At 0.89 `duplicates` lists 30 repeats in 24 groups; the count below is 32 because it compares with every older memory, not only with the first of a group. The owner was shown pairs at the borders of the options and the path of a local sample of every band; the sample holds private memory text, so it is not in the repository.

  | Cosine | Pairs | Learnings whose closest older memory is in the band | Learnings skipped with the threshold at the band floor | Pairs read, as judged by Claude |
  |---|---|---|---|---|
  | 0.99 or more | 0 | 0 | 0 | none to read |
  | 0.97 to 0.99 | 1 | 1 | 1 | all, same fact |
  | 0.95 to 0.97 | 3 | 3 | 4 | all, same fact |
  | 0.93 to 0.95 | 6 | 6 | 10 | all, same fact |
  | 0.91 to 0.93 | 10 | 8 | 18 | all, same fact |
  | 0.89 to 0.91 | 18 | 14 | 32 | all, same fact |
  | 0.87 to 0.89 | 25 | 13 | 45 | 8, same fact, two with new information |
  | 0.85 to 0.87 | 47 | 27 | 72 | 8, three state different facts |
  | 0.83 to 0.85 | 63 | 32 | 104 | 8, two state different facts |
  | 0.80 to 0.83 | 151 | 55 | 159 | 8, several state different facts |
- **U4: done, 2026-12-07.** `go vet ./...`, `go test ./...` and `CGO_ENABLED=0 go build ./cmd/memorycard` pass. With the real embedder on a `.backup` copy, a rewording of a stored learning was skipped at 0.986 and logged, and the same text with a new number was saved. The reviewer found two ways to lose a learning (an embedder slower than the hook's 20 s, and a failed log write) and a difference when the embedder fails; the three were fixed. Proposed choices the owner may change (not Decided):
  - `capture` waits at most 10 s for the embedder, then saves without the gate. Measured here with the model loaded: 0.5 s for 3 texts, 2 s for 16.
  - A near-duplicate whose log row cannot be written is saved.
  - Numbers are compared as a set over title and body. So a correction is still skipped when the older memory holds all its numbers: it changes none, swaps two, or uses a number found there for something else (the 5 of `v5`).
  - The comparison is of the first 1500 characters of each text; the numbers are looked for in the whole memory.
- **Close, 2026-12-07.** `go vet ./...`, `go test ./...` and `CGO_ENABLED=0 go build ./cmd/memorycard` pass. `mc-accept` on `gold`, `gold2`, `gold3` and `gold5` (`-include-old=false -project @target -hybrid`), each build on its own `.backup` copy: the branch gives the same metrics as `main` at 771c6a1, latency aside. Both miss the same absolute thresholds of v0. The reviewer read the whole work and found no blocker; fixed from its findings: the README still described schema v4, the label of the `queries` line of `usage` claimed more than it counts, `usage` took a vector of another model as embedded, and nothing listed the skipped learnings ([measure-and-clean-10](decisions.md)).
- **2026-12-14.** `usage` and `duplicates` on the owner's store showed 31 repeats, and 2242 of 2279 learnings never returned. Archiving them is the owner's call ([measure-and-clean-5](decisions.md)).
