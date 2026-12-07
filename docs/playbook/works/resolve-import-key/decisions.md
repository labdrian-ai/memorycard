# Decisions: resolve-import-key

| ID | Date | Decision | Who decided | Their words |
|---|---|---|---|---|
| resolve-import-key-1 | 2026-11-13 | Replaced by audit-2026-12-07-8. The owner's merge ok is standing and general, so this PR is merged by the overlay's coordinating agent without a per-PR approval, once CI is green and `labdrian review check` is clear (spec header, Delivery line; L5). | owner | "ya te dije que el.ok es general" |
| resolve-import-key-2 | 2026-11-16 | Translate legacy Engram ids to memorycard ids, so one observation is not counted twice, instead of accepting the double count; memorycard's `import_map` is the only authority, read through a new `memorycard resolve` verb and not through the SQLite file (spec S1, L1). | owner | "traducelos" |
