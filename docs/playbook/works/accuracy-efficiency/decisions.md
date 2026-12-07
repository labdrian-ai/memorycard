# Decisions: accuracy-efficiency

| ID | Date | Decision | Who decided | Their words |
|---|---|---|---|---|
| accuracy-efficiency-1 | 2026-11-04 | Apply all ten fixes of the 2026-11-04 audit, in parallel (spec L1). | owner | "en ultracode todos los arreglos en paralelo" |
| accuracy-efficiency-2 | 2026-11-05 | Drop the recency tie-break from S3 instead of shipping it with its measured gold loss (it lowered every gold set); S3 no longer asks for it, and the benchmark gate decides ranking rules (spec L7, L4). | owner | "sacalo del spec" |
| accuracy-efficiency-3 | 2026-11-05 | Fix now the two carried findings of the chunk backfill (an edit landing during an embed call keeps its own vectors; a body containing a NUL is still picked for backfill) while the live `memorycard embed` runs, instead of leaving them carried (spec L9, L8). | owner | "vamos con la 2" |
| accuracy-efficiency-4 | 2026-11-05 | Relabel gold2's 8 session-summary questions strictly: accept the covering non-summary memory (#125, mc:210) beside the summary only for the two questions it fully covers, and leave the other six as misses so gold2 keeps measuring what S3's default exclusion of summaries hides (spec L10). | owner | "vamos asi" |
| accuracy-efficiency-5 | 2026-11-05 | Deliver the whole branch as one PR holding every commit (33 commits), because each commit was already reviewed on its own (spec L11). | owner | "1 sola" |
