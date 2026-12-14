# Learned in topic-index

What the builders of each unit reported, for the close of the work to sort.

- U1a: a whole upper-case word such as `README` has the kind `upperword`, so a title and a body can disagree on the kind of the same lower-cased name. `names.Of` keeps the title's kind.
- U1a: `names.In` is a port of the script that measured the spec, and `internal/names/testdata/shapes.json` holds that script's output on synthetic texts. A change of a rule changes the numbers of the spec: measure it on a store copy before editing the fixture.
- U1a: `names.KeyName("a//b")` gives `a/`: the first two segments are taken as they are. The spec does not say what an empty segment gives.
