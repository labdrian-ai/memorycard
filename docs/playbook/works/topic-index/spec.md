# topic-index

Status: Accepted on 2026-12-13 ([topic-index-5](decisions.md)); every unit done and the work closed on 2026-12-14. The three verbs were merged on 2026-12-14 as pull request [#42](https://github.com/labdrian-ai/memorycard/pull/42) and released in `v0.6.0`. The branch `feat/topic-index` is no longer on `origin`; `feat/topic-index-hook` is local and not pushed.

Delivery: two pull requests ([topic-index-17](decisions.md)): the three verbs (U1a to U3b) on the branch `feat/topic-index`, then the plugin's hook (U4) on the branch `feat/topic-index-hook`, which holds the first and waits for Adrian Labrador to decide the points 2, 7 and 8 of his answer. Before a pull request, `CONTRIBUTING.md` asks for an issue that agrees the approach with Adrian Labrador: issue [#41](https://github.com/labdrian-ai/memorycard/issues/41), opened on 2026-12-13 and answered by him on 2026-12-14 (below, "The answer to issue #41"). The work was built meanwhile on the local branch, not pushed ([topic-index-6](decisions.md)).

## What and why

A memory nobody reads is worth nothing, and agents rarely ask: on the first day of the usage log of one machine there were 32 `context` events and 1 `search`. Memories also pile up with repeats, and nothing says what a project's memory covers.

Most memories name concrete things: a program, a field, a function, a file. This work treats those names as the index of the memory, computed from the text, with no model and no network, and uses it twice:

1. **Tell an agent what is known about the things its task names.** 92% of the briefs to subagents in a large project named something that already had a memory.
2. **List the memories worth reading together**, so a person or an agent can supersede the repeats and move to the wiki what belongs there.

- Decided: the index is a map, never a filter of search. ([topic-index-2](decisions.md))
- Decided: a work of its own, before U6 of `embed-providers`. ([topic-index-3](decisions.md))
- Decided earlier: the plugin is optional and nothing in memorycard is tied to one harness. ([claude-code-plugin-9](../claude-code-plugin/decisions.md))

## Accepted with the spec

Each was a proposal the owner accepted with the spec ([topic-index-5](decisions.md)).

- **Replaces topic-index-1.** A memory belongs to the names it holds, one or several, not to one topic that someone gives it. One that holds no name is listed as such, never left out.
- **A name** is found by its shape: code in backticks, and identifiers (a digit among letters, `_`, inner capitals, all capitals, a file name, a hyphenated or dotted name). Where it is found counts: the title (the subject of the memory), the first 1500 characters of the body, which is the embed window, or the topic key.
- **Two memories of a project are linked** when they share a name in both titles, or 3 names in the title or the first 1500 characters of the body ([topic-index-9](decisions.md)), or the name their topic keys give, which is the key's first two parts ([topic-index-11](decisions.md)). Only a name held by at most 3% of the project's memories, and never more than 40, links; one held by 3 memories or fewer always does ([topic-index-8](decisions.md)). The values come from the measurements below.
- **A group** is a set of memories of one project where each is linked to every other, so a memory about two things does not chain the memories of both into one group ([topic-index-10](decisions.md)). Pairs are taken from the strongest: first those that share a name in both titles, then those that share more names in the title or the first 1500 characters, then those of the oldest memories. The two groups of a pair join only when every memory of one is linked to every memory of the other. Each memory ends in one group; a linked memory may end alone.
- **No new table and no migration.** A name is looked up in the word index the store already has (0.17 ms in a store of 23,954), and the links of a project are computed when asked. A table of names would add about 16 MB to that store of 113 MB.
- **Three read-only CLI verbs, no new MCP tool**, since each tool definition costs context in every session. Any agent or harness can call them.
- **Session summaries are left out**: they name everything and state nothing that can go out of date.
- **Only the Claude Code plugin delivers by itself**: before a subagent starts, a hook adds to its brief the memories about what the brief names.

## Behaviour

1. `memorycard names [--project P]` prints counts only, never memory text: memories with a name, with one in the title, with none; names by where they are found and by how many memories hold them; how many pairs each candidate link rule gives. It is how a store is measured before the values are set.
2. `memorycard about [--project P] [<text>]` (or text on stdin) takes the names in the text and prints the active memories of the project whose title holds one of them, those matching more names first, then the newest, one line each with the id, up to 10 lines ([topic-index-12](decisions.md)). With no match it prints nothing. It writes one event to the usage log with the ids shown, so `usage` can tell later which were opened.
3. `memorycard review [--project P] [--name N] [--limit N]` lists the groups of a project, largest first, each with the names all its members hold; `--name` lists the memories of one name. With vectors of the configured model, each member of a group comes with the member closest to it and their cosine, the closest pairs first. It changes nothing: superseding and archiving stay with `mem_save` and `mem_update`.
4. The plugin's hook, on Claude Code's `PreToolUse` event of the tool `Agent`, passes the event to `memorycard about --from claude-pretooluse`. When a title holds a name of the brief, it answers with `permissionDecision: "allow"` and an `updatedInput` that is the whole `tool_input` with a short block appended to the prompt: what the memory holds about the names in it, to be checked before relying on it ([topic-index-14](decisions.md)). With no match, no binary, a brief that already holds the block, or any error, it prints nothing and the brief is not touched.

## Out of scope

- A topic chosen by the agent or found by clustering vectors; both were measured and dropped (below).
- The map in the session digest, and a hint at save time: after the usage log shows whether `about` is used.
- Any change to search ranking, to `save`, or to the six MCP tools.
- Archiving or superseding anything automatically; expiry or weight by age.
- Turning off the automatic capture of subagents' learnings: a work of its own.
- Judging whether two memories contradict each other: `review` gives the short list, a reader judges.

## Technology and skills

Same stack, no new dependency. Checked on 2026-12-13 in the [hooks reference of Claude Code](https://code.claude.com/docs/en/hooks.md):

- `SubagentStart` receives `agent_id` and `agent_type` with the common fields, not the brief; its `additionalContext` is "added to the subagent's context at the start of its conversation". So it can add context but cannot know what the brief names.
- `PreToolUse` of the tool `Agent` receives `tool_input` with `prompt`, `description`, `subagent_type` and `model`, and may return `updatedInput`, which "replaces the entire input object, so include unchanged fields alongside modified ones". Its `additionalContext` reaches the main session, not the subagent.
- Not documented: a key that links a `PreToolUse` to the `SubagentStart` that follows.

Checked live on 2026-12-13 with Claude Code 2.1.346 and a throwaway plugin whose hooks add a marker, in `claude -p` sessions:

- A plugin's `PreToolUse` hook with the matcher `Agent` runs, and its `updatedInput` reaches the subagent: the marker came back in the subagent's answer.
- With no `permissionDecision`, that works in the default permission mode and is denied in auto mode: "a hook changed this call's input after auto mode reviewed it, so the review does not cover what would run". The documentation says the same: "With no permissionDecision, auto mode can deny the changed call". So the hook as first written would block every subagent of a session in auto mode whose brief names something with a memory.
- With `permissionDecision: "allow"` it works in both modes. The documentation says "allow" skips the permission prompt and that deny and ask rules are still evaluated. Not checked: whether it also lets through a call that auto mode would have denied before the change.
- The hook's input carries `permission_mode`, so a hook can tell auto mode.
- A `SubagentStart` hook's `additionalContext` reaches the subagent in auto mode with no denial. Its input has `agent_id`, `agent_type`, `session_id` and `transcript_path`, not the brief and not the `tool_use_id`; the session's transcript already holds the brief at that moment, in a layout that is not documented.
- In the transcripts of four projects of the first machine, 328 turns start a subagent and 66 of them start two or more of the same type at once, so the agent type does not tell which brief a `SubagentStart` belongs to in one turn of five.

Checked live on 2026-12-13 with Claude Code 2.1.346, the built U4 and a scratch store, in `claude -p` sessions on Sonnet:

- In the default permission mode and in auto mode the subagent's transcript starts with the brief and the block, and the call is not denied.
- A deny rule `Agent(general-purpose)` denies the call although the hook answers "allow": "Agent type 'general-purpose' has been denied by permission rule".
- An ask rule `Agent` still asks, so `claude -p` denies the call with and without the hook's answer; the denied input holds the block, so the hook ran before the rule.
- Not settled: whether "allow" lets through a call that auto mode would deny. A call that auto mode denies before the change could not be produced: a `soft_deny` rule of `autoMode` that names such `Agent` calls was loaded (`claude auto-mode config` lists it) and auto mode let the unchanged call through, with the hook answering nothing.
- The marketplace `memorycard` of this machine has this checkout as its directory source, and a session started with no `--plugin-dir` ran the new hook. So the hook of the working tree is live in every session of this machine; with the installed binary 0.5.1, which has no `about`, it prints nothing.

Skills: none needed.

## Units

| Unit | What | Check | Status |
|---|---|---|---|
| U1a | Name extraction: the package that finds the names of a text by their shape, and of a memory by their place ([topic-index-7](decisions.md)) | Tests on fixtures for each shape and place. On the two store copies it finds the same names as the script that measured them. | Done: 0 of 25,274 memories differ |
| U1b | `names` (1), after U1a | Tests: the counts of a fixture store, session summaries left out, `--project`. On the two store copies the counts match the ones below within the difference of implementation. The verb writes nothing. Then the link values are proposed from its numbers and decided. | Built: on both copies its output is identical to an independent script's, whole and for the four largest projects of each, in 2.2 s on the larger, and the files are unchanged. Done: the link values are decided ([topic-index-8](decisions.md), [topic-index-9](decisions.md)). |
| U2 | `about` (2), after U1b | Tests: a text naming a title's name returns that memory; more names first; another project's, archived and superseded memories and session summaries are not returned; no match prints nothing; one event is logged with the ids. | Done: on a copy of the first store, for the 338 briefs of the large project's transcripts it prints the same ids in the same order as an independent script, in 18 ms each (median), and the memories are unchanged. |
| U3a | The links and the groups of a project by the decided rules, and a line of `names` with their counts ([topic-index-13](decisions.md)), after U1b | Tests on a fixture: the three ways two memories are linked, the limit of a name, a memory about two things that does not chain two groups, the order of the groups. On the two store copies the line of `names` matches an independent script. The verb writes nothing. | Done: on both copies the counts are those of an independent script, whole and for the four largest projects of each (3983 pairs and 237 groups; 48,219 and 3165); the rest of the output and the files are unchanged; `names` takes 4.3 s on the larger, 2.2 s before. |
| U3b | `review` (3), after U3a | Tests on a fixture: the groups in order, each with its names, `--name`, `--limit`, a memory with no name listed apart; with vectors the pairs come by cosine. The verb writes nothing. | Done: on the store copies the groups of the largest project of each, and of a third, are those of an independent script, member by member (217, 1789 and 166 groups), in 1.9 s for 9903 memories; the cosine and the pair of the 784 members of the first match an independent computation; the files are unchanged. |
| U4 | The plugin's hook (4), after U2 | Offline tests of `--from claude-pretooluse`: the answer carries the whole input with the block appended to the prompt and `permissionDecision: "allow"`; nothing is printed on no match, on another tool or event, or on bad input. Live, in the default permission mode and in auto mode: a subagent's transcript starts with the brief and the block. Live: a deny rule and an ask rule on `Agent` hold against the hook's "allow"; whether "allow" lets through a call that auto mode alone would deny is left not checked ([topic-index-15](decisions.md)). | Done: the offline tests pass; live with Claude Code 2.1.346, in the default mode and in auto mode, the subagent's transcript starts with the brief and the block, and a deny rule and an ask rule on `Agent` hold against the hook's "allow". Read by `reviewer`: a regression of plain `about` with the word `--from` in its text and six smaller findings, all fixed; a brief that already holds the block is left as it is, and a title is printed on one line. |

U2 and U3a both change the package `memory` and `README.md`, so they are built one after the other. Each unit updates the usage text and `README.md`.

## Done when

- `go vet ./...`, `go test ./...` and `CGO_ENABLED=0 go build ./cmd/memorycard` pass.
- With no new verb called and the hook off, every command gives the same output as the base build.
- The `reviewer` agent has read U4: it changes what another tool receives.

Not checked by this work: whether a memory delivered to a subagent helps its task. The usage log will show how often `about` runs and how many of the memories it showed were opened; a comparison of the same task with and without them is a later work.

## The answer to issue #41

Adrian Labrador answered on 2026-12-14, before he could read this spec, since the branch is not on `origin`. Nothing in the answer rejects the proposal. His ten points, against what is built:

| Point | What is built or measured |
|---|---|
| 1. `updatedInput` replaces the whole input: return `description`, `subagent_type` and `model` too, with a test that fails first | Built so: the answer is the whole `tool_input` with only `prompt` changed (`TestAboutFromAppendsTheBlockAndKeepsTheInput`). |
| 2. Live check: is `permissionDecision` needed, and does "allow" skip a prompt configured for `Agent` | Checked live (above): without it auto mode denies the call; with "allow" an ask rule and a deny rule on `Agent` still hold. Open: a call that auto mode alone would deny ([topic-index-15](decisions.md)). |
| 3. `SubagentStart` does not see the brief | The same finding. |
| 4. 92% is coverage of names, not relevance of what `about` prints | Not measured by this work ("Done when"); the usage log is how it will be. |
| 5. The 99% does not carry to every store; the cap and the order matter and the issue does not define them | Defined: at most 10 lines, the memory with the most names first, then the newest ([topic-index-12](decisions.md)). The second store here gave the same picture as his: 25% to 73% of titles hold a name. |
| 6. FTS5 `unicode61` splits a name into its pieces | A name is looked up as a phrase in the title and each candidate is confirmed with `names.In(title)`, so a title that only holds the pieces is not returned. |
| 7. The hook also runs for playbook's `reviewer` and `auditor`, which read without the writer's context: it needs an exclusion or an opt-in by `subagent_type` | Not built: the hook answers for every subagent type. Open. |
| 8. What `about` stores in `query`, and whether what it prints counts as returned in `usage` | The event's `query` holds the names of the text that a matching title held, never the brief. `usage` shows `about` as a tool line of its own and does not count its memories as returned or opened. He names the new event type as his decision. |
| 9. The hook's wall time, with the process start and the store open, is not measured | Measured on 2026-12-14, `about --from claude-pretooluse` as one process per event, on store copies: 15 ms median, 31 ms at the 90th percentile, 56 ms at most, for 300 real briefs on the first store (1536 memories; 295 matched); 11 ms median with no memory to match; 13 ms median, 29 ms and 70 ms at most on the second (24,162 memories, a project of 13,484, the text of 300 memories as the brief; 257 matched). The process start alone is 2 ms. |
| 10. The hook and the new event type are his decisions; split the work: the three verbs first, the hook in its own pull request after he decides points 2, 7 and 8 and the wall time is measured | Decided: two pull requests ([topic-index-17](decisions.md)). The hook's code is on `feat/topic-index-hook`. |

## The review of the pull request #42

On 2026-12-14 a second reader (the `reviewer` agent) read the three verbs before they were merged and found no loss of data and no security fault. Fixed in the same pull request: `names` no longer counts the topic key's name as one of the shared names of its candidate rules ([topic-index-11](decisions.md)); `review --name` says `(first N shown)` when `--limit` cuts its list; `about` looks up at most 200 names of a text ([topic-index-18](decisions.md)); `review` folds a title onto one line; tests were added for `usage` not counting `about`, the order of the pairs of a group, `about` with text that looks like FTS5 syntax and the names a group shows. Left open, because each needs a decision or a measurement:

- `about`, `names` and `review` read only the memories of the project, while `search` and `context` also read those of scope `global`. The spec says "of the project", so this is as written; whether `about` should include the global ones is Adrian Labrador's decision.
- The name extraction (`internal/names`) has floors of length (4 characters outside a backtick span, 3 inside, a span of at most 80) with no measurement recorded; text outside ASCII splits a name (`configuración-inicial` gives `n-inicial`); an absolute path in a brief does not match the relative path in a title. A change of the rule changes the counts the link values were set on, so it needs the measurement of the two stores again.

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

**The link values**, measured on 2026-12-13 with `names` and a script of the same rules on the two copies. The yardstick of the first store (1313 memories, short learnings) is the cosine of its vectors: 145 pairs of one project at 0.80 or above and 585 from 0.70 to 0.80. That of the second (17,877 memories with session summaries left out, long notes) is the topic key's first two parts, so the key's name is not counted as a shared name here: 7030 memories are in a group of two or more. "To read" is how many memories a memory is linked to, median and 90th percentile.

| How common a name may be | Rule | First store: pairs found at 0.80+, at 0.70 to 0.80 | To read | Second store: linked pairs of the same group | Memories that find their group | To read |
|---|---|---|---|---|---|---|
| 1% of the project | title, or 2 names | 48%, 27% | 1, 7 | 28% | 67% | 3, 32 |
| 3% | title alone | 88%, 63% | 2, 17 | 51% | 24% | 0, 5 |
| 3% | title, or 2 names | 90%, 73% | 3, 20 | 14% | 73% | 6, 68 |
| 3% | title, or 3 names | 89%, 67% | 2, 18 | 22% | 60% | 2, 24 |
| 10% | title, or 2 names | 96%, 85% | 4, 39 | 13% | 77% | 10, 84 |
| 3%, at most 40 memories | title, or 2 names | 90%, 73% | 3, 20 | 34% | 69% | 3, 21 |
| 3%, at most 40 memories | title, or 3 names | 89%, 67% | 2, 18 | 49% | 55% | 1, 10 |
| 3%, at most 40 memories | title, or 4 names | 88%, 64% | 2, 18 | 61% | 45% | 0, 7 |
| 3%, at most 20 memories | title, or 2 names | 72%, 55% | 2, 13 | 43% | 66% | 2, 14 |

- "Title" is a name in both titles; "N names" is N shared names in the title, the first 1500 characters or both. A name held by 3 memories or fewer always links.
- A share alone does not fit both stores: 3% of the largest project of the first store is 34 memories, and of the second (9903 memories) it is 297, where a name that common says little. A ceiling of 40 memories leaves the first store as it was and halves what there is to read in the second.
- In the first store the title does nearly all the work; the shared names add 2 to 10 points. In the second the title alone reaches 24% of the memories and the shared names reach the rest.
- `names` prints the shares 1%, 3% and 10% without a ceiling; the rows with a ceiling come from the script.

**The groups of `review` and the topic key's name**, decided in [topic-index-10](decisions.md) and [topic-index-11](decisions.md), measured on 2026-12-13 on the same two copies with a script of the decided rules (3%, at most 40 memories; a name in both titles, or 3 names).

What a group is. Sizes are median, 90th percentile and largest. The pairs at 0.80 or above and from 0.70 to 0.80 are the yardstick of the first store; "find their group" is that of the second.

| A group is | First store (1313 memories, 931 linked) | Second store (17,877 memories, 10,409 linked) |
|---|---|---|
| Every memory reachable through links | 54 groups; one holds 798 memories | 1037 groups; one holds 4677, and the 13 above 40 hold 7236 |
| The memories that hold one name in their titles | 429 groups of 2, 7, 23; 912 memories, each in 1 group (median) or 3 (90th percentile); they hold 88% and 63% of the pairs | 1044 groups of 2, 7, 20; 3447 memories, 19% of the store; 22% find their group |
| The memories that hold one name anywhere and are linked to another holder | 523 groups of 3, 9, 30; 67% of the pairs inside a group are linked; 91% and 77% | 14,321 groups of 3, 9, 40; a memory is in 5 (median) or 13; 18% of the pairs inside a group are linked |
| Every member linked to every other, joined from the strongest pair (a shared title name, then the most shared names) | 237 groups of 2, 7, 18; 827 memories, each in one group; 104 linked memories left alone; 74% and 46% | 3166 groups of 2, 5, 20; 8968 memories, each in one group; 1441 left alone; 44% find their group |

- Links chain: a memory about two things joins the memories of each. Title names alone chain too in the first store (one group of 763) and not in the second (the largest is 31).
- A group per title name does not use the 3 shared names of [topic-index-9](decisions.md), so it leaves out the long notes, whose titles are prose.
- In the last row every group has a name that all its members hold.

The topic key's name (the key's first two parts), on the second store. In the first nothing changes under any row: each of its 1307 keys gives a name held by one memory.

| The key's name | Linked pairs | To read | To read, the 7030 memories of a key group | Linked pairs of the same group | Memories that find their group |
|---|---|---|---|---|---|
| Is not counted | 29,007 | 1, 10 | 2, 13 | 49% | 55% |
| Counts as one of the 3 shared names | 30,893 | 1, 11 | 3, 14 | 54% | 64% |
| Links alone, as a name in both titles does | 48,222 | 2, 16 | 8, 24 | 77% | 81% |
| Links alone, however many memories hold it | 208,044 | 3, 45 | 16, 143 | 96% | 100% |

- The last two columns are circular: the key is the yardstick, so counting it raises them by construction. The cost is what the measurement shows: the pairs and what there is to read.
- The first three rows hold the key's name to the same limit as any name. 72 key groups are above the limit of their project and hold 2274 memories; 59 of them, with 832 memories, are in projects of fewer than 1334 memories, where 3% is under 40.
- With groups where every member is linked to every other: not counted gives 3166 groups, 25 of them of 11 or more, the largest 20, and 44% find their group; one of the 3 names gives 3254 groups and 49%; linking alone gives 3165 groups, 78 of 11 or more, the largest 31, and 67%, with 54% of the pairs inside a group linked by names.

**Where the index would be used**, measured on 2026-12-13 on the Claude Code transcripts of three projects of the first machine, against the names in the titles of the memories saved before each event:

| Project (memories) | Briefs to subagents that name something with a memory | Messages typed by the owner that do | File reads or edits of a file with a memory |
|---|---|---|---|
| Large, short learnings (1248) | 258 of 279, 92% | 6 of 121, 5% | 17% of 4269, 2 memories each (median) |
| Small (61) | 28 of 53, 53% | 3 of 127, 2% | 4% of 423 |
| Small, a web application (97) | 21 of 43, 49% | 5 of 153, 3% | 0% of 1074 |

In the first day of the usage log on that machine there were 32 `context` events and 1 `search`. So agents rarely ask the memory, and a brief to a subagent is where the names with memories appear. Whether the memories found would have helped the task was not judged.

**What `about` would print**, measured on 2026-12-13 on the 336 briefs to subagents in the transcripts of the large project of the first store (1145 memories), each against the memories saved before it:

- 268 briefs name something that a title holds. Such a brief names 11 things with a memory (median; 22 at the 90th percentile) and matches 28 memories (60 at the 75th percentile, 108 at the 90th, 158 at most). So the number of lines cuts the list in most briefs, and the order decides what is shown.
- The memories that match 2 names or more are 3 (median), 6 (75th percentile) and 14 (90th). 5 lines show all of them in 73% of the briefs, 10 lines in 85%, 15 in 94%, 20 in 97%. With 10 lines, 5 of them (median) match one name only and are the newest.
- The limit of a name ([topic-index-8](decisions.md)) is not applied by `about`, and it would change little: 6 names in a title are above it, all words, in the titles of 170 memories. With 10 lines the list is the same in 74% of the briefs, no brief loses every match, and 0.3 lines of a brief (mean) are shown only through such a name.
- Whether the memories shown would have helped the task was not judged.
