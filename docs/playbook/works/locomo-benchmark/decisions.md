# Decisions: locomo-benchmark

| ID | Date | Decision | Who decided | Their words |
|---|---|---|---|---|
| locomo-benchmark-1 | 2026-11-01 | Add LoCoMo as a second, independent held-out benchmark in addition to splitting the LongMemEval 500, and use it only to measure, never to tune prompts or rules (spec L1, S1). | owner | "Porque no hacer las 2" |
| locomo-benchmark-2 | 2026-11-01 | Run a 400-question sample (seed 20261029, k = 10, official reader then careful reader) instead of the full 1,986 questions (about 8 h per reader), with k = 10 because conversations hold 19 to 32 sessions (spec L3). | owner | "corre las 400" |
