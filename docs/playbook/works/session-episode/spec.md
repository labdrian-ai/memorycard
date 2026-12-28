# session-episode

Status: Accepted on 2026-12-16 ([session-episode-4](decisions.md)). Branch: `feat/session-episode`. U1 to U4 are done.

Learned: 2026-12-16

Delivery: one branch and one pull request per work.

## What and why

A Claude Code session leaves a summary in memorycard only when it compacts. The owner ends most sessions with `/clear` before that, so the next session finds nothing about them unless an agent saved something by hand.

The change: when a session ends, memorycard reads its transcript and saves one memory for it, the episode, with no model call.

## Decided

- A Claude Code `SessionEnd` hook saves the episode, with no model call. ([session-episode-1](decisions.md))
- The episode holds the text with which the agent ended each turn, capped, plus the session title and the recap Claude Code wrote when the transcript has them. ([session-episode-2](decisions.md))
- The sessions that already ended get theirs too, as the last unit, tried first on a copy of the store. ([session-episode-3](decisions.md))
- An episode lost to a write lock that another process holds on the store when the session ends is not retried: `session backfill` makes it while the transcript is on disk. The hook waits for the lock up to `busy_timeout` (5 s) and Claude Code kills it at 1.5 s; reproduced on 2026-12-16 with the lock held 8 s. ([session-episode-5](decisions.md))

- The episodes of past sessions are held for a hosted embedding provider, also when it is already configured: `embed --send-stored` sends them. ([session-episode-6](decisions.md))

## Proposed

Accepting the spec accepts these; the owner was not asked about each.

- **An episode is a session summary**: type `session_summary`, topic `session/<id>`. So it is one memory per session ([episodic-capture-3](../episodic-capture/decisions.md)), it ranks as summaries rank today, and secrets are redacted as in `session ingest` ([episodic-capture-5](../episodic-capture/decisions.md)).
- **Which sessions get one**: interactive ones (`entrypoint` `cli`) with 10 or more tool calls. Headless runs and shorter sessions get none.
- **The body** is the date line summaries have today, the recap, then the turn ends, oldest first. Over 8 KB, the oldest turn ends are dropped. API errors and subagent messages are left out.
- **The title** is `Session <date> · <project> · <what>`, where `<what>` is Claude Code's session title, else the first line of the recap, else the first line of the longest turn end.
- **A session that compacted** keeps its compaction summary and gets the turn ends since its last compaction after it.
- **The hook does not embed**, because it has 1.5 seconds. The `embed` that already runs at session start gives the episode its vector.
- **A past session's episode is dated the day of the session**, so a search by date finds it and the digest does not show it as recent.
- **If search gets worse, the load waits.** When a gold set loses a hit with the past episodes in the copy, the owner sees the numbers before anything is loaded into their store.

## Out of scope

- Any model call, including a mod that has a fork of the session write the summary.
- Codex, OpenCode and Pi: automatic capture is Claude Code only for now ([claude-code-plugin-9](../claude-code-plugin/decisions.md)).
- Changing search ranking or `SummaryWeight`.
- Changing Claude Code's transcript retention.
- Releasing and installing.

## Technology and skills

Same stack, no new dependency, no new skill.

A `SessionEnd` hook receives `session_id`, `transcript_path`, `cwd` and `reason` (`clear`, `resume`, `logout`, `prompt_input_exit`, `other`), and has 1.5 seconds by default; the `timeout` of a plugin's hook does not raise that budget. Checked on 2026-12-16 in https://code.claude.com/docs/en/hooks#sessionend. Run on 2026-12-16 with Claude Code 2.1.348: a hook that takes longer is killed.

## Measured

On 2026-12-16, over the Claude Code transcripts on the owner's machine and a `.backup` copy of the store. "Without a summary" means no `session/<id>` memory.

Of the transcripts modified in the last 14 days:

- 131 interactive sessions with 10 or more tool calls are without a summary; 31 have one. 8 more without a summary have fewer than 10 tool calls. 53 sessions are headless (`sdk-cli`), 9 of them with 10 or more tool calls.
- Of the 131, the first prompt is under 40 characters in 121, most often `seguí` or a variant: it does not say what the session was about.
- The last assistant text is the handoff to the next session (it names `/clear`) in 85%.
- The turn ends: 3 per session at p50 and 9 at p90; all of them together are 1717 bytes at p50 and 7086 at p90, so a cap of 8 KB keeps them whole in over 9 sessions of 10.
- Claude Code wrote a recap (`system` record, subtype `away_summary`) in 64, 214 bytes at p50, and a session title (`ai-title` or `custom-title` record) in 60.
- An API error, such as a usage limit, is written as an assistant message and can be the last one.

