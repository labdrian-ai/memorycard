# repeated-questions

Status: Accepted on 2026-12-17 ([repeated-questions-4](decisions.md)). U3 postponed and U4 dropped ([repeated-questions-7](decisions.md), [repeated-questions-5](decisions.md)). Closed on 2026-12-17 with U1 and U2; pull request [#55](https://github.com/labdrian-ai/memorycard/pull/55), merged on 2026-12-21 and released and installed as `v0.9.0`. The owner runs `repeats` by hand on daylis and coopera, and U3 is defined again only if the list fills with topics already seen.

Delivery: one branch and one pull request per work, `feat/repeated-questions` (the default of [technology](../../technology.md)). No issue comes before it ([repeated-questions-3](decisions.md)).

## What and why

A topic that agents ask about again and again, or a fact that session after session discovers and saves once more, is knowledge in the wrong place: each session pays for it again. The usage log keeps the text of every question, and the store keeps the learnings, with those `capture` skipped as near-duplicates in the same log. Nothing reads them for this. This work finds what repeats and proposes to raise it to a skill or a rule.

- Decided: detecting what repeats comes first; the owner approves each proposal. ([repeated-questions-1](decisions.md))
- Decided: one line in the digest at session start, and a verb for the detail; a no is remembered. ([repeated-questions-2](decisions.md))
- Decided: no line in the digest; the verb is run by hand. ([repeated-questions-5](decisions.md))
- Decided earlier: memorycard holds episodic memory only, so it detects and proposes, and the skill or rule lives outside it. ([memorycard-v0-episodic-1](../memorycard-v0-episodic/decisions.md), [memorycard-v0-episodic-6](../memorycard-v0-episodic/decisions.md))
- Decided earlier: archiving is the owner's call. ([measure-and-clean-5](../measure-and-clean/decisions.md))

## Measured on 2026-12-17

On a read-only copy of a store of about 24,000 memories (A) and on the store of another machine (B, 1,889 active memories, no vectors). Both copies, and the scripts that measured them, are in `~/memorycard-lab/repeated-questions/` of Andres Frei's machine; the checks of the units run on them, never on a live store.

**Questions** (`search`, and `context` with a query): 59 in 7 days in A, 17 of them from one audit within 2 minutes; 16 in 5 days in B. In A one project asked 7 times in 2 days how to run its browser check, and 3 times in 2 days how to read a mock; the answers were loose facts. No memory was returned more than 4 times in A or 2 in B, so counting the uses of one memory does not show the topic. Two questions of a project are linked by the words they share, and linked questions are joined in chains:

| Rule for two questions | Groups in A, by size | Groups in B |
|---|---|---|
| 2 shared words | 14, 7, 3, 3, 2, 2, 2, 2; the one of 14 mixes topics | 2, 2 |
| 2 shared words, at least 0.4 of the shorter question | 7, 3, 2, 2, 2, 2; the 7 and the 3 are the two topics above, whole | 2 |
| 2 shared words, at least 0.5 | 4, 3, 2, 2, 2; splits the topic of 7 | none |
| 2 memories returned by both | 3, 3, 3, 2, 2, 2, 2, 2; splits the topic of 7 and mixes others | none |

**Facts** (active learnings: 890 in A, 1,860 in B), as groups of 3 or more saved on 2 or more days, where every title is linked to every other:

| Rule for two titles | Groups in A | Groups in B |
|---|---|---|
| 3 shared words, at least 0.4 of the shorter title | 18 | 39 |
| 3 shared words, at least 0.5 | 12, largest 4 | 19, largest 11 |
| 3 shared words, at least 0.6 | 5 | 7 |
| cosine of 0.80 or above (`bge-m3`) | 6, largest 5 | no vectors |
| cosine of 0.89 or above, the value of `duplicates` | none | no vectors |

`capture` had skipped no learning as a near-duplicate in either store, so these counts miss none.

## Measured on 2026-12-21, on the owner's store

The measurements above are of A and B, which are not in this repository. These are of a read-only copy of the owner's store: 7,047 memories, and a usage log of 15 days (77 searches, 267 contexts, 93 gets, 2 captures). Each row is a binary built from the branch with one rule changed, run as `memorycard repeats --project "" --limit 0` on the copy, which no run changed. To repeat it, change the constant or the pattern of `internal/memory/repeats.go`, build, and run it on a copy.

| Rule changed | Question topics | Fact topics | What moved |
|---|---|---|---|
| none, as built | 4 | 31 | |
| questions: 0.5 of the shorter, not 0.4 | 2 | 31 | two of the four topics are lost |
| questions: 0.3 of the shorter | 4 | 31 | a loosely linked topic grows from 4 to 6 questions and one of 9 appears whose questions share only the word `review` |
| facts: 0.4 of the shorter title, not 0.5 | 4 | 38 | |
| facts: 0.6 | 4 | 16 | |
| a minimum of 2, not 3 | 5 | 108 | |
| 1 UTC day, not 2 | 5 | 43 | |
| words without the joiners `-`, `_` and `.` | 3 | 38 | one question topic goes and another appears |
| words of one character left out | 4 | 31 | the `s` of a possessive leaves the shared words; the question topics are the same; the largest fact topic, 16 times on 5 days, is cut into two of 12 and 11, since its titles lose a shared word |

On this store the values as built hold: 0.5 loses topics, 0.3 chains on a generic word, a minimum of 2 multiplies the fact topics by 3.5, and one day brings in topics of a single day. The `s` of a possessive counts as a word in the rules as built, and leaving out words of one character would cut a fact that was saved many times into two, so the rule stays as it was accepted.

Not measured: the counting of skipped learnings and the cut of their text at 120 characters (the store has 2 `capture` events), and any time window (the log starts on 2026-12-07). `--limit` 20 is the default of `usage` and `duplicates` too.

At 0.5, the first 9 groups of each store were read, up to 4 titles of each: each group is about one fact. One fact about a reserved word was saved 9 times in B.

**Words**: lower case, accents and a final "s" of words over 4 letters dropped, a fixed list of common words of English and Spanish left out.

## Accepted with the spec

Each was a proposal the owner accepted with the spec ([repeated-questions-4](decisions.md)).

1. The rules: for questions, 2 shared words and at least 0.4 of the shorter one, joined in chains; for facts, 3 shared words and at least 0.5 of the shorter title, every one linked to every other. No model and no network, so it works with the embedder off.
2. A topic is shown from 3 questions, or 3 learnings, on 2 or more UTC days. In A that leaves the two question topics above and drops the bursts of one session; in B it leaves none.
3. Topics are of one project. Questions and facts are two lists: nothing joins a question topic with a fact topic.
4. Only active learnings count as facts; the other types and the session summaries are left out. A learning `capture` skipped as a near-duplicate counts as one more time, on its day, for the memory it matched: with an embedder on, the closest repeats are only in the log.
5. A closed topic is one row in the `events` table, as a tool of its own, so there is no migration and an older build still opens the store.
6. memorycard writes no skill and no rule, and archives nothing.

## Behaviour

1. `memorycard repeats [--project P] [--limit N]` lists the topics of a project, the largest first. A question topic has an id (`q` and the number of its oldest question), how many questions and days, the words most of them share, the questions, and the active memories they returned, most returned first; the digest lines of a `context` event are not returned memories. A fact topic has an id (`f` and its oldest memory), how many times it was learned and on how many days, and the ids and titles of its learnings. With no topic it says so. It changes nothing and writes no event.
2. Postponed ([repeated-questions-7](decisions.md)): `memorycard repeats --close <id> --as no|skill|rule` closes a topic, with the questions, learnings and skipped learnings it holds at that moment.
   - `no`: the topic is not proposed again, and a later question or learning that the rule links to it stays closed with it.
   - `skill` or `rule`: what it held no longer counts. If the topic reaches the minimum again with new ones, it is shown again and says it was raised before, since the skill or the rule is not doing its job.
   - An id that names no open topic is an error, and nothing is written.
3. Dropped ([repeated-questions-5](decisions.md)): the digest (`memorycard context`, `mem_context`, and so the plugin's session start) ends with one line when the project has an open topic: the largest one, how many more there are, the verb to run, and that the agent offers the owner a skill or a rule. With no open topic the digest is byte for byte what it was. The line fits inside the digest's budget. A failure to compute it is a warning, never a failed digest.
4. Dropped ([repeated-questions-5](decisions.md)): the agent that reads the line shows the topic to the owner, and closes it with the answer. On a yes, the skill or the rule is written the way the project writes them; in this repository, through playbook's Learning step.

## Out of scope

- Telling agents when to search: the next step, as work of its own.
- Learning from the owner's messages to the agent, from questions with no answer, or from which words found the right memory.
- Grouping by vectors, and topics across projects.
- Writing the skill, and archiving the learnings a skill replaces.

## Technology and skills

Same stack, no new dependency, no migration, no new MCP tool.

## Units

Each is built after the one before it, test first and seen failing.

| Unit | Result | Check | State |
|---|---|---|---|
| U1 | `repeats` lists the question topics | Tests of the word rule, the minimum, the two days and one project; of the memories of a topic, in order, without the digest lines of a `context` event; on a copy of A it lists exactly the topics of 7 and 3; on a copy of B, none | Done on 2026-12-17. On the copies: A lists `q378` (7 questions on 2 days, 30 memories returned) and `q402` (3 on 2 days, 11), both of `coopera`; B none; neither copy gained an event. An event of project `""` is no question; the common words are those of the measurement scripts, and accents fold as in search (`foldAccents`), which gave the same topics and fact groups on both copies as the scripts' folding. |
| U2 | `repeats` lists the fact topics | Tests, a skipped learning that counts for its memory included; every group on both copies is read, and the values are kept only if each states one fact; otherwise the owner chooses again | Done on 2026-12-17. On the copies: A lists 13 fact topics (largest 4), B 20 (largest 9, the `CONT` fact); neither copy gained an event. 6 of the 33 mix facts; the owner kept 0.5 ([repeated-questions-6](decisions.md)). Groups are cliques built from the best linked pair down, ties by lower ids; memories of project `""` are left out. The measurement script with those two changes gives the same 13 and 20 (it gave 12 and 19 before). |
| U3 | `repeats --close` | Tests of `no`, of `skill` coming back, of an unknown id; `usage` gives the same figures per memory before and after a close | Postponed ([repeated-questions-7](decisions.md)) |
| U4 | The line in the digest | Tests; the digest with no open topic is identical to the base build's; the time of `context` on both copies, base and branch, is measured; live in Claude Code with a scratch store | Dropped ([repeated-questions-5](decisions.md)) |

Every unit also updates the usage text and `README.md`, and passes `go vet ./...`, `go test ./...` and `CGO_ENABLED=0 go build ./cmd/memorycard`.

## Left

- `repeats` has no time window ([repeated-questions-10](decisions.md)). Measured on 2026-12-28 on a copy of the owner's store, 21 days of log and 121 questions: 6 question topics, the largest of 14, which had 13 on 2026-12-17; the last 14 days alone give 3 topics and the last 7 give 1. What several months do is not measured; look again if a topic starts to mix subjects.
- `repeats` redacts credentials in the questions and skipped learnings it prints, with `redaction.Redact`, and does not cut a question ([repeated-questions-9](decisions.md)). On the same copy a question has a median of 58 characters and 122 at most, and the redaction changed none. Questions are linked by their text as it was asked, since the redaction hides ordinary words when in doubt and a topic could be lost. The log keeps the text as it was, and `usage` redacts the skipped learnings it lists in the same way, without cutting them ([repeated-questions-11](decisions.md)).
- To measure when a store has the events: the counting of skipped learnings and the cut at 120 characters need `capture` events, and the owner's store has 2.
