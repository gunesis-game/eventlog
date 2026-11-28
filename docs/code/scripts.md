# Code notes: `scripts`

These notes hold what the scripts' comments used to say. Script files carry no other comments, only a reference to their section here ([coding standard](../standards/coding.md#comments)). Commands and CI use are owned by [commands.md](../project/commands.md).

## check-test-ids.sh

Checks that every Go test names the acceptance scenario it verifies, as the [Testing Standard](../standards/testing.md#traceability) requires and [testing-strategy.md](../project/testing-strategy.md#test-traceability) defines.

A test complies when the comment directly above its `func TestXxx(t *testing.T)` is one line holding only a comma-separated list of IDs, for example `// MD-07, R-02` or `// API-03/04/06, D-050`. The list must contain at least one acceptance ID that exists in [acceptance.md](../project/acceptance.md). `API-03/04/06` is shorthand for API-03, API-04 and API-06. Decision IDs (D-NNN) may appear in the list but do not satisfy it.

Tests that do not comply must be listed in [test-traceability-backlog.md](../project/test-traceability-backlog.md). The check fails when a non-compliant test is missing from the backlog, or when the backlog lists a test that now complies or no longer exists, so the backlog only shrinks.

Usage: `scripts/check-test-ids.sh` checks and exits 1 on failure; `scripts/check-test-ids.sh --list` prints every non-compliant test.

Steps:

- Acceptance IDs are the first column of the acceptance tables.
- For every test file, it prints `path TestName` for every test whose comment does not comply.
- Backlog rows have the form ``| `path` | `TestName` | classification |``.

## checkcomments

`go run ./scripts/checkcomments` enforces the [comment rule](../standards/coding.md#comments) on every Go file, as [testing-strategy.md](../project/testing-strategy.md#comment-check) describes. It parses each file with `go/parser`, so comments inside string literals are not mistaken for comments. A comment passes when it is:

- a `//go:` directive;
- a reference line `// docs/<path>.md` or `// docs/<path>.md#<anchor>`, whose document exists and, when an anchor is given, has a heading with that anchor (GitHub's heading slugs, with `-1`, `-2` suffixes for repeated headings);
- in a `_test.go` file, the one-line doc comment of a `Test`, `Benchmark`, `Fuzz`, or `Example` function holding only IDs that exist in acceptance.md, decisions.md, or benchmarks.md.

It also checks the full-line comments of the shell and Python scripts under `scripts/`: apart from the first line's `#!` interpreter line, each must be a reference line `# docs/<path>.md#<anchor>`. Python docstrings count as comments.

## go-test-verbose.sh

Runs `go test -v` with the given extra arguments over every package, keeps the full verbose output in the job log, and reports the passed, failed, and skipped test counts, with the name of every skipped and failed test, as a GitHub Actions notice. The notice appears on the run's summary page and in its check-run annotations, which are readable without opening the log. Exits with go test's status.

## cleanup-workflow-runs.py

Applies repository-wide Actions run cleanup and per-workflow success/failure retention ([workflow-run retention](../standards/git-workflow.md#workflow-run-retention-and-scheduling)).

### `runs_to_delete`

Keeps four eventual success/failure runs, reserving slots for active runs.

### `delete_repository_wide_runs`

Deletes every cancelled or skipped run repository-wide, across all workflows. It fetches every page before deleting: deleting during offset pagination can shift records between pages and cause older runs to be missed.
