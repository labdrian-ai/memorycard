# Contributing to memorycard

Thanks for your interest. Bug reports, fixes, documentation and small
features are welcome. This guide says how to build the project, run the same
checks as CI, and what a pull request needs to be merged.

By taking part you agree to follow the [Code of Conduct](CODE_OF_CONDUCT.md).
Security problems are never reported in public: see [SECURITY.md](SECURITY.md).

## Set up

You need Go at the version named in [`go.mod`](go.mod) (CI reads it from
there) and git. No C compiler is needed: memorycard uses a pure-Go SQLite.

```sh
git clone https://github.com/<your-user>/memorycard.git
cd memorycard
go build -o memorycard ./cmd/memorycard
./memorycard version   # prints "dev" for a local build
```

[ollama](https://ollama.com) with `bge-m3` is optional. Without it
memorycard falls back to keyword search, and the test suite never needs it.

To try the binary without touching your own memories, point it at a scratch
database and turn the embedder off:

```sh
export MEMORYCARD_DB=/tmp/memorycard-dev.db MEMORYCARD_EMBED=off
./memorycard save --title "Auth model" --body "Signed tokens, 15 min expiry"
./memorycard search "token expiry"   # lexical search: words must match
```

## Run the checks CI runs

CI ([`.github/workflows/ci.yml`](.github/workflows/ci.yml)) runs these on
every pull request, on Ubuntu. Run them before you push:

```sh
go vet ./...
go test ./...
CGO_ENABLED=0 go build ./cmd/memorycard
```

The last line proves the binary still builds without cgo; it leaves a
`memorycard` binary in the working directory, which you should not commit.

Also format your code. CI does not run it, but reviews ask for it:

```sh
gofmt -l .   # must print nothing
```

The ollama integration test is behind a build tag and only runs on request:

```sh
go test -tags integration ./internal/embed
```

The `test` check is required: a pull request cannot be merged until it
passes. For your first pull request from a fork, a maintainer has to approve
the CI run before it starts, so a waiting check is expected.

## Commits

Use [Conventional Commits](https://www.conventionalcommits.org/):
`type(scope): summary`, in English, imperative mood, lower case, no trailing
period. Examples from the history:

```text
feat(cli): add a read-only resolve verb for import keys
fix(memory): archive only a re-saved document's own leftover parts
docs(cli): rewrap the list usage text and doc comment
```

Common types are `feat`, `fix`, `refactor`, `test` and `docs`. The scope is
usually the package or area (`cli`, `memory`, `mcpserver`, `capture`,
`session`, `store`). Keep each commit to one logical change.

## Scope of a pull request

- One change per pull request: one fix, one feature, or one cleanup. Unrelated
  changes go in separate pull requests.
- Keep it small enough to review: about 400 changed lines is a guide, not a
  cap.
- For a new feature, a new dependency, or a change to the database schema, the
  MCP tools or the CLI's output, open an issue first and agree on the approach
  before writing code. memorycard keeps a small surface on purpose (six MCP
  tools, no services, no cgo), so not every good idea fits.
- A change in behaviour comes with tests that fail without it.
- If the change alters what a user sees (a command, a flag, an output, a
  default), update [README.md](README.md) in the same pull request.
- Do not commit databases, binaries, or files under `bench/results/` unless the
  change is about them.

## How pull requests are reviewed

1. `main` is protected: every change lands through a pull request, the `test`
   check must pass, and force pushes to `main` are refused.
2. A maintainer reads the change against its issue or description, the tests
   and the README. Review comments are answered with new commits on the same
   branch; please do not force-push during a review, so the conversation
   stays readable.
3. A maintainer merges. The branch is deleted after the merge.

Fill in the pull request template: what changed, why, how you tested it.

## Reporting bugs and asking for features

Use the [issue forms](https://github.com/labdrian-ai/memorycard/issues/new/choose).
For a bug, include the output of `memorycard version`, your OS, your MCP
client, and the smallest steps that reproduce it.

## License

memorycard is MIT-licensed ([LICENSE](LICENSE)). By contributing you agree that
your contribution is licensed under the same terms.
