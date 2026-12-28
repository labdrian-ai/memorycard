# recall-and-loss

Status: Accepted on 2026-12-23 ([recall-and-loss-1](decisions.md)). Branch: `feat/recall-and-loss`. U1 to U4 are built, reviewed and merged on 2026-12-23 in pull request [#64](https://github.com/labdrian-ai/memorycard/pull/64), for `v0.10.0`.

Delivery: one branch and one pull request per work.

## What and why

A review of 2026-12-23, measured on a copy of the owner's store (7,144 memories, 16 days of log), found one change that ranks better at no cost, one that gives the session digest back to curated memories, and two ways a memory is lost without a word.

## Units

The units change different files and none uses another.

### U1. Fusion constant

`FusionRRF` in `internal/memory/search.go` goes from 60 to 5. The weight (0.5), the pools (50 and 10) and the pinned dense winner stay. At 60, two ranks far apart score almost the same, so a memory at dense rank 40 that is also in the keyword head passes one at dense rank 2.

Measured in the review: hit@5 on the private gold sets 209 to 216 of 249, 7 won and 0 lost, hit@1 unchanged; every constant from 1 to 5 gives 215 to 217. LongMemEval all@5 rises 3.2 points. 34 real search-then-open pairs are neutral.

Check: a test where dense rank 2 without a keyword match stays above dense rank 40 in the keyword head, and `mc-accept` on the five gold sets before and after, with no set losing a hit@5.

### U2. Learnings in the digest

The recent tier of the digest shows the 3 newest learnings, and the third counts the rest as `(+N more learnings)`. Pinned learnings keep their own line and do not count. The 2048 bytes stay.

Measured in the review: learnings are 80% of the digest lines since 2026-12-15 and are almost never opened. Over the opens since then, a cap of 3 keeps 5 of 19 opened memories, as today, and a cap of 1 keeps 4. That agents open more with the cap is not shown.

Check: tests for 3 or fewer, for more than 3, and for pinned ones; `mc-accept -digest` reports the share of learnings; the digest of four projects of a store copy before and after.

### U3. Learnings written as bullets

- In a `## Key Learnings` block, a line that starts with `-`, `*` or `•` and a space opens an item when it is indented no more than the first item of the block, and the block's first item is a bullet, or the last item is, or no item is open. A bullet right under a numbered item stays joined to it, as today.
- A thematic break (`---`, `* * *`) ends the item before it and is never one; indented deeper than the first item, it is detail.
- A `<private>` block over several lines is redacted before the text is split into items, so no line of it becomes an item.
- The heading may end with a colon.
- A block that yields no items says so on stderr, exit code 0. Text with no block stays silent.
- An item `Save` rejects is named on stderr and counted, and the items after it are saved. The exit code is then 1.

Measured in the review: since 2026-12-05, 59 learnings written as bullets were lost against 439 numbered ones found.

Check: one test per rule above; every existing capture test unchanged, except the one that required silence for a block without items.

### U4. Going back to an earlier fact

A save that names `supersedes` and repeats the content of a superseded memory stores a new active memory, so "A, then B replaces A, then A replaces B" ends with A active and found. Today it answers `duplicate`, marks B superseded, and no active memory is left.

- Without `supersedes`, the content of a superseded memory is still a duplicate: an agent that repeats an outdated fact must not bring it back. The answer then names the memory that replaced it and says to pass `supersedes` to go back.
- While the memory that replaced the content is active, `supersedes` must name it: any other id is an error that gives the right one, since that memory would stay active beside what it replaced.
- A save never leaves its target superseded by a memory that is not active.
- `mem_update` with `archive` that changes no row does not report `updated`.

Check: a test for each rule, with a topic key and without, and for a body stored in parts; `TestSaveIdenticalToASupersededMemoryIsStillADuplicate` passes unchanged.

## Done when

- `go vet ./...`, `go test ./...` and `CGO_ENABLED=0 go build ./cmd/memorycard` pass.
- Each unit was read by a reviewer that did not write it: they touch ranking, stored data and a hook.
- `README.md`, `memorycard help` and the wiki's shared pages say what the code does.

## Left

- Done in [wait-and-leftovers](../wait-and-leftovers/spec.md), U2: a `supersedes` that names one part of a memory stored in parts retires the whole document.
- A keyed save can still bring back superseded content without `supersedes` when another active memory holds that key: refusing it would also block ordinary updates. With `supersedes`, such a save is not held to name what replaced the content, nor is a body in parts one of whose parts is archived under another key.
- After going back to an earlier fact, importing it again maps its key to the superseded copy.
- A learning whose topic key and title make it a workflow mirror is counted with the mirrors, so the digest can show a fourth learning line.
- The LongMemEval figures of `README.md` were measured at `v0.2.0` with a constant of 60 and were not rerun in that setup.
- An opening and a closing `<private>` tag mentioned apart in a report hide the learnings between them, with no message; and a private block nested in another ends at the first closing tag. The first errs on the safe side; the second is older than this work.
