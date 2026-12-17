# Learned: repeated-questions

- With the embedder on, a learning repeated at a cosine of 0.89 or above is not saved as a memory; its text is only in the `events` rows with tool `capture`, so counting active learnings undercounts repeated facts.
- In a `context` event the first `digest` ids are digest lines, shown whatever the question was; only the ids after them are hits for the query.
- `CONTRIBUTING.md` asks for the issue before writing code, not before the pull request; `topic-index-6` is the precedent for recording an exception.
- `events.tool` has no check constraint and `usage` counts per memory only `search`, `context` and `get`, so a new tool name needs no migration and does not change the figures per memory.
- `plugin/hooks/session-start-context.sh` sends the stderr of `memorycard context` to `/dev/null`, so a warning from the digest is never seen at session start.
