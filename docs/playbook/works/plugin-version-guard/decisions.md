# Decisions of plugin-version-guard

| ID | Date | Decision | Who decided | Their words |
|----|------|----------|-------------|-------------|
| plugin-version-guard-1 | 2026-12-13 | The check that `plugin.json`'s version equals the release tag is a test in `internal/plugintest`, skipped when no tag is given, that the `go test ./...` already run by `release.yml` executes on a tag push; the owner runs it before tagging with `RELEASE_TAG`. Chosen over a shell step in `release.yml`. | owner | "Test en plugintest (Recomendado)" |
| plugin-version-guard-2 | 2026-12-13 | The spec is accepted as written in `spec.md`: the test of behaviours 1 to 3, run by the release and before tagging, and unit U1. | owner | "Acepto (Recomendado)" |
