# Decisions of visible-on-save

| ID | Date | Decision | Who decided | Their words |
|----|------|----------|-------------|-------------|
| visible-on-save-1 | 2026-12-10 | `session ingest` embeds the first window of the summary before it returns, within the 10 s `capture` waits; `session ingest` and `capture` then embed pending memories while time remains; `embed` does the first window of every pending memory before any further chunk. Changes S9 of episodic-capture, where `session ingest` saves without embedding. Chosen over a background worker in the MCP server. | owner | "me parece que puede haber una solucion mas elegante explora antes de definri la solucion", then "asi lo definimos" |
| visible-on-save-2 | 2026-12-10 | The spec is accepted as written in `spec.md`: the three behaviours and units U1 to U3, with pending memories caught up only among the active ones, newest first. | owner | "si acepto" |
