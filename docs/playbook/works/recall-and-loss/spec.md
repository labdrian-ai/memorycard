# recall-and-loss

Status: Accepted on 2026-12-23 ([recall-and-loss-1](decisions.md)). Branch: `feat/recall-and-loss`.

Delivery: one branch and one pull request per work.

## What and why

A review of 2026-12-23, measured on a copy of the owner's store (7,144 memories, 16 days of log), found one change that ranks better at no cost, one that gives the session digest back to curated memories, and two ways a memory is lost without a word.

## Units

The units change different files and none uses another.

### U1. Fusion constant

`FusionRRF` in `internal/memory/search.go` goes from 60 to 5. The weight (0.5), the pools (50 and 10) and the pinned dense winner stay. At 60, two ranks far apart score almost the same, so a memory at dense rank 40 that is also in the keyword head passes one at dense rank 2.

Measured in the review: hit@5 on the private gold sets 209 to 216 of 249, 7 won and 0 lost, hit@1 unchanged; every constant from 1 to 5 gives 215 or 216. LongMemEval all@5 rises 3.2 points. 34 real search-then-open pairs are neutral.

Check: a test where dense rank 2 without a keyword match stays above dense rank 40 in the keyword head, and `mc-accept` on the five gold sets before and after, with no set losing a hit@5.

### U2. Learnings in the digest

The recent tier of the digest shows the 3 newest learnings, and the third counts the rest as `(+N more learnings)`. Pinned learnings keep their own line and do not count. The 2048 bytes stay.

Measured in the review: learnings are 80% of the digest lines since 2026-12-15 and are almost never opened. Over the opens since then, a cap of 3 keeps 5 of 19 opened memories, as today, and a cap of 1 keeps 4. That agents open more with the cap is not shown.

Check: tests for 3 or fewer, for more than 3, and for pinned ones; `mc-accept -digest` reports the share of learnings; the digest of four projects of a store copy before and after.

### U3. Learnings written as bullets

- In a `## Key Learnings` block, a line that starts with `-`, `*` or `•` and a space opens an item when it is indented no more than the first item of the block, and either the block's first item is a bullet or no item is open. A bullet right under a numbered item stays joined to it, as today.
- The heading may end with a colon.
- A block that yields no items says so on stderr, exit code 0. Text with no block stays silent.
- An item `Save` rejects is named on stderr and counted, and the items after it are saved. The exit code is then 1.

Measured in the review: since 2026-12-05, 59 learnings written as bullets were lost against 439 numbered ones found.

Check: one test per rule above; every existing capture test unchanged.

### U4. Going back to an earlier fact

A save that names `supersedes` and repeats the content of a superseded memory stores a new active memory, so "A, then B replaces A, then A replaces B" ends with A active and found. Today it answers `duplicate`, marks B superseded, and no active memory is left.

- Without `supersedes`, the content of a superseded memory is still a duplicate: an agent that repeats an outdated fact must not bring it back. The answer then names the memory that replaced it and says to pass `supersedes` to go back.
- A save never leaves its target superseded by a memory that is not active.
- `mem_update` with `archive` that changes no row does not report `updated`.

Check: a test for each rule, with a topic key and without, and for a body stored in parts; `TestSaveIdenticalToASupersededMemoryIsStillADuplicate` passes unchanged.

## Done when

- `go vet ./...`, `go test ./...` and `CGO_ENABLED=0 go build ./cmd/memorycard` pass.
- Each unit was read by a reviewer that did not write it: they touch ranking, stored data and a hook.
- `README.md`, `memorycard help` and the wiki's shared pages say what the code does.
