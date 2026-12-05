# Lessons

Rules that merged work broke and no check catches. What a guard test
enforces is not repeated here; the history behind each rule is in git.

## Reading the report

- Build fixtures from the reporter's literal bytes, truncated and empty
  bodies included; collect several real failing turns for a parser.
- When a vendor refuses owl but serves its own client on the same account,
  diff every header against the official client before adding retries.
- Before resting an account, decide whether the refusal is about the
  account, the model or the request; check the same request on a second account.
- Fix what an error is about, not only its wording: ask why the request failed.

## Fixing the class

- A restriction covers every route that reaches what it guards; a second
  model a request can name goes through the same key check as the first.
- Scope a privacy or security exemption by where the value sits in the
  protocol, never by a key's name; test it with the secret most like what it
  lets through.
- When one access list must sit inside another, prove containment for each
  pair of entry kinds; when it can't be shown, refuse.
- A security gap a doc names is an open bug: file it in the same commit.
- An origin exemption judges every Origin a browser can send (`null`, each
  scheme, each engine's resolution of the name, a missing one).
- A file another process rewrites is read as possibly half-written: write
  through temp-and-rename, keep the last good read when a parse fails.
- A pinned hash or download source is checked against the vendor and trusted
  only as far as who can write it.
- Text owl adds to a prompt that goes to a vendor names neither owl nor the
  vendor's limits.
- A new reader of shared state takes the lock its writers hold; run the
  package under -race with a delay injected into the writer.
- A bit or enum value has one owner; after a rebase, grep the values both
  sides claim.
- A cache entry is reused only when every field read back from it matches
  what its key rounded away.
- A command never takes a flag, or a value it doesn't know, as data to write.
- A sibling the change names and leaves alone gets an issue in the same commit.
- A fix that holds only for new data says what happens to existing data.

## The user's own files

- Before deleting or overwriting a live credential, find every record that
  could match the same key.
- A writable copy handed to users is tested with "user edits it, then sync".
- A filter the user set says what it hides; a name it holds that is gone
  never blocks saving it.
- A vendor's list of what is deployed is a lower bound: check it against
  something deployed today.

## Verification

- A fixed date in a test holds every clock the code reads; run it with
  TZ=UTC and a far zone.
- A test never swaps `time.Local`; the code takes its zone from a variable.
- Work on a path every request or poll takes is costed at that rate and at
  its largest input.
- A stream compared byte for byte allows what the protocol allows (SSE comments).
- A test that bounds a count of work runs at `-cpu 1` too; one that bounds
  allocations checks `raceOn` and runs once under -race.
- A quiet `go test ./...` log is not a hang until a package's own time says so.
- Keep a suite's log whole (`tee`) until its reds are named.
- A red only CI's OS shows is probed on CI's runners with the suspect
  switched on and off; Windows CI only compiles tests.
- A test waits for the state it checks, not an earlier step of the same start.
- Paths that differ by OS are tested with each OS's value; two paths are
  compared with links followed on both sides.
- Reproduce on CI's Go version.
- What a started process's reader goes by is set before the process starts.
- A helper that gives a test a new HOME stops what an earlier test started
  under the old one; bisect a red seen only in a full run.
- A test that breaks a shared file puts its bytes back and checks the write.
- A value put in a request's context lives as long as anything holding it.
- An allocation bar is relative to the same call at the small size.

## Merging and releasing

- A change no user can undo gets a real run per vendor before its tag.
- Never merge a PR whose own new test fails or with problems a review listed.
- An issue that names two problems is closed when both are fixed; keep it
  open until the reporter's case works.
- A size budget is met by moving code out, not raised to fit.
- A community PR that changes how a page looks needs an issue or the owner.
- A commit's `--stat` names only the files its goal touches; anything else
  is a stale tree.
- State added for one provider or feature is keyed by it, not process-wide.
