# visible-on-save

Learned: 2026-12-10

Delivery: one branch and one pull request per work.

## What and why

A memory without a vector cannot be returned by a search by meaning, and a session summary is also left out of the keyword leg by default, so a summary without a vector is not returned at all. `session ingest` saves without embedding, and nothing on the owner's machine runs `embed` afterwards. On 2026-12-10, 236 active memories had no vector, and 10 of the 11 session summaries created since 2026-12-07 were among them.

The change: a session summary gets the vector of its first window (title and first 1500 characters) when it is saved, and pending memories are caught up by the commands that already run, with no new process, timer, or hook. ([visible-on-save-1](decisions.md))

## Behaviour

1. `session ingest` saves the summary first, then embeds the first window of each of its parts, waiting at most the 10 s `capture` already waits. When the embedder is off, down, or slow, the summary stays saved without a vector and the command exits 0, as today.
2. In what remains of those 10 s, `session ingest` and `capture` embed the first window of other active memories that have no vector, newest first. Their own memories come first.
3. `embed` embeds the first window of every pending memory before it embeds any further chunk. It still ends with nothing pending.

Unchanged: `save --defer-embed` and `import engram` save without embedding; the MCP tools save as today; ranking is untouched.

This changes S9 of [episodic-capture](../episodic-capture/spec.md), which has `session ingest` save without embedding to return in under 1.5 s.

## Out of scope

- A background worker in the MCP server, a timer, or a new hook.
- Dropping the vectors of further chunks. Open: measured below on the gold sets only, not on LongMemEval.
- The possible double save when the two capture hooks run at once; measured the same day, it does not happen ([claude-code-plugin](../claude-code-plugin/spec.md)).
- Running `embed` on the owner's store: an install step, decided at the release.

## Technology and skills

Nothing new.

## Measured

On 2026-12-10, on copies of the store, with `bge-m3` on CPU (i9-12900H).

- One full window: 1.8 s warm, 3.4 s with the model unloaded. A short learning: 0.3 s. Eight full windows in one request: 14.4 s.
- A throwaway prototype of behaviour 1, model unloaded: `session ingest` took 2.3 s, and the new summary was first for a Spanish and for an English query by meaning. With 0.5.0 neither query returned it.
- The first window of 236 pending memories: 334 s. A full `embed` was stopped after 16 memories in 635 s.
- With the 8,904 further-chunk vectors of 2,632 memories deleted, hit@5 on `gold`, `gold2`, `gold3`, `gold5` was 85, 80, 91 and 83 %, the same as with them.

On the built branch, the same day: on a store copy with 236 pending memories, one `session ingest` took 10.0 s and embedded its summary and 4 others, and the summary was first for a Spanish and for an English query by meaning. `mc-accept` gave hit@5 85, 80, 91 and 83 % with `main` and with the branch.

At the close, the same day: a `capture` started 3 s after 1, 3 and 6 others, with 236 pending memories, still skipped its 3 near-duplicates every time. It took 10.0 s with the branch, against 0.7 to 2.0 s with `main`, as long as there is a backlog.

## Units

| Unit | What | Check | Status |
|---|---|---|---|
| U1 | Behaviour 1 | Written first and seen failing: after `session ingest` the summary and every part have a vector; with a failing or hanging embedder the summary is saved, and the command exits 0 within the limit. The `session ingest` half of `TestIngestAndDeferredSaveLeaveNoVector` changes; the `--defer-embed` half stays. | Done |
| U2 | Behaviour 3 | With a long and a short pending memory, every first window reaches the embedder before any further chunk, and `embed` ends with none pending. | Done |
| U3 | Behaviour 2 | A pending memory has a vector after a later `session ingest` or `capture`; with a slow embedder the command ends within the limit, with its own memories embedded first. | Done |

## Done when

- `go vet ./...`, `go test ./...` and `CGO_ENABLED=0 go build ./cmd/memorycard` pass.
- On a store copy, a newly ingested session summary is returned by a default search by meaning.
- `mc-accept` on the four gold sets, base build against branch build, each on its own copy: the same hit@5.
- The `reviewer` agent has read the change: it touches stored data and a hook.
- `README.md` and `memorycard help` describe the new behaviour.
