# How a change is run

- Before the first edit, write the check that makes the unit green as a
  command and its output (`go test ./internal/gateway -run '^TestX$'`
  exits 0; the diff touches only the files named). "No errors" is not
  evidence.
- One unit is one bounded job with its own context. Steps with nothing
  crossing between them run at the same time.
- Merging, ranking, deduplicating and diffing are code, not a model.
- A gate reads, in order: deterministic results, this run's trajectory, how
  often the area was rolled back, and the model's assessment last.
- A red unit goes back alone with its evidence; green units are not
  rewritten.
- A lesson an accepted result teaches becomes a test or a lint where the
  work is cut, not more text.
- A person approves what is hard to reverse (merges, releases, deletions,
  writes to real data), not intermediate output.
