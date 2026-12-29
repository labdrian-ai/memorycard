<p align="center">
  <img src="assets/logo.svg" width="180" alt="memorycard logo: a retro cartridge stamped with an ouroboros">
</p>

# memorycard

Local-first persistent memory for coding agents. One Go binary, one SQLite file,
six MCP tools, dense retrieval boosted by keywords, with a lexical fallback.

[![ci](https://github.com/labdrian-ai/memorycard/actions/workflows/ci.yml/badge.svg)](https://github.com/labdrian-ai/memorycard/actions/workflows/ci.yml)
[![M8ven Score](https://m8ven.ai/badge/mcp/labdrian-ai/memorycard)](https://m8ven.ai/mcp/labdrian-ai/memorycard?s=readme)

Coding agents forget everything when a session ends. memorycard gives them a
memory they can save to and search by meaning, across sessions and across
agents, without a service or a cloud account. It speaks MCP, so it works with
Claude Code, Codex, OpenCode, Pi and any other MCP client.

Status: v0.11.1, episodic memory (decisions, fixes, discoveries, session summaries).

## Why

- **Cheap in tokens.** The six tool definitions cost about 970 tokens (budget
  1,500; estimated as bytes / 3.6 by the server test). A default search returns about 330 tokens for five results.
- **Finds what you mean.** Retrieval is dense (`bge-m3` through a local
  [ollama](https://ollama.com)), boosted by the query's keywords. On
  190 held-out natural questions over a real 3,400-memory store: hit@5 88 %,
  hit@1 71 %, median latency about 230 ms.
- **Never silently degraded.** If the embedder is down, search falls back to
  BM25 and says `mode: lexical`. Notes over 64 KB are saved as numbered parts
  of at most 48 KB, never truncated; saving the same `topic_key` again updates
  the parts in place. A save that lands on an archived memory (same
  `topic_key`, or the same title and body) restores it and says so.
- **Honest about confidence.** `confidence: low` flags results for questions
  the store knows nothing about. It cannot tell whether related memories hold
  the exact fact asked for (no retrieval score separates those cases), so the
  agent reading the results decides that.
- **No services.** Pure-Go SQLite (no cgo), no daemon, no network except the
  embedder: a local one by default, a hosted provider only if you set one.

## Install

Download the archive for your platform from
[Releases](https://github.com/labdrian-ai/memorycard/releases) and put
`memorycard` on your `PATH`, or build it with Go:

```sh
go install github.com/labdrian-ai/memorycard/cmd/memorycard@latest
```

A running `memorycard mcp` keeps its code until the client reconnects. When a
newer binary is installed over it, the next tool result says so once, with the
two versions and `/mcp` to reconnect. A build from a checkout also lists the
commits the new binary brings:

```sh
go build -ldflags "-X github.com/labdrian-ai/memorycard/internal/mcpserver.Version=0.12.0-dev+$(git rev-parse --short HEAD) \
  -X github.com/labdrian-ai/memorycard/internal/mcpserver.SourceDir=$PWD" -o ~/.local/bin/memorycard ./cmd/memorycard
```

Then pull the embedding model into a local [ollama](https://ollama.com).
Without it memorycard still works, with keyword search only.

```sh
ollama pull bge-m3
```

ollama unloads a model after 5 minutes without use, and the next search waits
for it to load: about 1.6 s instead of 0.13 s on a CPU-only machine. To keep it
longer, set `OLLAMA_KEEP_ALIVE` in the environment of the ollama server, for
example to `30m`. The cost is memory: `bge-m3` holds about 1.1 GB while loaded.
A search waits at most 15 seconds for its embedding, then answers by keywords.

## Try it

```sh
memorycard save --title "Auth model" --body "Signed tokens, 15 min expiry"
memorycard search "how do sessions expire"
```

For hooks: `memorycard project` prints the project the other commands resolve, and
`memorycard capture` reads text on stdin and saves each numbered or bulleted (`-`, `*`, `•`) item of its
`## Key Learnings` block as one memory (type `learning`, scope `project`,
topic `learning/<16 hex digits of its content hash>`, so each learning has its
own curated key and promotion to a vault can take it). The same input twice
adds nothing, nor does a learning already saved without a topic, and capturing
a learning again never overwrites an edit made to it. Input with no block saves
nothing and exits 0; a block with no items does too, and says so on stderr. `capture --transcript <file>` takes the subagent's transcript: when
it names paths in another git repository more often than in the working
directory's, the memories go to that repository's project. A pinned
`MEMORYCARD_PROJECT` still wins, and a missing transcript is ignored.

## What the commands return

### Search (`memorycard search`, `mem_search`)

- Session summaries recap whole sessions and match almost anything, so in a
  default search their dense score counts at 0.9: a summary ranks below a note
  that is about as close to the query, but still comes back when it alone
  holds the answer. Lexical-only search (no embedder) leaves them out. Use
  `--type session_summary` (MCP `type: "session_summary"`) to search only
  them. An exact topic-key query (one with a `/`) still finds any type.
- Date range: `--since YYYY-MM-DD` and `--until YYYY-MM-DD` (MCP `since`,
  `until`, both optional) keep memories created in that range, UTC days, both
  ends inclusive: `memorycard search --since 2026-11-05 --until 2026-11-05
  --type session_summary "x"`. Giving either also lets lexical search return
  session summaries, which a default search leaves out. An invalid date exits 2
  with `invalid --since date` (MCP: a tool error) and returns nothing.
- A document saved in parts (`<title> (part i/N)`) comes back once, as its
  best-matching part, with the other parts' ids: `[other parts: #11, #12]`. So
  `k` results are `k` distinct documents.
- With a model that has no confidence value (see
  [Configuration](#configuration)) a search with results says `confidence: unknown`.
- Confidence is judged on how similar the best match is, even when the query is
  an exact topic key. A topic-key match is still listed first, but it no longer
  marks the rest of the list "ok".
- Lexical search (embedder off): a query that reads as Spanish also searches the
  English words a note would use, so "¿por qué falló el despliegue?" also
  matches "failed" and "deployment". A query counts as Spanish when it has more
  Spanish than English function words (el, la, de, que, por...) or, with none,
  when it uses Spanish spelling (an accent, ñ, ¿ or ¡). Hybrid search (the
  default) does not translate: its dense ranking already matches across
  languages.

### List (`memorycard list`)

`memorycard list --topic-prefix P [--topic-prefix P2 ...] [--project NAME]
[--json]` lists the active memories of a project whose topic key starts with
any given prefix. Rows are ordered by their document key (a part
`<key>/part-N` counts as `<key>`), then by part number, then by id: a
document's parts stay together and in part order (`part-2` before `part-10`),
so `doc/big`, `doc/big/part-2`, `doc/big-x`. It is for tools that read a
family of keys (for example `procedural/candidates/`), not for finding things.

- Read-only: it records no read, so `use_count` and `last_used_at` stay as
  they are (`get` counts a use; `list` does not).
- Prefixes match literally: `_` and `%` are ordinary characters. A memory with
  no topic key never matches; superseded and archived memories are left out.
- Rows are listed as stored: a document saved in parts comes back as its
  parts (`<key>`, `<key>/part-2`, ...), each with its own body, not joined.
- A topic key can be live in several scopes (`project`, `personal`,
  `global`) and `list` returns each, so every JSON memory carries its `scope`.
- Text output is one line per memory, `#<id> <topic key>: <title>`, or
  `no results`; it does not show the scope (use `--json` to tell them apart).
  `--json` prints one object:
  `{"project": "p", "memories": [{"id": 7, "topic_key": "k/a",
  "scope": "project", "title": "T", "body": "..."}]}`, with `memories` always
  an array (`[]` when none match).
- `--project` defaults to the project the other commands resolve; an empty
  one, no `--topic-prefix` or an empty prefix exits 2 with the usage line.

### Resolve (`memorycard resolve`)

`memorycard resolve --source S --key K [--key K2 ...] [--json]` says which
memory each key of an [import](#importing-existing-memories) became, for
example `memorycard resolve --source engram --key 5595` for an Engram
observation id. It is for tools that hold ids recorded before the import.

- Read-only: it reads the import map and writes nothing, `use_count` included.
- A key that was saved in parts resolves to its part-1 memory. Two keys whose
  content the import merged into one memory resolve to the same id.
- A key the import never mapped (never imported, deleted in Engram before the
  import, not an Engram id at all) is reported, not an error: the exit code
  stays 0. Another source's key is never matched.
- Text output is one line per key, in the order given, duplicates included:
  `engram:5595 #812` or `engram:5595 unknown`. `--json` prints one object,
  `{"source": "engram", "ids": [{"key": "5595", "memory_id": 812},
  {"key": "7", "memory_id": null}]}`, with `memory_id` `null` for an unknown
  key.
- The map has no project: `--project` is not an option. A missing or empty
  `--source`, no `--key`, an empty `--key` or a positional argument exits 2
  with the usage line.

### Usage (`memorycard usage`)

`search`, `context` and `get`, from the CLI or MCP, and `about`, from the CLI,
each add one event to a log kept in the same database: the time, the project,
the query text (with `<private>` blocks redacted; for `about`, the names of the
text that a title held) and the ids returned or opened. A failed log write
never fails the call. `memorycard usage [--project P] [--since YYYY-MM-DD]
[--until YYYY-MM-DD] [--limit N]` summarises it: the events per tool, the number
of queries made for the project or for every project, how often each memory was
returned and opened, the active learnings that no search returned in the period,
and the learnings `capture` skipped as near-duplicates.

- Returned means a search result or a hit for a context query. A line of the
  context digest is not one: it is shown whatever the question was.
- `--project` defaults to the project the other commands resolve; `""` covers
  every project. The events counted are those made for the project; the figures
  per memory are for its memories, whichever project asked. So a memory can be
  returned by more than the `queries` line counts: a search of another project
  reaches it when it has global scope or when that search widens.
- A learning is considered if it was created by the end of the period, so read
  the `log:` and `queries` lines first: after a few days of log, most learnings
  are listed. A context without a query returns nothing, so it is no query.
- A never-returned line ends with what argues against archiving it: `opened N`
  (opened without being returned), `pinned`, or `not embedded` (it has no vector
  of the configured model, so a search by meaning cannot reach it; check
  `MEMORYCARD_EMBED_MODEL`, then run `memorycard embed`, which says when
  `--send-stored` is needed).
- A skipped learning is listed newest first with its day, the memory it matched,
  the cosine and its text, not cut, with credentials printed as `[REDACTED]` by
  the rules of `session ingest` below, which when in doubt hide ordinary words
  too. The log holds the only copy, with only `<private>` blocks redacted; to read
  it: `sqlite3 -readonly ~/.memorycard/memory.db "select at, query from events
  where tool = 'capture' order by id desc"`. Compare it with `memorycard get
  <id>`; if it said something new, save it.
- Each of the three lists shows 20 lines; `--limit 0` shows them whole.
- Read-only: it adds no event and leaves `use_count` as it is.

### Duplicates (`memorycard duplicates`)

`memorycard duplicates [--project P] [--min C] [--limit N]` groups the
near-duplicate active learnings by the cosine of their vectors, from `C`
(default 0.89 with `bge-m3` and 0.86 with `text-embedding-3-small`, the values
measured for them; any other model needs `--min`,
see [Configuration](#configuration); without `--min` it says so on stderr and
exits 2). Learnings are taken oldest first, and each one either repeats
the first learning of an earlier group or starts its own. So every score shown
is against the learning the group is listed under, and with every repeat
archived no two embedded learnings left are `C` similar. The count of repeats is
therefore not a count of all similar pairs: a learning like a repeat, but unlike
the first of its group, is not listed. Learnings of different projects are never
compared.

Read both before archiving either: a high cosine does not say they agree, and
the newer one may correct the older. The vectors compared cover the title and
the first 1500 characters of the body.

- `--project` defaults to the project the other commands resolve; `""` covers
  every project. `--limit` shows 20 groups, the largest first; `0` shows all.
- A pinned learning is marked `[pinned]`.
- A learning with no vector of the configured model is left out and counted in
  the header. If the count is nearly all of them, check
  `MEMORYCARD_EMBED_MODEL` first: `memorycard embed` with another model replaces
  the stored vectors, the ones a hosted provider is involved in only with
  `--send-stored` (see [Configuration](#configuration)).
- Read-only: it archives nothing (that is `mem_update`), adds no event and does
  not call the embedder. It needs the embedder on, because the configured model
  says which vectors to compare.

### Repeats (`memorycard repeats`)

`memorycard repeats [--project P] [--limit N]` lists the question topics of a
project: what agents keep asking about. A question is a `search`, or a `context`
with a query, logged for a project (a search over every project is of none and is
left out). Its words are the lower-case, accent-folded words of the text, with a
final `s` dropped from words over 4 letters and a fixed list of common English
and Spanish words left out. Two questions of one project are linked when they
share at least 2 words and at least 0.4 of the words of the shorter one; linked
questions are joined in chains, so A and C are one topic when A links B and B
links C.

A topic is shown only with 3 or more questions on 2 or more UTC days, so the
burst of one session is not one. It is of one project, and has an id (`q` and the
event id of its oldest question), its questions oldest first, the words shown by
more than half of them, and the active memories its questions returned, most
returned first. The digest lines of a `context` event are not returned memories,
and a memory counts once per question.

Credentials in the text of a question or a skipped learning are printed as
`[REDACTED]`, by the rules of `session ingest` below, which when in doubt hide
ordinary words too. The log keeps the text as it was, and questions are linked by
that text; a word hidden in a question does not count as shown there.

After the question topics, the report lists the fact topics: what the store
keeps learning again. A fact is an active memory of type `learning` (decisions,
session summaries and the rest are left out), and its words are those of its
title. Two titles of one project are linked when they share at least 3 words and
at least 0.5 of the words of the shorter one. A group is a clique: every member
is linked to every other, so a chain A-B, B-C without A-C is not a group of 3.
Groups are built from the linked pairs with the highest share first (ties by
lower ids), joining two groups only when every member of one is linked to every
member of the other.

A learning that `capture` skipped (a `capture` event) counts once more, on its
UTC day, for the memory it repeated, when that is an active learning of the
event's project; it links nothing. A group is a fact topic with 3 or more times
(memories plus skips) on 2 or more UTC days, so one memory with 2 skips on other
days is one. It has an id (`f` and its oldest memory's id), its times and days,
its memories (id, creation day, title) and the skipped learnings (day, and the
text cut at 120 characters), most times first.

- `--project` defaults to the project the other commands resolve; `""` covers
  every project, each topic still of one project. `--limit` shows 20 topics of
  each list, the largest first; `0` shows all.
- Read-only: it changes nothing, adds no event and never calls the embedder.

### Names (`memorycard names`)

`memorycard names [--project P]` counts the names the active memories of a
project hold, and the pairs of memories that candidate link rules would give.
A name is code in backticks, or an identifier of a recognisable shape (a flag, a
file, a path, a code, `UPPER_SNAKE`, `camelCase`, `snake_case`, `kebab-case`),
found in the title, in the first 1500 characters of the body (the text the
embedder reads) and in the topic key (its first two `/` segments). A name belongs
to its project: the same text in two projects is two names.

The report gives how many memories hold a name (in the title or the body, in the
title, a topic key, none), the names by place, kind and by how many memories
hold them, and, for each of three share caps (1%, 3%, 10% of the project's
memories, never below 3 memories), the pairs, the linked memories and the median
number of memories each is paired with under seven rules (a name in both titles;
1, 2, 3, 4 or 6 shared names; the topic key's name).

It then gives the counts of the decided link rule. Two memories of a project are
linked when they share a name that links and has the place title in both, or the
topic key's name, or 3 names or more that each holds in the title or the body (a
name one holds only as its topic key's name does not count). A name links when
at most 3% of its project's memories hold it and at most 40, or 3 or fewer hold
it. A group is a set of 2 memories or more that are all linked to each other;
each memory is in at most one group, so a memory about two things joins only one
of them. The three lines give the pairs, the linked memories and the median
number of memories each is linked to (over all counted memories), then the
groups, the memories in them and the largest group.

- `--project` defaults to the project the other commands resolve; `""` covers
  every project. A positional argument exits 2 with the usage line.
- Session summaries are left out and counted in the second line.
- It prints counts only: never a title, a body, a topic key or a name.
- Read-only: it writes nothing (no event, no use count) and does not call the
  embedder, so it works with `MEMORYCARD_EMBED=off`.

### About (`memorycard about`)

`memorycard about [--project P] [<text>]` prints the memories whose title holds
a name of the text. The text is the arguments joined by a space, or stdin when
there are none; text that is empty after trimming exits 2 with the usage line.
A name is the same as for `names` (code in backticks, or an identifier of a
recognisable shape), and a title holds it when the name is one of the title's
names: a plain word of the title that equals a part of the name does not count.

- One line per memory, in the form of a `search` title line: `#<id> <type>:
  <title>`, the title on one line with every run of whitespace folded to one
  space. The memory that holds more distinct names of the text comes first;
  ties go to the newest (the higher id). At most 10 lines. With no match it
  prints nothing and exits 0.
- A text is read by at most 200 of its names, the first in alphabetical order,
  so a pasted log cannot make one call run thousands of lookups. The briefs of
  subagents hold 21 names at the median and 129 at most.
- Session summaries, archived and superseded memories and other projects are
  left out. `--project` defaults to the project the other commands resolve; `""`
  covers every project.
- It adds one `about` event to the usage log per call, also when nothing
  matched: the project asked, the ids printed in order and, as the query, the
  names of the text that a title held (not the text). It writes nothing else (no
  use count, no change to a memory) and does not call the embedder, so it works
  with `MEMORYCARD_EMBED=off`.

### Review (`memorycard review`)

`memorycard review [--project P] [--name N] [--limit N]` lists the groups of
linked memories of a project, so a reader can supersede the ones that repeat
each other. A group is a set of memories where every member is linked to every
other. Two memories are linked in one of three ways: they share a name that both
titles hold; or they share 3 names or more that each holds in the title or in the
first 1500 characters of the body; or their topic keys give the same name (the
key's first two segments). A name links only when 3 memories or fewer hold it, or
when at most 3% of the project's memories and at most 40 do; a name held by more
is too common to say anything. A memory about two things joins only one group.

```
project: p
memories: 120 (4 session summaries left out)
groups: 7, memories in them 19

group of 3: area/topic, somename
  #12 2026-11-02 learning: title (0.934 to #15)
  ...

with no name: 31
  #3 2026-10-30 decision: title
```

- Groups come largest first, ties by the lowest member id. Each shows the names
  all its members hold, a topic key's name among them (none, when no name is
  held by every member: each pair of the group shares one, but not the same). The memories that hold no name are listed apart
  under `with no name`, by id.
- With the embedder configured, each member of a group shown carries `(<cosine>
  to #<id>)`: its highest cosine to another member of its group, from the stored
  first-window vectors of the configured model. Members come by that cosine,
  highest first, so the pairs that most likely repeat each other are at the top;
  a member with no vector of the model comes last. With `MEMORYCARD_EMBED=off`
  the members come by id and no cosine shows. It never calls the embedder.
- `--limit N` shows N groups, and N of the memories with no name (default 20, 0
  for all); the counts are of the whole list. With `--name` it shows N of the
  memories that hold the name, and the first line says `(first N shown)` when it
  cuts the list. A negative value, or a positional
  argument, exits 2 with the usage line.
- `--name N` lists the memories of one name instead: the ones that hold it in
  the title first, then the others, each by id, with the places that hold it
  (`title`, `body`, `key`) and whether the name links. N is lower-cased with its
  leading dashes stripped; a topic key's name is its first two segments. It needs
  one project: with `--project ""` it exits 2.
- `--project` defaults to the project the other commands resolve; `""` covers
  every project in one list, each group tagged `[<project>]`.
- Session summaries, archived and superseded memories are left out.
- Read-only: no event, no use count, no change to a memory. Superseding and
  archiving stay with `mem_save` and `mem_update`.

### Get (`memorycard get`, `mem_get`)

`memorycard get [--history] <id>` prints the current version only, ending with
a line such as `(5 earlier versions not shown; --history shows them)` when
there are earlier ones. `--history` (before or after the id) adds them. MCP
`mem_get` takes an optional `history` boolean.

### Save and capture

When a save writes text and an embedder is on, the result lists up to 3 active
memories of the same project and type whose meaning is close (cosine ≥ 0.75 with
`bge-m3`; see [Configuration](#configuration) for other models),
closest first:

```text
created #3772
similar active memories (if one is outdated, save again with supersedes=<id>):
  #3586 (0.87): Hybrid search hurts the private gold set; stays opt-in
```

To retire an outdated one, save the new memory again with `supersedes=<id>`
(CLI: `--supersedes <id>`); the old one leaves search, the digest and these
hints. Session summaries get no hints. The `possible duplicate of #N` line
(cosine ≥ 0.97 with `bge-m3`) stays as before.

Saving the content of a superseded memory again stores nothing, so an outdated
fact does not come back by being repeated. The answer names what replaced it, and
says so when that memory is not active either:

```text
duplicate of #3586 (nothing written)
that content was replaced by #3772; to go back to it, save it again with supersedes=3772
```

With `supersedes`, that save stores the content as a new active memory. While the
memory that replaced it is active, `supersedes` has to name that one; any other id
is an error that says which to pass.
`mem_update` with `archive` answers `unchanged` when the memory was already in
that state, or is superseded.

A document stored in parts is retired whole: `supersedes` or `archive` with the
id of any part acts on all of them, restoring included, and the answer lists
them (`superseded as one document: #12 #13 #14`). One part cannot be archived
alone. The parts are found by title, part number and topic key; when one is
missing or two memories claim the same one, only the memory named changes and a
warning says why. Parts left over from a longer version are not restored.

Case and white space do not count when looking for a duplicate. They do in a
save under a `topic_key` that exists and in a `mem_update`: a text that differs
only in them updates the memory, with a version. Only a difference in the white
space at the end of a line answers `unchanged`.

`capture` skips items shorter than 60 characters and items with a probe marker
(a word ending in "probe" followed by digits, such as `codexprobe1730`). With
an embedder it also skips an item that an active memory of the project, of any
type, already says: a cosine of 0.89 or above with `bge-m3` (0.86 with `text-embedding-3-small`), and every number of the item
also in that memory, so that "the limit is 64 KB" is not taken for a repeat of
"the limit is 16 KB". A correction whose numbers that memory already holds is
skipped too: one that changes none, swaps two, or uses a number found there for
something else. The
line names the memory (`skipped (near-duplicate of #N): <title>`) and the item's
text is kept in the usage log (tool `capture`), its only copy, which
`memorycard usage` lists with credentials redacted; if the log cannot be written the item is saved
instead. The
title is the item's first sentence, cut at 100 characters on a word boundary.
The items, every chunk included, are embedded together before they are saved,
waiting at most 10 seconds. When the time runs out or the embedder fails, the
items embedded before that are treated as usual; the rest are saved without the
near-duplicate check and tried once more in the time left. Those still without
an embedding get no hints and stay pending until a later catch-up or
`memorycard embed`. A warning says how many missed the check. The others get the same hints a
single save gives, compared only with memories saved before them. A last line
reports the counts: `captured: 3 saved, 2 skipped (1 too short, 1 duplicate)`.

In a block that starts with a bullet, each bullet indented no more than the
first is an item. In a block that starts with a number, a bullet right under an
item is part of it; one after a blank line is an item of its own, and so are the
bullets that follow it. A deeper bullet is never an item, nor is a thematic break
(`---`, `* * *`), which ends the item before it unless it is indented deeper. A `<private>` block over several
lines is redacted before the items are read, so an item that was only that is
skipped as too short, and an opening and a closing tag mentioned apart hide what
is between them. An item that cannot be saved, such as one that
is wholly `<private>` on one line, is named on stderr (`not saved: <title>: <reason>`) and
counted (`, 1 failed`); the items after it are saved, and `capture` exits 1.

`capture --from claude-subagent` is the form for a Claude Code hook: it reads
the hook event on stdin instead of plain text. A `SubagentStop` event gives its
`last_assistant_message`; a `PostToolUse` event of the `SubagentHandback` tool
gives `tool_input.message` (a subagent that hands back with that tool delivers
its report there). The text then goes through the rules above, so the same
report arriving through both events is saved once. The project comes from the
event's `cwd` (a worktree files under its main checkout; `MEMORYCARD_PROJECT`
wins), and `agent_transcript_path` works like `--transcript`. Any other event,
empty text or unreadable input saves nothing, says why on stderr and exits 0: a
hook never fails the session, not even when an item cannot be saved. An unknown `--from` value exits 2.

`save --defer-embed` stores the memory without calling the embedder (no vector,
no similar-memory hints); `memorycard stats` counts it under `without
embedding` until `memorycard embed`, or the catch-up below, indexes it.

### Catching up pending memories

A memory without a vector cannot be returned by a search by meaning. After
embedding their own memories, `capture` and `session ingest --from
claude-postcompact` spend what is left of their 10 s embedding the first window of the other active memories that have
none, newest first, in any project. While there is a backlog, they take the
full 10 s; `memorycard embed` clears it. A memory the embedder rejects is passed
over. "None" means none of the configured model: with another
`MEMORYCARD_EMBED_MODEL` these commands replace stored vectors, as `embed` does,
except a vector of a hosted model, which is kept. With a hosted provider they
leave out the memories held back (see [Configuration](#configuration)).

### Session ingest (`memorycard session ingest`)

`memorycard session ingest --from claude-postcompact` reads a Claude Code
PostCompact hook event on stdin (`session_id`, `cwd`, `transcript_path`,
`compact_summary`, optional `agent_id`) and keeps one `session_summary` memory
per session, with topic_key `session/<session_id>`: each compaction updates it.
It prints nothing and always exits 0, so a hook never fails the session; when it
saves nothing (malformed JSON, empty summary, no session id, an unopenable
store) the reason goes to stderr. An event with `agent_id` (a subagent) is
ignored. Only a bad `--from` or a missing verb exits 2.

- Body: the sections Primary Request, Errors and fixes, Problem Solving, Pending
  Tasks and Current Work, plus the user messages as a list (each item cut to 160
  characters, the list to 1500 bytes). Key Technical Concepts, Files and Code and
  Optional Next Step are dropped. Headings may read `1. X`, `1. **X**`, `## 1. X`
  or lowercase. A summary without those sections is kept as its first 4096 bytes.
  The body is capped at 64 KB so it stays one memory.
- Title: `Session YYYY-MM-DD · <project> · <first line of the primary request>`
  (80 characters). The first body line is `Date: <ISO start> · cwd: <cwd> ·
  transcript: <path>`; the date is the timestamp of the transcript's first line,
  or the ingest time (UTC) when it cannot be read.
- Project: resolved from `cwd`; inside a git worktree it is the main checkout's
  project. `MEMORYCARD_PROJECT` still wins.
- Secrets are replaced by `[REDACTED]` on `session ingest` and `session
  backfill`, and in what `repeats` and `usage` print from the log: values of
  KEY/PASSWORD/SECRET/TOKEN assignments (`NAME=value`), `Bearer` tokens, the
  tokens of GitHub, GitLab, Slack, Stripe and Google, `sk-` and AWS `AKIA` keys,
  JWTs, PEM blocks and `user:pass@` in URLs. So is `name: value` on one line, in
  any case, when the name ends in `password`, `passwd`, `secret`, `key` or
  `token`: one word, or the rest of the line for a password. In doubt it is
  redacted, so ordinary text such as `topic key: x` goes too; a plain number is
  kept in `NAME=value` (`max_tokens=4096`) unless the name says password or
  secret. A private-key header with no end takes only the lines that look like a
  key.
- The memory is saved first, then its first window (title and first 1500
  characters) is embedded, so a search by meaning can return it. The command
  waits at most 10 s for the embedder. With the embedder off, down or slower
  than that, the memory stays saved without a vector (on a failure the reason
  goes to stderr). A later catch-up or `memorycard embed` indexes it; only
  `embed` adds the further chunks of a long summary.
- In what is left of those 10 s, it catches up other memories (see below).

`memorycard session ingest --from claude-session-end` reads a Claude Code
SessionEnd hook event on stdin (`session_id`, `cwd`, `transcript_path`) and saves
the session's episode: the same `session_summary` memory and topic_key, made from
the transcript with no model call, so a session ended before it ever compacted
leaves one too. It prints nothing and always exits 0.

- Which sessions: interactive ones with 10 or more tool calls. A headless run, a
  shorter session and one where the agent finished no turn and Claude Code wrote
  no recap save nothing.
- Body: the `Date:` line, the last recap Claude Code wrote, if any, then the text
  with which the agent ended each turn, oldest first. API errors and subagent
  messages are left out. Over 8 KB, the oldest turn ends are dropped.
- Title: as above, ending in Claude Code's title of the session, else the first
  line of the recap, else the first line of the longest turn end.
- A session that compacted keeps its compaction summary, and the turn ends since
  the last compaction go after it, 8 KB at most. When the same session ends
  again, the memory is updated in place.
- The memory under the session's key is looked up in the session's project
  first, then in the others, and updated where it is. It is left as it is when
  it is archived or superseded, when something else wrote it (`mem_session`), and
  when it is a compaction summary a hosted provider holds back, since an edit
  would send its whole text. An episode that is held is made again and stays
  held.
- Project and redaction are as above. It does not call the embedder, because
  Claude Code gives a SessionEnd hook 1.5 s: the memory has no vector until a
  catch-up or `memorycard embed`.

### Past sessions (`memorycard session backfill`)

`memorycard session backfill [--dry-run] [--dir DIR ...]` saves the same episode
for the sessions that ended before the hook was there, or whose hook could not
write, from the transcripts Claude Code still has on disk.

```sh
memorycard session backfill --dry-run   # count them per project, save nothing
memorycard session backfill
memorycard embed                        # index them
```

- Where: `DIR/projects/*/*.jsonl`. `DIR` is a Claude Code config directory and
  may be given more than once; the default is `$CLAUDE_CONFIG_DIR`, else
  `~/.claude`. A `DIR` with no `projects` directory exits 1 before anything is
  saved.
- Which sessions: those the hook would save, except one that already has a
  memory under `session/<id>` (in any project, also archived or superseded) and
  one whose transcript was written in the last 24 hours, which may still be
  open. It never changes a memory, so a second run creates nothing.
- Date: the memory is created when the session started and last updated when the
  agent last wrote in it, so `--since` and `--until` find it on its day and the
  digest sorts it by that date, not by the day of the backfill.
- Project: resolved from the last directory the session worked in that still
  exists. `MEMORYCARD_PROJECT` is not applied, since the sessions are of many
  projects. When none of a session's directories exists, such as a removed
  worktree, the last one resolves as any missing directory does, usually to its
  own name: the output lists those directories with the project their episodes
  get. To file them under another, put a `.memorycard` file with its name in a
  directory above them before the run.
- Output: the episodes per project, and how many sessions got none for each
  reason. An unreadable transcript is named on stderr and the run goes on.
- It does not call the embedder. With a hosted provider the episodes are held,
  also when the provider is already configured: `memorycard embed --send-stored`
  sends them.

### Session digest (`memorycard context`, `mem_context`)

`memorycard context [--project P] [--query Q | <query>]` prints a project's
digest in up to 2048 bytes: pinned memories, then at most 3 stale decisions to
review (`... N more stale (use mem_search)` when there are more), then the most
recent memories.

A document stored in parts is one line, `#<part 1 id> ... Title (N parts)`.
Session summaries take one line, and so do the automated mirrors (documents
under `sdd/`, `odd/` or `project/` topic keys whose title starts with their
topic key, and architecture notes under `sdd/` or `odd/`; a hand-titled
architecture note under `project/`, such as an ADR, keeps its own line): the
newest one with `(+N more session
summaries)` or `(+N more mirrors)`. Learnings take up to three lines, the
newest ones, and the third ends with `(+N more learnings)` when there are more;
a pinned learning keeps its own line and does not count. What the 2048 bytes
leave out is counted at the end, `... N more (use mem_search)`, with the
memories a cut line stood for. `--project` picks the project. A query
(`--query`, or positional words) appends `top hits for "<query>":` with the top
5 search hits. `mem_context` takes the same optional `query`.

### Long memories are embedded in chunks

A body longer than the embed window (1500 characters) is embedded as
overlapping chunks: windows of 1500 characters with 200 of overlap, each
prefixed with the title. Dense search scores the memory by its first window,
lifted by 15% of the gap up to its best chunk: a passage deep inside a long
note can raise it above other long notes, but not past a note that matches
better as a whole. Saving or editing a memory replaces all of its chunks.

`memorycard embed` first embeds the first window of every memory that has no
vector, so each can be returned by a search by meaning as soon as possible, and
only then the further chunks. A memory with only its first window, as every
memory embedded before chunking has, stays searchable meanwhile (about one
chunk per second on a CPU-only ollama).

### Database schema

Opening the store migrates it, and an older build then refuses to open it. The
last four migrations only add something, so dropping it returns the database to
an earlier version:

- v6 added `embed_marks`, which marks the memories a hosted embedder may send
  (see [Configuration](#configuration)), and v7 a trigger that takes the mark
  off an edited memory. The trigger names the table, so drop both. To return to
  v5, which forgets the marks, so every memory is held for a hosted embedder
  until `memorycard embed --send-stored`:
  `sqlite3 memory.db "drop trigger if exists memories_marks_au; drop table embed_marks; pragma user_version = 5"`.
- v5 added `events`, the usage log. To return to v4, which discards the log and
  with it the only copy of the learnings `capture` skipped:
  `sqlite3 memory.db "drop table events; pragma user_version = 4"`.
- v4 added `vector_chunks`. To return from v4 to v3:
  `sqlite3 memory.db "drop table vector_chunks; pragma user_version = 3"`.

## Connect your agent

memorycard serves its tools over stdio with `memorycard mcp`.

Claude Code, with the plugin (this repository is its marketplace):

```sh
/plugin marketplace add labdrian-ai/memorycard
/plugin install memorycard@memorycard
```

It sets up the MCP server, a session summary on each compaction and when a
session ends, background `memorycard embed` at session start, and the project
digest at session start.
The `memorycard` binary must be on `PATH`; without it the hooks do nothing, and
with a binary that has no `--from claude-session-end` a session that ends saves
nothing.
The plugin also asks subagents to end their report with a Key Learnings section and saves it;
saving those learnings needs memorycard v0.5.0 or newer.

Claude Code, MCP server only:

```sh
claude mcp add --scope user memorycard -- memorycard mcp
```

Codex (`~/.codex/config.toml`):

```toml
[mcp_servers.memorycard]
command = "memorycard"
args = ["mcp"]
```

OpenCode (`opencode.json`):

```json
{
  "mcp": {
    "memorycard": { "type": "local", "command": ["memorycard", "mcp"] }
  }
}
```

Pi (`~/.pi/agent/mcp.json`):

```json
{
  "mcpServers": {
    "memorycard": { "command": "memorycard", "args": ["mcp"] }
  }
}
```

MCP tools: `mem_save`, `mem_search`, `mem_get`, `mem_update`, `mem_context`,
`mem_session`. Diagnostics (`stats`, `embed`, `import`, `version`) live in the
CLI.

The server resolves its default project once, from the directory it was
started in. `mem_save` and `mem_context` also take `cwd` (or its alias
`directory`), an absolute path that resolves the project on that call, the
same way as `MEMORYCARD_PROJECT` below; an explicit `project` still wins.

Agents use memory best when told when to save and search. A line like this in
your agent instructions (`CLAUDE.md`, `AGENTS.md`) is enough to start:

> Search memorycard before starting work that may have been done before. After
> a decision, a bug fix or a non-obvious discovery, save it with `mem_save`.

## Configuration

| Variable | Meaning |
|---|---|
| `MEMORYCARD_DB` | database path |
| `MEMORYCARD_PROJECT` | project name; if unset it is resolved as: a `.memorycard` file (first line) in the directory or above, the git `origin` remote name, the git root name, the directory name; a linked worktree resolves as its main checkout. Every agent started inside the same repository, worktrees included, shares one project |
| `MEMORYCARD_EMBED=off` | disable the embedder (lexical only) |
| `MEMORYCARD_OLLAMA_URL` | ollama endpoint |
| `MEMORYCARD_EMBED_URL` | base URL with its version path (`https://api.openai.com/v1` for `openai`, `https://generativelanguage.googleapis.com/v1beta` for `gemini`); for ollama it wins over `MEMORYCARD_OLLAMA_URL`. A URL of another machine needs `MEMORYCARD_EMBED_PROVIDER` set by name, else the configuration is invalid |
| `MEMORYCARD_EMBED_PROVIDER` | `ollama` (default), `openai` or `gemini` |
| `MEMORYCARD_EMBED_MODEL` | embedding model (default `bge-m3`; `text-embedding-3-small` for `openai`, `gemini-embedding-2` for `gemini`). See "Similarity values" below |
| `MEMORYCARD_EMBED_API_KEY` | API key; without it `OPENAI_API_KEY` or `GEMINI_API_KEY` is used, only when the URL is the provider's official one (`https://api.openai.com/v1`, `https://generativelanguage.googleapis.com/v1beta`). Optional at any other URL |
| `MEMORYCARD_EMBED_DIM` | output dimension, `openai` and `gemini` only (default: the model's own) |
| `MEMORYCARD_SEARCH=dense` | rank by meaning only. The default, `hybrid`, boosts meaning with the query's keywords and a light BM25 fusion (the mode measured in [Benchmark](#benchmark)) |

**Similarity values belong to a model.** Two models have them. With `bge-m3` (`bge-m3:latest` is the same model): the near-duplicate cosine 0.89 (`capture` and the default of `duplicates`), the duplicate hint 0.97, the similar-memory cosine 0.75 and the confidence cosine 0.48. With OpenAI's `text-embedding-3-small` at its default dimension (`MEMORYCARD_EMBED_DIM` unset): 0.86, 0.94, 0.61 and 0.39. With any other model, or a dimension set, which has none of a value: `capture` skips no near-duplicate, `save` names no possible duplicate and no similar memory, a search with results says `confidence: unknown` (so it does not widen to other projects), and `duplicates` needs `--min C`. Saving, embedding and ranking do not change.

With `MEMORYCARD_EMBED_PROVIDER=openai`, memorycard sends the text of memories and your search queries to the OpenAI embeddings API. Any OpenAI-compatible server works through `MEMORYCARD_EMBED_URL`, for example ollama's own at `http://localhost:11434/v1`. `OPENAI_API_KEY` is read only at the official URL, so it never reaches another server. With `gemini`, memorycard sends them to the Gemini API in the same way; on the free tier Google uses the content to improve its products, so use a project with active billing. What is sent is redacted with the same patterns as `session ingest`: a credential in a memory or a query is replaced by `[REDACTED]` before the request, whichever way the text is cut into windows. Detection is by shape, so a credential it does not recognise is sent. A memory over 64 KB is stored in parts and each is redacted alone, so a credential cut between two parts, or by the title an import derives for them, may be sent too. The stored text is not changed. ollama, wherever its URL points, and a provider at a loopback URL get the text as it is. Vectors are stored under the model `openai:<model>` or `gemini:<model>` (with `@<dim>` when a dimension is set), so switching provider needs `memorycard embed`. Between two ollama models, or from ollama to a local OpenAI-compatible server, that replaces the vectors. A stored `openai:` or `gemini:` vector is kept, also when a local server made it, and so is an ollama vector when the new embedder is hosted: they are replaced only by `memorycard embed --send-stored`, or by an edit of the memory's text (see below). Whoever changes the model of a local OpenAI-compatible server runs `--send-stored` once. A failed request makes search fall back to words. When the provider limits requests (HTTP 429), `memorycard embed` waits and retries, up to six tries and never more than five minutes for one wait, except when the credit, the spend limit or the quota is exhausted; `save` and `search` never wait, and what was not embedded stays pending. The published benchmark numbers were measured with `bge-m3` only.

**Memories saved without the hosted provider are not sent.** Saving or editing a memory while a hosted provider (`openai` or `gemini`, unless its URL is a loopback address) is configured marks it for that model and host. A memory without the mark of the current model and host is held: it stays on your machine. That covers what was stored before you chose the provider, what you saved with ollama or with `MEMORYCARD_EMBED=off` between two uses, what was saved for another model or another server, what `import engram` brought in (the import says how many are held), and the episodes of past sessions that `session backfill` made. `memorycard embed`, the catch-up of `capture` and `session ingest`, and the plugin's `embed` at session start leave held memories out, and `embed` says how many there are. Memories saved or edited while the provider is configured, and queries, are sent; a pin, an archive or a restore changes no mark, only an edit of the text does, and an edit made with another configuration removes the mark. `memorycard embed --send-stored` prints how many are held and which host and model receive them, then sends what was stored when it started; a memory saved or edited while it runs follows the rule above. It asks nothing, the command is the step, and it writes no mark, so an interrupted run leaves the rest held. Only active memories are sent: an archived or superseded one is not, since search never reads it, and `--send-stored` does not count it. `memorycard stats` shows the host that receives memory text and how many memories are held. Memories that already have a vector of another model are left out in the same way: `embed` says how many, `--send-stored` replaces them, and with ollama it prints how many vectors of a hosted model it replaces, and sends nothing to a hosted provider. A text `capture` finds already stored is not sent again. If a mark is missing for any reason the memory is held. With `ollama`, or a loopback URL, nothing is held.

An invalid embedder configuration (an unknown `MEMORYCARD_EMBED_PROVIDER`, a missing API key, or a bad `MEMORYCARD_EMBED_DIM`) does not stop memorycard: it works by text, as with `MEMORYCARD_EMBED=off`, and says why on stderr, in `stats` and in the warning `embedding pending: <reason>` of a save. `embed` and `duplicates` fail with the reason.

## Importing existing memories

An existing Engram database can be copied in:

```sh
sqlite3 ~/.engram/engram.db ".backup engram-copy.db"
memorycard import engram engram-copy.db
memorycard embed
```

With a hosted provider the imported memories are held, and the last step is
`memorycard embed --send-stored` (see [Configuration](#configuration)).

The import is read-only on the source, resumable, merges exact duplicates,
splits oversized notes into parts instead of truncating, and maps judged
`supersedes` relations. Rerun it to reconcile deletions: a memory that copies
an observation Engram has since deleted (imported, or with its `topic_key` or
its exact content) is archived, unless it was written after the deletion or a
live observation still holds that key or content. `archived deleted` counts
them.

The import keeps which source key became which memory, so ids recorded
before the import still resolve: `memorycard resolve --source engram --key
<id>` prints the memory (see [Resolve](#resolve-memorycard-resolve)).

## Benchmark

Retrieval on [LongMemEval_S](https://huggingface.co/datasets/xiaowu0162/longmemeval-cleaned)
(`longmemeval_s_cleaned.json`, 500 questions, each with its own haystack of
about 50 sessions). Each question gets a fresh database with one memory per
session; the 30 abstention questions are excluded. recall_any@k is the share of
questions whose answer session is in the top k.

| System | any@1 | any@5 | any@10 |
|---|---|---|---|
| memorycard, default search | 86.8 % | 98.1 % | 98.9 % |
| memorycard, `MEMORYCARD_SEARCH=dense` | 81.3 % | 93.6 % | 97.0 % |
| MemPalace raw, same 470 questions | 81.7 % | 96.6 % | 98.3 % |

The MemPalace row is scored from the per-question results its authors
published. Their best mode, hybrid_v4, was tuned on 50 questions and reports
90.1 % any@1 and 98.3 % any@5 on the other 450 (424 without abstentions);
memorycard scores 86.3 % and 97.9 % on those same 424.

Default search ranks by meaning (dense cosine), multiplies each score by
1 + 0.3 × the share of query words found in the title and the best
1500-character window of the body, then fuses the top 10 BM25 results at half
weight, never moving the dense winner. Choices were made on a private set of
190 mostly Spanish questions, where it lifts hit@1 on all three splits (see
[the LongMemEval work](docs/playbook/works/longmemeval-benchmark/spec.md)). Per-question results:
[`bench/results/longmemeval-s-hybrid-session.jsonl`](bench/results/longmemeval-s-hybrid-session.jsonl).
CPU only, `bge-m3` through a local ollama, search p50 about 230 ms on a store
of 3,600 memories, query embedding included.

The default-search figures in this section, end-to-end QA and LoCoMo included,
are from v0.2.0, with a rank fusion constant of 60. Since v0.10.0 the constant is
5, chosen on 249 private questions: hit@5 went from 209 to 216, with none lost.
The figures were not rerun in their own setup. A LongMemEval_S run of both
constants over cached first-window vectors, which is not that setup, raised all@5
from 86.2% to 89.4% and left any@1 at 86.8%.

Reproduce (embeddings are cached by content, so reruns and resumed runs are
cheap):

```sh
go run ./cmd/mc-bench -data longmemeval_s_cleaned.json -granularity session \
  -hybrid -cache cache.db -out run.jsonl
```

End-to-end QA gives the top k sessions of the default search to a reader
model and scores its answer with a judge model, both through the
[Codex CLI](https://github.com/openai/codex), using the official LongMemEval
reader and judge prompts (abstention questions included). With `gpt-6.1-sol`
as reader and judge, on all 500 questions:

| Question type | n | top 5 | top 10 | top 20 | top 20, careful reader |
|---|---|---|---|---|---|
| single-session-user | 70 | 98.6 % | 100.0 % | 98.6 % | 98.6 % |
| single-session-assistant | 56 | 100.0 % | 100.0 % | 100.0 % | 100.0 % |
| single-session-preference | 30 | 93.3 % | 93.3 % | 96.7 % | 93.3 % |
| knowledge-update | 78 | 91.0 % | 94.9 % | 93.6 % | 97.4 % |
| temporal-reasoning | 133 | 85.0 % | 90.2 % | 94.0 % | 94.7 % |
| multi-session | 133 | 73.7 % | 81.2 % | 90.2 % | 88.7 % |
| abstention (subset of the above) | 30 | 80.0 % | 86.7 % | 80.0 % | 90.0 % |
| **all** | 500 | **87.0 %** | **91.2 %** | **94.4 %** | **94.6 %** |

Reading 10 sessions instead of 5 fixes 21 questions and breaks none. Reading
20 instead of 10 fixes 24 more and breaks 8: with more sessions the reader
sometimes picks an outdated value or answers a question it should decline.
Of the 22 answerable questions still wrong at top 20, 17 read all of their
answer sessions. The judge runs without temperature control, so a rerun can
move a question or two.

The last column is not the official reader: `-reader careful` adds four
rules to its prompt (take the most recent value of a fact that changed, list
items before counting them, write down the dates in time arithmetic, decline
when the exact thing asked about is never mentioned). The rules were written
and then narrowed by looking at the misses of these same 500 questions, so
treat it as tuned. Its total is one question above the official reader,
within the judge's noise; what changes is the mix: it declines unanswerable
questions far more often and picks the updated value, at the cost of a few
multi-session and preference questions. Per-question results:
[`bench/results/longmemeval-s-qa-gpt-6.1-sol.jsonl`](bench/results/longmemeval-s-qa-gpt-6.1-sol.jsonl)
(top 5),
[`bench/results/longmemeval-s-qa-gpt-6.1-sol-k10.jsonl`](bench/results/longmemeval-s-qa-gpt-6.1-sol-k10.jsonl)
(top 10),
[`bench/results/longmemeval-s-qa-gpt-6.1-sol-k20.jsonl`](bench/results/longmemeval-s-qa-gpt-6.1-sol-k20.jsonl)
(top 20) and
[`bench/results/longmemeval-s-qa-gpt-6.1-sol-k20-careful.jsonl`](bench/results/longmemeval-s-qa-gpt-6.1-sol-k20-careful.jsonl)
(top 20, careful reader).

```sh
go run ./cmd/mc-qa -data longmemeval_s_cleaned.json -cache cache.db \
  -model gpt-6.1-sol -k 20 -out qa.jsonl   # add -reader careful for the last column
```

`-split dev` or `-split test` runs a fixed half of the questions, balanced
by type. Further reader changes are chosen from `dev` misses only and
measured on `test`.

`-dataset locomo` runs [LoCoMo](https://github.com/snap-research/locomo)
(`locomo10.json`, CC BY-NC 4.0, not redistributed here) through the same
pipeline as a held-out check: one memory per session, every question of a
conversation over that conversation's sessions, answerable questions
(categories 1-4) judged with
[Mem0's LoCoMo judge prompt](https://github.com/mem0ai/mem0/blob/aae5989e78a6188b3b047c104d960c9ad0927e75/evaluation/metrics/llm_judge.py)
and adversarial ones (category 5) as abstention. On a 400-question sample
(seed 20261029), top 10 sessions, `gpt-6.1-sol` as reader and judge:

| Reader | all | answerable (1-4) | adversarial (5) |
|---|---|---|---|
| official | 82.8 % | 90.2 % | 58.9 % |
| careful | 88.0 % | 88.9 % | 85.3 % |

Nothing was tuned on LoCoMo. The careful reader gains 25 adversarial
questions and loses none, at the cost of 5 answerable ones: the same trade
as on the LongMemEval `test` half. Per-question results are not published
because they quote the dataset.

### Private acceptance run (`mc-accept`)

`mc-accept -db copy.db -gold dir[,dir]` measures retrieval against private
gold sets. By default it uses the lab-index view: superseded and archived
memories compete, every project is searched, dense ranking. To measure what an
agent sees:

```sh
mc-accept -db copy.db -gold dir -include-old=false -project @target -hybrid
```

This searches only active memories, inside the project of each question's
answer, with the default hybrid ranking. `-project NAME` fixes one project.

Gold format: `queries.tsv` (id, query, lang[, split]), optional `relevant.tsv`
(id TAB accepted keys) and optional `outdated.tsv` (id TAB keys of outdated
memories that contradict the answer). A key is an Engram id from the import
map, or `mc:<id>` for a memorycard memory. Outdated memories are never
accepted; the run reports how often the current answer ranks above them.

`-digest p1,p2` reports, per project, the share of `memorycard context` lines
that are session summaries, further parts of a document already listed, or
titles cut with "...", and the share that are learnings. It needs neither a
gold set nor the embedder.

## Development

```sh
go test ./...
go run ./cmd/mc-accept -db memory.db -gold <dir> -k 5   # acceptance runner
```

Design notes and the task log live in [`docs/playbook/works/`](docs/playbook/works/).

## Contributing

Pull requests are welcome. [CONTRIBUTING.md](CONTRIBUTING.md) explains how to
build, run the checks CI runs, write commits and scope a pull request. Bugs
and ideas go through the
[issue forms](https://github.com/labdrian-ai/memorycard/issues/new/choose).
Everyone follows the [Code of Conduct](CODE_OF_CONDUCT.md). Report security
problems privately, as [SECURITY.md](SECURITY.md) explains.

## License

MIT. See [LICENSE](LICENSE). memorycard is an independent implementation; it
shares no code with other memory tools.
