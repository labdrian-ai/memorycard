# Learned in topic-index

What the builders of each unit reported, for the close of the work to sort.

- U1a: a whole upper-case word such as `README` has the kind `upperword`, so a title and a body can disagree on the kind of the same lower-cased name. `names.Of` keeps the title's kind.
- U1a: `names.In` is a port of the script that measured the spec, and `internal/names/testdata/shapes.json` holds that script's output on synthetic texts. A change of a rule changes the numbers of the spec: measure it on a store copy before editing the fixture.
- U1a: `names.KeyName("a//b")` gives `a/`: the first two segments are taken as they are. The spec does not say what an empty segment gives.
- U1b: `Service.Save` accepts the type `session_summary`, and a test sets `status` with a plain SQL `update`, so a fixture of the memory package needs no helper of its own.
- U1b: `Save` updates the memory that has the same topic key, so a fixture with two memories of one topic-key name gives them different third segments (`area/one/a`, `area/one/b`).
- U1b: counting the shared names of each memory's neighbours in a map took 27 s on 24,000 dense synthetic memories; arrays indexed by the project's memories, reset through a list of those touched, took 7.7 s.
- U1b: a store copy made with the build of `feat/embed-providers` has schema 6, which this branch refuses to open. To measure one, set `pragma user_version = 5` on a copy of the copy: `names` reads only the table `memories`.
