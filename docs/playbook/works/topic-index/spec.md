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

## Open

- Who gives a memory its topic, and what happens without an embedder.
- From what similarity a memory enters a topic, and whether the topics found make sense to a person. Both are measured on a copy of the store.
- One topic for each memory, or one main topic and others.
- Where the index is shown.
