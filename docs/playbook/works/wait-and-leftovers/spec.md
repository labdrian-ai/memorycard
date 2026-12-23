# wait-and-leftovers

Status: Accepted on 2026-12-23 ([wait-and-leftovers-4](decisions.md)); Branch: `feat/wait-and-leftovers`. U1 to U4 are built, reviewed and merged on 2026-12-23 in pull request [#66](https://github.com/labdrian-ai/memorycard/pull/66), for `v0.11.0`.

Delivery: one branch and one pull request per work.

## What and why

The second work out of the review of 2026-12-23, whose first was [recall-and-loss](../recall-and-loss/spec.md). For the agents that search and save: a search no longer waits behind the embedding of other memories, an outdated document leaves search whole, a correction of case is kept, and credential redaction neither cuts a summary nor misses common tokens.

## Decided

- `keep_alive` is documented, not sent. ([wait-and-leftovers-1](decisions.md))
- A document in parts is superseded, archived and restored whole. ([wait-and-leftovers-2](decisions.md))
- In doubt, redact. ([wait-and-leftovers-3](decisions.md))

## Units

The units change different code and none uses another. U2 and U4 both edit `save.go` and `ops.go`, so they are built one after the other.

### U1. A search does not wait behind a batch

- The ollama embedder sends one text per request, whatever the caller passes. Hosted providers keep their batches.
- A query to ollama has 15 seconds; after that the search answers in lexical mode and says so, as it does today when ollama is down. A document keeps the 60 s it has, now for each text, so with a slow ollama the save of a very long memory may wait longer than before.
- A `capture` that runs out of its 10 s keeps the vectors it has: those learnings are checked against the store and found by meaning, and the rest stay pending. ([wait-and-leftovers-5](decisions.md))
- `README.md` explains `OLLAMA_KEEP_ALIVE`: what a cold model costs a search, and the RAM a longer time takes.

Measured in the review: a search issued during an 8-text request took 14.6 s, and 1.4 s with the same texts sent one by one, in the same total time (one run each). In use, 3 of 87 searches took over 5 s, the longest 48.6 s.

Why not a shorter limit: measured on 2026-12-23 with ollama 0.20.3, a request cut while the model loads cancels the load, so a limit under the load time would leave every search lexical. The slowest load seen, query included, took 6.2 s.

Check:

- With a fake server: one text per request with the order kept, a failure in the middle, and the limit of a query and not of a document.
- With ollama, on a store copy, 5 searches during `embed` before and after: every one after answers by meaning, and their median is under 3 s. One search with the model unloaded answers by meaning.
- `capture` of 8 learnings: idle, all 8 get a vector; while `embed` runs, the ones embedded within its 10 s keep theirs.

### U2. A document in parts is one document

- A document is the set of memories of one project and scope whose titles, now or in the version history, are the same but for `(part i/N)` with the same N, and whose keys derive from one base key, moved keys of the importer included. The base key and N come from the named part, whichever it is. Without a topic key, the parts also share their creation time.
- `supersedes` marks the named part whatever its status, as today, and every other active part, as superseded by the part with its number in the new memory, or by its first part when the two have a different number of parts. A memory the save wrote or reused is never marked: when the named part is one of them, the save is refused, as today.
- `mem_update` with `archive` archives every active part, or restores every archived one. Parts left over from a longer version have another N, so they do not come back. Parts archived by hand one at a time do.
- A memory whose title lost its part number is still a part when that edit kept the text; so is a later part whatever changed. When the title and the text of part 1 changed, it may be one memory now: only it changes, with a warning when other parts are active. Each superseded part names the part that took its place, so a new version joins the parts it kept from the version it replaced.
- When two memories claim the same part, or a part is missing, only the named part changes and the answer says why.
- The answer lists the ids it acted on.
- Going back to an earlier fact ([recall-and-loss](../recall-and-loss/spec.md), U4) holds with documents in parts on either side.

Measured in the review: superseding part 1 of 4 left 3 parts active, and the outdated part 2 ranked first. The store has 167 documents in parts, 126 of them active; one was superseded and its other parts had been archived by hand.

Check: tests for each action from the first and from a later part; with a key, a moved key and none; with an edited title; with two documents of the same title; for a new version that reuses old parts; and for restoring after the document shrank. On a store copy, how many documents are found whole, with 20 compared by hand. Result on 2026-12-23: 166 documents whole, 20 of 20 as expected; the 7 parts found uncertain are archived leftovers of longer versions; 5 ms for each lookup.

### U3. Credential redaction

- A private-key header with no end redacts the header and what follows while it looks like a key: base64 lines, `Proc-Type` and `DEK-Info` lines, blank lines between them, also when quoted, indented or with escaped line breaks. The rest of the text stays.
- Added formats, with prefixes checked on 2026-12-23: [GitLab](https://docs.gitlab.com/security/tokens/) (`glpat-`, `gldt-`, `glrt-`), [Slack](https://docs.slack.dev/authentication/tokens) (`xoxb-`, `xoxp-`, `xapp-`, `xoxe`), [Stripe](https://docs.stripe.com/keys) (`sk_live_`, `rk_live_`, `sk_test_`) and [Google](https://docs.cloud.google.com/docs/authentication/api-keys) (`AIza`).
- `NAME: value` is redacted in any case when the name is or ends in `password`, `passwd`, `secret`, `key` or `token`, in snake, hyphen or camel case, such as `access_token` or `apiKey`. The value has to be on the same line. After `password` and `passwd` it is the rest of the line; after the others it is the first word.
- In `NAME=value`, a value that is only digits is let through when the name holds `key` or `token`, such as `max_tokens = 4096`; not when it holds `password` or `secret`.

Measured on 2026-12-23 on a store copy: over 976 session summaries, the colon rule would redact 3 bare `key:` or `token:`, 2 compound names and no password. Over all 7,144 memories, as sent to a hosted provider, 28, 9 and 9. So the bare names need no rule of their own. Built, with both rules of names: 8 of 986 summaries of the store changed, 39 of 417 in the transcripts and 76 of 7,175 memories, nearly all an ordinary word after `topic key:` or `API key:`, or a number let through. In the review, 1 of 331 summaries had a header with no end, and no leaked credential was found.

Check: a table test with texts to redact and texts to keep, every case above included; the count of what changes over the summaries and transcripts, with every change up to 50 read. The text never leaves the machine. Added after the review: the old and the new code over 180,000 invented combinations, to find what only the new one lets through; 41, all a token glued to a name.

### U4. A correction of case or spacing is kept

- A save by topic key, or a `mem_update`, whose text differs from the stored one only in case or spacing updates the memory with a version. Spaces at the end of a line do not count as a difference.
- The content hash, the duplicate check and the keys of learnings do not change: no migration. Such an edit skips the duplicate check, since a superseded copy may hold the same hash.
- `KeepExisting` still keeps what is there.

Check: tests for the save, the update, the title, space at the end of a line, a mirror saved again with the same text, and a memory with a superseded copy.

## Out of scope

- Links that `import engram` brings (a replaced document in parts): they still mark only its first part.
- One `embed` process at a time: three at once embed the same texts three times, but no effect in use was shown, and U1 takes away the long waits.
- A deadline for the embedding inside `mem_save`.
- Redacting what other save paths store ([episodic-capture-5](../episodic-capture/decisions.md)), and cleaning what is stored already.
- Memories for subagents (issue #41).
- A part whose title was edited and then changed five more times, since the history keeps five versions, and imported topic keys cut at 120 bytes: only the named part changes.

## Done when

- `go vet ./...`, `go test ./...` and `CGO_ENABLED=0 go build ./cmd/memorycard` pass, and the check of each unit is met.
- `mc-accept` on the five gold sets loses no hit.
- A reviewer that did not write it has read each unit.
- `README.md`, `memorycard help`, the descriptions of the MCP tools and the wiki's shared pages say what the code does.
