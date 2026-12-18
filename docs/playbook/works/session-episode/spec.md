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

On 2026-12-18 two interactive sessions of this project that started after the plugin moved to 0.8.0 (2026-12-17 21:53 UTC), `575307fb` (56 tool calls) and `22812ce9` (30, ended by `/clear`), left no `session/<id>` memory. The same event given by hand to `memorycard session ingest --from claude-session-end` saves the episode in under 30 ms on a copy of the store, and Claude Code documents that `SessionEnd` runs on `/clear` with `transcript_path`, within 1.5 s. The plugin's hook sends stderr to `/dev/null`, so the cause is not known.

A diagnostic `SessionEnd` hook in the untracked `.claude/settings.local.json` appends each event, its time and `command -v memorycard` to `~/.cache/memorycard-diag/session-end.log`, from the next session on. Next: after a session ends, read that log against the store. No line means `SessionEnd` does not run; a line with no episode means the plugin's hook fails. Then fix the cause and remove the diagnostic hook. The backfill of 2026-12-18 makes the episodes of these two sessions.

Found on 2026-12-18 01:20 UTC: `SessionEnd` runs. The log has the `/clear` of session `2cbce391` (`reason: clear`, `memorycard` on `PATH`), yet the store has no `session/2cbce391…` memory. Replaying that same event by hand saves the episode in 76 ms. Lock contention is ruled out: on a copy of the store, with `memorycard embed` sending 41 memories to OpenAI for 4.1 s, the replayed ingest took 90 ms and saved. The plugin's `SessionEnd` hook is in the installed cache (`~/.claude/plugins/cache/memorycard/memorycard/0.8.0/hooks/hooks.json`), and its `SessionStart` hook runs.

The diagnostic hook now runs `~/.cache/memorycard-diag/diag.sh`. It logs the event, the `session-end.sh` and `session ingest` processes alive at that moment, the same ingest with its stderr against `~/.cache/memorycard-diag/probe.db`, and the start and end times. Next: after a session ends, read the log against the store. A probe episode with no episode in the store, and no plugin process listed, means Claude Code does not run the plugin's `SessionEnd` hook. A probe that fails or runs out of time shows the hook environment's error.

Found on 2026-12-18 01:22 UTC: the `/clear` of session `8088502b` reached the diagnostic hook, whose probe saved the episode against `probe.db`, yet the store has no `session/8088502b…` memory and no plugin process was alive at that moment. Claude Code writes no debug log of hooks on this machine (`~/.claude/debug` is empty).

The installed plugin's `session-end.sh` (`~/.claude/plugins/cache/memorycard/memorycard/0.8.0/hooks/`, outside the repository) now appends its start, `CLAUDE_PLUGIN_ROOT`, `MEMORYCARD_DB`, the ingest's stderr and its exit to `~/.cache/memorycard-diag/plugin-hook.log`; the original is `~/.cache/memorycard-diag/session-end.sh.orig`. Next: after a session ends, read `plugin-hook.log`. No line means Claude Code does not run the plugin's `SessionEnd` hook (then look at how it loads plugin hooks on `SessionEnd`); a line with an error shows the cause. Then fix it, restore the cached script, and remove the diagnostic hook.

Found on 2026-12-18 01:25 UTC: the cached copy is not what runs. With the `memorycard` marketplace a directory source on this checkout, Claude Code runs the plugin's hooks from `plugin/` of the checkout (`CLAUDE_PLUGIN_ROOT=/home/afrei/sj/memorycard/plugin`, seen with `claude -p --debug=hooks`), so the edit to the cached `session-end.sh` never ran; it is restored. A headless session with the checkout's `plugin/hooks/session-end.sh` instrumented logged its start and an exit of 0, so the plugin's `SessionEnd` hook does run. `--debug=hooks` lists only async hooks for `SessionEnd`, not this synchronous one.

The checkout's `plugin/hooks/session-end.sh` now appends its start, `CLAUDE_PLUGIN_ROOT`, `MEMORYCARD_DB`, `PWD`, the ingest's output and its exit to `~/.cache/memorycard-diag/plugin-hook.log` (diagnostic commit, to revert). Next: after an interactive session ends with `/clear`, read `plugin-hook.log` against the store; the ingest's own output gives the cause. A start line with no end line means the ingest was killed at the 1.5 s budget, for instance blocked reading a stdin that Claude Code leaves open on `/clear` (reported as issue 79508, seen only on a third-party mirror, unverified). Then fix it, revert the diagnostic commit, and remove the diagnostic hook in `.claude/settings.local.json`.

## Done when

- `go vet ./...`, `go test ./...` and `CGO_ENABLED=0 go build ./cmd/memorycard` pass.
- The `reviewer` agent has read the change: it touches stored data and a hook.
- `README.md` and `memorycard help` describe the hook and the new commands.
