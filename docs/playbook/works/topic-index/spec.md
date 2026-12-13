# topic-index

Status: being defined, not accepted.

Delivery: one branch and one pull request per work.

## What and why

An agent does not search for what it does not know is there. Nothing in memorycard says what a project's memory covers: the digest shows the newest memories, and a search answers only a question. On 2026-12-13 Andres Frei's store held 1321 memories, 1306 of them captured learnings, whose `topic_key` is a hash of their own text and groups nothing.

- Decided: every memory belongs to a topic of its project. ([topic-index-1](decisions.md))
- Decided: the index is a map, never a filter of search. ([topic-index-2](decisions.md))

## What is known

- `topic_key` cannot hold the topic: it is unique among the live memories of a project and scope, so it names one memory.
- In the largest project of that store, 752 of 1153 learnings name a program of the system in their text and 293 name more than one; 35% name none.
- `feat/embed-providers`, not merged, takes schema v6. A migration here needs the next free number when it is merged.

## Measured

On 2026-12-13, on a copy of the store with 1321 memories embedded with `text-embedding-3-small` ([topic-index-4](decisions.md)), session summaries left out. The memories are private, so only counts are here.

**Topics found by similarity alone are not good enough.**

- One similarity for every project does not exist. Entering the closest topic in the order of saving, the largest project (1145 memories) goes from one topic of 807 at 0.40 to 29% not classified at 0.60; two small ones (68 and 61) leave 67% and 37% not classified at 0.45, and 91% and 86% at 0.60.
- k-means after subtracting the project's mean places every memory, but two runs with another seed agree little (adjusted Rand index 0.36 to 0.39 in the large project, 0.24 and 0.25 in the small ones), so the topics would change from one run to the next.
- The names made of the most distinctive words are poor: of 25 topics, a few are clear to a reader and others join by language or by a common word.

**Placing a memory in a topic that exists works as a suggestion.** On 528 memories labelled by the area of the one program they name (10 areas, a rough label; the largest holds 26%), each placed by its 7 nearest earlier ones: the first guess is right in 48%, the right one is among the first three in 75%. Taking only the guesses with 0.75 of the vote, 92% are right and 12% of the memories are placed.

**The names a memory holds already index it, with no model.** Taking by shape alone the code in backticks and the identifiers (a digit, `_`, inner capitals, all capitals, a file name, a hyphenated name), the memories that hold at least one are 99% of 1145 in the largest project and 91%, 95% and 96% in three small ones (68, 61, 24). All of it took 0.11 s.

- Names held by two memories or more cover 93% in the largest project (774 names) and 29% to 54% in the small ones, where most names appear once.
- In the largest project 86% of the memories share a name with an earlier one, and there are 12 earlier memories to compare on average instead of every one, leaving out names held by more than 3%.
- The noise is words of the language in capitals or backticks (`MOVE`, `PERFORM`, `SELECT`), which are the most frequent names.

**Which names are worth indexing**, explored on the same copy on 2026-12-13, with the similarity of the OpenAI vectors as the yardstick (a random pair of the largest project scores 0.33):

- A name in the title is the subject of the memory: memories that share a name in their titles score 0.56, those that share it only in the body 0.49. 94% of the memories of the largest project hold a name in the title, 82% and 90% in two small ones.
- By shape, the tightest names are fields and identifiers (upper case with hyphens 0.61, dotted 0.66, files 0.60, words in backticks 0.61). Program codes are looser (0.47) and cover the most (58% of the memories).
- How many memories hold a name does not tell a good name from a bad one: names held by 30 or more score 0.51, those held by 2 or 3 score 0.54. The most frequent are words of the language (`MOVE`, `PERFORM`); their memories are about how the language behaves, so they are a topic, only too large to read at once (83 memories).
- **As a first filter it works.** Pairs that share a name held by at most 3% of the project are 1.5% of all pairs, and hold 95% of the 142 pairs at 0.80 or above and 82% of the 577 from 0.70 to 0.80. In the small projects there is little to filter: 3 pairs and none at 0.80 or above.
- Read by title only, one group of 22 memories about one program holds four pairs at 0.83 or above that state the same fact twice, one of them once in each language. Whether any pair contradicts was not judged.

**The other projects of that copy are small and say less**: 168 memories in five projects (68, 61, 24, 12 and 3), and 1305 of the 1320 active memories of the whole copy are captured learnings, so decisions and hand-written notes were not explored.

- 87% hold a name in the title; names held by two memories or more cover 54%.
- There are 11 pairs at 0.70 or above in all; 9 share a name held by at most 3% of their project.
- A web application's memories name screens and labels in prose. Taking also short quoted texts and capitalised words inside a sentence, its memories with no name go from 5 to 2 of 68 and the cover of shared names from 35% to 50%; the pairs found do not change.
- Here the noise is another: common words in backticks (`true`, `list`, `error`, `name`). Most of the 66 names held in two or more projects are of that kind, with tool names as the exception.

**A second store, of another kind**, explored on 2026-12-13 on a read-only copy: 23,954 active memories of 66 projects, nearly all imported from Engram, with no vectors: session summaries 6077, architecture 4337, discoveries 4004, decisions 3464, bug fixes 2338, and 243 captured learnings. Nothing of it was sent anywhere; the yardstick is the topic key its writers gave, grouping by its first two parts inside a project (two memories of one project share a group 1.8% of the time by chance).

- These memories are long and their titles are prose. The title holds a name in 25% of the session summaries, 37% of the discoveries, 41% of the decisions and 73% of the architecture notes, against 94% in the store of short learnings. The first 1500 characters hold 11 to 21 names (median by type), against 4.
- 15,035 memories have a topic key. Its first two parts make 8755 groups; 8002 hold one memory, and 753 hold the other 7033.
- Names in the title alone are precise and reach little: 56% of the pairs they link are of the same group, but only 27% of the memories find another of their group.
- One shared name anywhere in the first 1500 characters reaches 87% and is noise: 15% of the linked pairs are of the same group, with 37 memories to read for each (median).
- **The number of shared names is the signal.** Two or more: 34% of the same group, 64% find their group, 4 to read. Three or more: 46%, 47%, 1 to read. Six or more: 70%, 20%.
- Extracting the names of the whole store (59 MB) took 0.4 s for the titles and 8.5 s for titles and first 1500 characters, in Python.

So one rule does not fit both stores: a short memory is indexed by the name in its title, a long one by several names it shares with another, and the writer's topic key, where there is one, is a name too.

**Where the index would be used**, measured on 2026-12-13 on the Claude Code transcripts of three projects of the first machine, against the names in the titles of the memories saved before each event:

| Project (memories) | Briefs to subagents that name something with a memory | Messages typed by the owner that do | File reads or edits of a file with a memory |
|---|---|---|---|
| Large, short learnings (1248) | 258 of 279, 92% | 6 of 121, 5% | 17% of 4269, 2 memories each (median) |
| Small (61) | 28 of 53, 53% | 3 of 127, 2% | 4% of 423 |
| Small, a web application (97) | 21 of 43, 49% | 5 of 153, 3% | 0% of 1074 |

In the first day of the usage log on that machine there were 32 `context` events and 1 `search`. So agents rarely ask the memory, and a brief to a subagent is where the names with memories appear. Whether the memories found would have helped the task was not judged.

## Open

- Who gives a memory its topic, and what happens without an embedder.
- From what similarity a memory enters a topic, and whether the topics found make sense to a person. Both are measured on a copy of the store.
- One topic for each memory, or one main topic and others.
- Where the index is shown.
