# Skills and tools

What the agent uses for each job of building this repository.

| Job | Tool | Why |
|---|---|---|
| Check a change | `go vet ./...`, `go test ./...`, `CGO_ENABLED=0 go build ./cmd/memorycard` | The three CI steps; see [technology](technology.md). |
| Measure retrieval | `cmd/mc-accept` on a copy of the store, with the private gold sets | A retrieval change is judged on measurements, never on the live store. ([audit-2026-12-06-5](works/audit-2026-12-06/decisions.md)) |
| Run the public benchmarks | `cmd/mc-bench` (LongMemEval retrieval), `cmd/mc-qa` (end-to-end, LongMemEval and LoCoMo) | See [technology](technology.md). |
| Define, close and audit a change | The playbook skills `define`, `close`, `audit`; the specs live in `docs/playbook/works/` | The playbook owns them here; the overlay skills that still look in `odd/tasks/` do not apply. ([visible-on-save-3](works/visible-on-save/decisions.md)) |
| Review a risky change | The playbook agent `reviewer` | The overlay's review gate (`labdrian review check`, the `Risk:` trailer) no longer applies here. ([visible-on-save-3](works/visible-on-save/decisions.md)) |
| Remember what happened across sessions | memorycard, through its MCP tools and its hooks | The wiki holds the decisions in the owner's words, the product rules and the open work; memorycard holds episodic memory: session summaries, fixes and discoveries. ([audit-2026-12-06-6](works/audit-2026-12-06/decisions.md)) |

No project skill is chosen. Open.
