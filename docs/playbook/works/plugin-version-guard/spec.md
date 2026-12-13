# plugin-version-guard

Learned: 2026-12-13

Delivery: one branch and one pull request per work.

## What and why

The plugin's `plugin.json` version equals the binary's release tag and is raised in the release commit ([claude-code-plugin-4](../claude-code-plugin/decisions.md), [claude-code-plugin-5](../claude-code-plugin/decisions.md)). Nothing checks it. `TestManifests` compares only names, and CI cannot know the tag: the binary's version comes from the tag through goreleaser (`.goreleaser.yaml`), not from a file in the repository. A release whose commit forgot the bump ships a plugin that still says the old version, so installed users are not offered the update. It was found in the review of pull request #33; today the two match (`0.5.1`, tag `v0.5.1`).

The change: the release stops when `plugin.json` and the tag disagree, and the owner can run the same check before tagging. ([plugin-version-guard-1](decisions.md))

## Behaviour

1. A test in `internal/plugintest` takes the tag from `RELEASE_TAG`; when that is unset, from `GITHUB_REF_NAME` only if `GITHUB_REF_TYPE` is `tag`. With no tag it is skipped, and the skip message names `RELEASE_TAG`.
2. The expected version is the tag without one leading `v`, compared as an exact string with `version` in `plugin/.claude-plugin/plugin.json`: tag `v0.6.0-rc1` requires `0.6.0-rc1`.
3. A mismatch fails the test and prints both values. A missing or empty `version` fails it too.
4. It runs in the release with no workflow change: `release.yml` already runs `go test ./...` on a `v*` tag push, before goreleaser publishes anything. Before tagging, the owner runs `RELEASE_TAG=vX.Y.Z go test ./internal/plugintest`.

Unchanged: CI on pull requests and on `main` skips the test; `release.yml`, `.goreleaser.yaml` and the plugin's files.

Known cost: in the workflow the check fails after the tag is pushed, so correcting a mismatch there means deleting and pushing the tag again, which is the owner's call. The local command before tagging is how to avoid it.

## Out of scope

- A check on pull requests: the tag does not exist yet.
- Raising `plugin.json` automatically in the release commit.
- A version in `.claude-plugin/marketplace.json`: it has none.
- Guarding the binary's own version: goreleaser sets it from the tag.

## Technology and skills

Nothing new.

## Units

| Unit | What | Check | Status |
|---|---|---|---|
| U1 | Behaviours 1 to 3 as a test, and the local command in the `Versioning:` line of `technology.md` | Written first and seen failing. The comparison is a function with a table test: `v0.5.1` with `0.5.1` passes; with `0.5.0` fails and names both; with an empty version fails; `v0.6.0-rc1` with `0.6.0-rc1` passes; `0.5.1` without `v` passes. The test that reads the environment is skipped with no tag and with `GITHUB_REF_TYPE=branch`. | Pending |

## Done when

- `go vet ./...`, `go test ./...` and `CGO_ENABLED=0 go build ./cmd/memorycard` pass.
- `RELEASE_TAG=v0.5.1 go test ./internal/plugintest` passes and `RELEASE_TAG=v0.5.2` fails, on `main` as it is.
- The `reviewer` agent has read the change: it is a gate of the release.
