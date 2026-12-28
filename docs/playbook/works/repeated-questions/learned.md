# Learned: repeated-questions

- `capture` writes its event only when `Save` returns `ActionNearDuplicate` (`internal/cli/capture.go`), which needs the embedder on. An item that is not skipped as a near-duplicate leaves no event, so `repeats` cannot count a fact that was saved again word for word.
- `LogEvent` redacts only closed `<private>` blocks (`redaction.Private`), not credentials, so the log may hold one pasted into a search: whatever prints the log has to redact it, as `repeats` does since 2026-12-28 and `usage` does not.
- `Save` refuses an empty project (`ErrNoProject`), so only an event can be of no project. The `project != ''` of the events query is the one a test can pin; the same condition in the memories and capture queries of `Repeats` cannot be reached through `Save`.
- `TestRepeatLinked` once passed with any fraction between 1/3 and 1/2, because its cases sat at 2 of 4 and 2 of 6. A rule that was measured at a value needs a case on each side of it, and one exactly on it.
