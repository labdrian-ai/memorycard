# Decisions: episodic-capture

| ID | Date | Decision | Who decided | Their words |
|----|------|----------|-------------|-------------|
| episodic-capture-1 | 2026-11-06 | Do more research and audit before implementing, and if the proposal holds up, implement it with strict TDD in an ultracode workflow. (spec L1) | owner | "quiero que antes de implentar hagas mas investigacion y auditoria y si encuentras que lo mejor es lo que propones ahora TDD estricto en ultracode para la implementacion" |
| episodic-capture-2 | 2026-11-06 | The first block is retrieval by date followed by a store-side ingest command; hook wiring, the SessionEnd tail card, Codex and the backfill of historical summaries come later, each on owner approval. (spec L2, L3) | owner | "si porfa" |
| episodic-capture-3 | 2026-11-06 | One memory per session, updated on each compaction: a second ingest of the same session updates the same id and the active count stays 1. (spec L2, S4) | owner | "si porfa" |
| episodic-capture-4 | 2026-11-06 | Besides sections 1, 4, 5, 7 and 8 of the compact summary, the body keeps a trimmed list of the user's requests (each item cut to 160 characters, list capped at 1500 bytes). (spec L2, S6) | owner | "si porfa" |
| episodic-capture-5 | 2026-11-06 | Secret redaction applies only on the new ingest command; the other save paths stay unchanged. (spec L2, S8) | owner | "si porfa" |
