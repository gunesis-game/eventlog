# Development commands

## Go toolchain

- Module: `github.com/gunesis-game/eventlog`.
- The `go.mod` language directive is `go 1.27`, and its toolchain directive is `go1.27.4`. The project policy is to use the latest stable released Go version, not retain older compatibility floors.
- One external module dependency is declared: `github.com/santhosh-tekuri/jsonschema/v6` (with its indirect dependencies) for embedded JSON Schema validation, an approved exception to the standard-library-only constraint (D-046).

## Commands

| Command | Purpose |
|---|---|
| `go test -count=1 ./...` | Full test suite: unit, integration, recovery, emulator-backed web-storage client tests, and subprocess process-termination tests |
| `go test -count=1 ./internal/<package>/...` | Fast feedback for one internal package; see [testing-strategy.md](testing-strategy.md#suite-locations) for which packages a change affects |
| `bash scripts/go-test-verbose.sh <label> [-race]` | The full suite in verbose mode, as CI runs it; reports passed, failed, and skipped counts with the names of skipped and failed tests as a GitHub Actions notice |
| `go test -race -count=1 ./...` | Full suite under the race detector (requires cgo; CI runs it on Linux) |
| `go test -run TestPublicAPIIsApproved -update-public-api .` | After an approved public API change only: rewrites `testdata/public-api.golden` from the current exported surface, so the change shows in the diff |
| `go run ./scripts/packagegraph` | Package graph: verifies the pinned call graph tool on its probe program, then fails if `docs/project/package-graph.md` or the package layer diagram differs from the code ([testing-strategy.md](testing-strategy.md#package-graph-check)); `-write` rewrites the report first. Downloads the tool into the module cache on first use. CI checks on Linux |
| `go vet ./...` | Static analysis |
| `go build ./...` | Build all packages |
| `gofmt -l .` | List files needing formatting; must print nothing (CI checks on Linux). On a Windows checkout with `core.autocrlf=true` it lists every file because of CRLF line endings; check committed content instead, for example `git ls-files '*.go' \| while read f; do git cat-file -p HEAD:$f \| gofmt -l \| sed "s#<standard input>#$f#"; done` |
| `go run ./scripts/checkcomments` | Comment rule: fails on any comment in a Go file or script that is not a reference to markdown documentation, a `//go:` directive, or a test or benchmark ID line ([coding standard](../standards/coding.md#comments)). CI checks on Linux |
| `bash scripts/check-test-ids.sh` | Test traceability: fails if a test names no acceptance ID and is not on the [backlog](test-traceability-backlog.md), if the backlog lists a test that no longer needs to be there, or if a scenario's Tests column in acceptance.md differs from the tests that name it; `--list` prints every non-compliant test, `--pairs` every scenario and test pair ([testing-strategy.md](testing-strategy.md#test-traceability)). CI checks on Linux |
| `go test -run '^$' -bench . -benchtime=3x ./...` | Run the benchmark smoke set ([benchmarks.md](benchmarks.md#smoke-suite)); not run in CI |

## CI

| Workflow | Trigger | What it runs |
|---|---|---|
| [Go verification](../../.github/workflows/go.yml) | Push to `main` (the only branch; see [Main only](../standards/git-workflow.md#main-only)), excluding pushes that modify only Markdown files anywhere in the repository; manual dispatch | Linux and Windows jobs with Go `1.27.4`: gofmt (Linux), test traceability through `scripts/check-test-ids.sh` (Linux), the comment rule through `scripts/checkcomments` (Linux), the package graph through `scripts/packagegraph` (Linux), tests through `scripts/go-test-verbose.sh`, race tests (Linux), build, vet. A separate job applies [workflow-run retention](../standards/git-workflow.md#workflow-run-retention-and-scheduling) |
| [Workflow history cleanup](../../.github/workflows/cleanup-workflow-history.yml) | Manual dispatch only | Applies retention to its own history and, when both inputs are given, to the named workflow. The run ID input stands in for the current run if it is not in the fetched list; it is not a request to delete that run |

There is no benchmark workflow, no scheduled workflow, and no `workflow_run` trigger. Each test step's counts and skipped tests appear as a notice on the run's summary page and as check-run annotations, readable without the job log. Do not claim CI results until the run for the exact commit SHA has been inspected.

## Observed results

Statuses follow [Evidence integrity](../standards/git-workflow.md#evidence-integrity). No later commit, including the current `main`, has recorded results.

**Local only (windows/amd64, Go 1.27.4), working tree before the HTTP/2 transport commit (D-055) with batched Reader reads, 2026-11-27.** No commit SHA was recorded:

- `go test -count=2 -cpu 1,4 ./...`, `go test -count=1 ./...`, `go test -race -count=1 ./...`, `go vet ./...`, `gofmt -l .`, and the benchmark smoke set passed in every package.
- `GOOS=linux go vet ./...` and Linux test-binary builds of every package passed (cross-compiled; not executed on Linux locally).
- `go doc -all .` output is unchanged, so the public API is unchanged.

**CI verified at `9996f247817772d6e2fedcfe14f04e46857df647`** (the Google services emulator): Go verification run 46081913499 passed on `ubuntu-latest` (gofmt; tests: passed 202, failed 0, skipped 0; race tests: passed 202, failed 0, skipped 0; build, vet) and `windows-latest` (tests: passed 202, failed 0, skipped 0; build, vet; gofmt and race skipped by design), with no warning annotations.

Update this document when commands, prerequisites, suite locations, or CI triggers change. Do not claim tests or checks that were not actually run.