Of all the transcripts still on disk: 308 interactive sessions with 10 or more tool calls are without a summary, the oldest from 2026-08-11. `cleanupPeriodDays` is 365 in `~/.claude` and unset in the `playbook` instance, where Claude Code deletes a transcript after 30 days (the default, checked in https://code.claude.com/docs/en/claude-directory); its oldest one is from 2026-11-20.

### U3, on 2026-12-17

`session backfill` over the three Claude Code config directories on the owner's machine (587 transcripts), on a `.backup` copy of the store: 297 episodes in 6 s, the same as its dry run, and a second run created none. Of the other 290 sessions, 60 already had a memory, 101 are headless, 106 have fewer than 10 tool calls, 1 said nothing and 22 had written in the last 24 hours. `embed` took 25 minutes for the 297, with `bge-m3` on the CPU.

- 24 hours is how long a transcript is taken to be of a session still open: of the 369 interactive sessions with 10 or more tool calls, 44% went on after an hour of silence, 29% after six hours, 8% after a day and 1% after three days.
- 5 episodes are of sessions whose directories are all gone, worktrees under `~/labdrian-sdd-overlay-worktrees/`. They are filed under the worktrees' names (4 projects) unless a `.memorycard` file in that directory names the project before the run.
- 217 of the 297 come from the `playbook` instance, where Claude Code deletes a transcript after 30 days.

`mc-accept` (`-include-old=false -project @target -hybrid`), in percent, the copy without the episodes against the same copy with them embedded:

| Set | Questions | hit@1 | hit@3 | hit@5 | hit@10 | MRR |
|---|---|---|---|---|---|---|
| `gold` | 60 | 63 → 63 | 78 → 78 | 82 → 82 | 88 → 88 | 0.71 → 0.71 |
| `gold2` | 40 | 63 → 63 | 70 → 73 | 80 → 80 | 85 → 85 | 0.68 → 0.68 |
| `gold3` | 90 | 78 → 78 | 90 → 90 | 91 → 91 | 91 → 92 | 0.84 → 0.84 |
| `gold5` | 40 | 75 → 75 | 83 → 83 | 83 → 83 | 90 → 90 | 0.80 → 0.80 |

Question by question (`-misses`), none of the 230 ranks lower and 3 rank higher.

## Units

Each fits one short session. U2 and U3 need U1; U4 needs U3.

| Unit | What | Check | Status |
|---|---|---|---|
| U1 | `memorycard session ingest --from claude-session-end` reads a `SessionEnd` event and saves the episode. | Tests written first and seen failing, on fixtures shaped like real transcripts: turn ends in order and capped; the title with and without Claude Code's; the recap; an API error left out; a session that compacted; a headless and a short session save nothing; a second run updates the same id; an unreadable transcript exits 0. `--from claude-postcompact` answers as the base build. On a store copy, the largest transcript on disk is ingested in under 1 s. | Done on 2026-12-16. The largest (179 MB) took 0.14 to 0.16 s, on a copy flushed to disk first. Over the 226 transcripts of the last 14 days it made 163 episodes, and a second run changed nothing. |
| U2 | The plugin runs it on `SessionEnd`. | Live, with the plugin from the checkout and a scratch `MEMORYCARD_DB` ([audit-2026-12-10-2](../audit-2026-12-10/decisions.md)): a session with work closed by `/clear` leaves one episode, one closed by exiting leaves another, and both have a vector after the next session start. | Done on 2026-12-16. The hook took 17 ms on `/clear` and 35 ms on `/exit`. A session that compacted kept its summary and got the later turn end after it. |
| U3 | `memorycard session backfill` makes the episodes of the transcripts on disk, with a dry run that counts them per project. | Tests: an episode is dated the session's day; a session that has a summary is untouched; a second run creates nothing. `mc-accept` on `gold`, `gold2`, `gold3` and `gold5`, on a `.backup` copy with the past episodes loaded and embedded against the same copy without them; the numbers are written in this spec. | Done on 2026-12-17. No gold question ranks lower with the past episodes (see Measured). |
| U4 | The past sessions are loaded into the owner's store. | On the owner's go, after a `.backup` of the store: the count created equals the dry run's, and a search by date on an old session's day returns its episode. | Done on 2026-12-17 ([session-episode-7](decisions.md)). 297 created, as the dry run said, and a second dry run found none left; a search on 2026-10-25 returns that day's episode. The store before the load: `~/memorycard-lab/backups/memory-before-session-backfill-2026-12-17.db`. |

## Missing episodes since 0.8.0

Cause, found on 2026-12-18 UTC: a running Claude Code process keeps the plugin hooks it loaded when it started, and `/clear` does not load them again. The owner's process started at 21:47:44 UTC on 2026-12-17; the checkout, from which the plugin's hooks run, got the `SessionEnd` hook at 21:48:43, and the plugin moved to 0.8.0 at 21:53:14. Every session that process opened with `/clear` therefore ended without the hook. Hooks in settings files do load again, so a diagnostic hook there ran and the plugin's did not. Neither the hook nor the ingest has a fault, and no code changes.

Reproduced with Claude Code 2.1.352: a `SessionEnd` hook added to a plugin under a running process did not run on the next two `/clear`, and ran on the one after `/reload-plugins`. In a process started after the install, the plugin's hook ran on `/clear` and on `/exit`.

A process open since before the install needs `/reload-plugins` or a restart; after that, a session with 10 or more tool calls that ends leaves its `session/<id>` memory, as seen on 2026-12-28 (see Left). The backfill made the episodes of the sessions that ended without the hook (see Left).

## Done when

- `go vet ./...`, `go test ./...` and `CGO_ENABLED=0 go build ./cmd/memorycard` pass.
- The `reviewer` agent has read the change: it touches stored data and a hook.
- `README.md` and `memorycard help` describe the hook and the new commands.

## Left

- Seen on 2026-12-28, on Adrian Labrador's machine with `v0.11.0`: three sessions of that day with 64, 89 and 146 tool calls and no compaction each have their `session/<id>` memory, created 10 to 11 seconds after the last entry of the transcript.
- On Adrian Labrador's machine the second backfill ran on 2026-12-21 and created 19 episodes; it leaves out sessions written in the 24 hours before it, and a later run picks them up.
- On Andres Frei's machine the backfill ran on 2026-12-21 with `v0.9.0`, over `~/.claude`, the only config directory there: 157 episodes created, as its dry run said, and a second dry run found none left. It left out 6 sessions written in the 24 hours before it; a later run picks them up. The episodes were held for the hosted provider ([session-episode-6](decisions.md)) until Andres Frei had them sent that day with `memorycard embed --send-stored`, which embedded all 2146 held memories of the store; none is held now. The store before the run: `~/.memorycard/backup-2026-12-21-before-0.9.0/memory.db`.
