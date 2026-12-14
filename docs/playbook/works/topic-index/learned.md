# Learned in topic-index

What the builders of each unit reported, for the close of the work to sort.

- U1a: a whole upper-case word such as `README` has the kind `upperword`, so a title and a body can disagree on the kind of the same lower-cased name. `names.Of` keeps the title's kind.
- U1a: `names.In` is a port of the script that measured the spec, and `internal/names/testdata/shapes.json` holds that script's output on synthetic texts. A change of a rule changes the numbers of the spec: measure it on a store copy before editing the fixture.
- U1a: `names.KeyName("a//b")` gives `a/`: the first two segments are taken as they are. The spec does not say what an empty segment gives.
- U1b: `Service.Save` accepts the type `session_summary`, and a test sets `status` with a plain SQL `update`, so a fixture of the memory package needs no helper of its own.
- U1b: `Save` updates the memory that has the same topic key, so a fixture with two memories of one topic-key name gives them different third segments (`area/one/a`, `area/one/b`).
- U1b: counting the shared names of each memory's neighbours in a map took 27 s on 24,000 dense synthetic memories; arrays indexed by the project's memories, reset through a list of those touched, took 7.7 s.
- U1b: a store copy made with the build of `feat/embed-providers` has schema 6, which this branch refuses to open. To measure one, set `pragma user_version = 5` on a copy of the copy: `names` reads only the table `memories`.
- U2: the lookup is one FTS5 query per name (`title : "<name>"` joined to `memories` on `fts.rowid`), each candidate confirmed with `names.In(title)`; a name has no quote character, but the phrase is escaped anyway.
- U2: `about`'s event `Query` holds every name of the text that some matching title held, counted before the 10-line cap, so it can name a memory that was cut.
- U2: `usage` summarises events per tool generically, so an `about` event shows as its own tool line; only the figures per memory (returned, opened) ignore it, because they filter on tools `search`, `context` and `get`.
- U2: in a shell chain, `gofmt` is not on PATH either: use the Go bin directory after the export, or a failed `gofmt &&` silently skips the rest of the chain.
- U3a: `Service.Groups(ctx, NamesInput) ([]ProjectGroups, error)` returns per project (ordered by name) `Groups` (`Members []int64` ascending, `Names []string`) and `NoName []int64`; `namesProject.add` is the one way both `Names` and `Groups` index a memory, and `decide()` does rules 2 to 5.
- U3a: backtick names of one letter or `n1` do not count as names in a fixture; use words such as `xenon`, `yodel`, `nuaa`.
- U3a: both store copies gave exactly the expected numbers; `names --project ""` on the 17877-memory copy took 4.3 s (2.2 s before), the pairs are collected once per project and checked for group joins through a map of linked pairs.
- U3b: `Save` merges a memory whose title and body equal an active one's, so a fixture of many fillers needs a different title for each, or the counts of a project come out small and the 3% limit of a name changes what links.
- U3b: six members of one topic-key name link only when they are at most 3% of the project (or 3 or fewer), so a test of a group with many members adds about 250 fillers with distinct titles.
- U3b: the first-window vector of a memory is its one row in `vectors` (further chunks are in `vector_chunks`), so `review` reads it by `memory_id` and `model` with no join.
- U3b: `render/review_test.go` was written after `render/review.go`, not before, so it did not fail first; the verb tests in `cli` and `memory` did.
