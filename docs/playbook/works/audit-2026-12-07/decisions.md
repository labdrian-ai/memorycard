# Decisions: audit-2026-12-07

Answers to the proposals of `/playbook:audit-learning`, run over the ten works that had a spec.

| ID | Date | Decision | Who decided | Their words |
|---|---|---|---|---|
| audit-2026-12-07-1 | 2026-12-07 | The retrieval check in `technology.md` names the gold sets, their directory, the flags and the comparison of the base build with the branch. | owner | "Sí, escribirla (Recomendado)" |
| audit-2026-12-07-2 | 2026-12-07 | A change that must leave an existing command as it was is checked against the base build: same stdout, stderr and exit code. | owner | "Sí, agregarla (Recomendado)" |
| audit-2026-12-07-3 | 2026-12-07 | `.claude/rules/cli.md`: a new or changed verb or flag updates the usage text and the README in the same commit. | owner | "Sí, crear la regla (Recomendado)" |
| audit-2026-12-07-4 | 2026-12-07 | `technology.md` says that tagging does not install, and lists the steps that install a release. | owner | "Sí, escribirlo (Recomendado)" |
| audit-2026-12-07-5 | 2026-12-07 | `.claude/rules/vectors.md`: a vector never describes text its memory no longer holds. | owner | "Sí, agregarla (Recomendado)" |
| audit-2026-12-07-6 | 2026-12-07 | `.claude/rules/go.md`: an unchecked deferred `Close()` is the repository's convention, not a finding. | owner | "Sí, crear la regla (Recomendado)" |
| audit-2026-12-07-7 | 2026-12-07 | The test of a change in behaviour is written first and seen failing before the code. | owner | "Sí, agregarla (Recomendado)" |
| audit-2026-12-07-8 | 2026-12-07 | Replaces resolve-import-key-1. No standing merge approval in memorycard: the owner approves every push and merge, and no delegation line is written. | owner | "Preguntar siempre (Recomendado)" |
