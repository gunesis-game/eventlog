# Code notes: `scripts`

These notes hold what the scripts' comments used to say. Script files carry no other comments, only a reference to their section here ([coding standard](../standards/coding.md#comments)). Commands and CI use are owned by [commands.md](../project/commands.md).

## check-test-ids.sh

Checks that every Go test names the acceptance scenario it verifies, as the [Testing Standard](../standards/testing.md#traceability) requires and [testing-strategy.md](../project/testing-strategy.md#test-traceability) defines.

A test complies when the comment directly above its `func TestXxx(t *testing.T)`, or an `Example` function's `func ExampleXxx()`, is one line holding only a comma-separated list of IDs, for example `// MD-07, R-02` or `// API-03/04/06, D-050`. The list must contain at least one acceptance ID that exists in [acceptance.md](../project/acceptance.md). `API-03/04/06` is shorthand for API-03, API-04 and API-06. Decision IDs (D-NNN) may appear in the list but do not satisfy it.

Tests that do not comply must be listed in [test-traceability-backlog.md](../project/test-traceability-backlog.md). The check fails when a non-compliant test is missing from the backlog, or when the backlog lists a test that now complies or no longer exists, so the backlog only shrinks.

It also checks the other direction: every acceptance table has a fourth column, Tests, and for each scenario the backticked test names there must be exactly the tests whose ID line names that scenario. It reports scenarios without four columns, tests that name a scenario whose column does not list them, and listed tests that do not name the scenario or do not exist.

Usage: `scripts/check-test-ids.sh` checks and exits 1 on failure; `--list` prints every non-compliant test; `--pairs` prints every `scenario test` pair taken from the ID lines, expanding the `/` shorthand.

Steps:

- Acceptance IDs are the first column of the acceptance tables.
- For every test file, tracked or new, it records `path TestName` for every test whose comment does not comply, and a `scenario TestName` pair for every acceptance ID a complying test names, expanding the `/` shorthand.
- Backlog rows have the form `| `path` | `TestName` | classification |`.
- Tests columns are the fourth cell of each scenario row; the names are the backticked words in it, and `—` stands for none.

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

## packagegraph

`go run ./scripts/packagegraph` generates the [package dependency diagram](../project/diagrams/package-layers.svg), the only generated package-graph artefact, as [testing-strategy.md](../project/testing-strategy.md#package-graph-check) describes. It includes every module package discovered by `go list` for Linux or Windows, even when a package has no dependency edges. Each run:

1. installs the pinned call graph tool in a temporary directory;
2. for Linux and for Windows: lists the module's packages with `go list` (imports, files, embedded files),
3. runs the call graph tool, `golang.org/x/tools/cmd/callgraph` with the VTA algorithm, over every package (`callgraph.go`),
4. and finds, with Go's type checker, every call through an interface or of a function value (`sites.go`);
5. combines the discovered package nodes and computed dependencies (`graph.go)); and
6. renders the SVG with explicit `data-package`, `data-edge`, and `data-kinds` metadata (`diagram.go`).

It needs the network the first time, to download the pinned tool into the Go module cache; the tool is not a dependency of the module (D-086).

Why two sources: VTA follows values through the program to the functions an interface call or a function-value call can reach, but when the value comes from outside the analyzed code (the application, or tests) it reports nothing for that call, silently. The type checker sees every such call site, so a site VTA gives no target is reported as calling code supplied from outside the module.

What is left out, and why:

- Calls of a package's generated initializer (`init`): Go generates one per import; they mirror imports, and no code calls them.
- Calls within one package.
- Calls through interfaces the standard library declares, such as `error`, `io.Writer`, and `http.ResponseWriter`: VTA cannot follow values precisely through the standard library, so it places every error type of the program behind each `err.Error()`. Those whose target VTA places in another package of this module are emitted as review warnings, without `error.Error`; they are not drawn.
- Disk, program, and network access are recognized by the standard-library function called directly, from lists in `graph.go`. Calls into `os`, `syscall`, `os/exec`, and `io/fs` that are on none of the lists are emitted as unclassified review warnings, so a new kind of disk access cannot pass unnoticed: each is reviewed and added to a list.

## callgraph.go

### `callgraphTool`, `analyzedSystems`, `hostEnvironment`, `installTool`

The pinned tool. Its version is at least two weeks old when chosen; a new version is taken only together with a run that passes the probe verification.

### `runCallgraph`

Runs the tool with the VTA algorithm in a directory, for one system, and parses one call per line: caller, kind of call, file, line, column, callee. The position is the call's opening parenthesis, the same position the type checker gives.

### `withoutTypeArguments`

Drops the type arguments of a generic function's name, which can themselves hold package paths with slashes.

### `packageOf`

Returns the package of a function name as the tool prints it: `pkg.F`, `(pkg.T).M`, `(*pkg.T).M`, `pkg.F$1` for a closure.

### `isInit`

Reports a package's generated initializer: `init`, `init#1`, and their closures.

## sites.go

### `listPackages`

Runs `go list -json` for the module's packages and `go list -m` for its module path.

### `mergePackages`

Joins the package lists of both systems, keeping the imports of each.

### `findDynamicSites`

Type-checks every package from source and records each call through an interface (with the package that declares the interface's method) or of a function value, with the function it is in.

### `classifyCall`

Leaves out calls of functions and methods by name, conversions, built-in functions, and function literals called where they are written (`go func() { … }()`), which are direct calls.

## graph.go

### `diskFunctions`, `networkFunctions`

The standard-library functions that read or write files, and that use the network: client requests, listening, and serving. `(*os.File)` methods count as disk access; `os/exec` counts as running a program.

### `reviewedPackages`, `notInputOutput`

The packages whose other calls must be reviewed, and the calls in them known to do no input or output.

### `buildGraph`

Retains every discovered module package as a node, including packages with no edges, and turns calls into package dependencies of these kinds: `call` for a direct call; `interface` for a call through an interface the module declares; `callback` for a function-value call; `import` for an import with no call at all; `disk`, `program`, and `network` for access to them. The pseudo-package `outside` stands for code supplied from outside the module; `disk` and `network` stand for the local disk and the network.

## layout.go

`layoutGraph` derives the drawing from the graph without package-specific configuration. Tarjan's strongly connected components algorithm groups mutually reachable nodes for ranking; the condensation graph is a DAG. A deterministic topological traversal assigns each component its longest-path depth from a source component. Eight alternating barycentric sweeps order components within each depth to reduce crossings with adjacent depths. Nodes in a cyclic component stay individually visible and are marked for emphasis. Isolated nodes are retained at depth zero.

## diagram.go

### `readDiagram`

Reads package nodes from `data-package` and dependency lines from `data-edge="from>to"` with `data-kinds`, or `data-planned="true"` for a connection the code does not make yet. Lines without these attributes are not package nodes or dependencies.

### `compareDiagram`

Reports missing or extra package nodes, a dependency the diagram lacks or draws with other kinds, a line for one the code does not have, and a planned line the code now has.

### `renderDiagram`

Draws packages in computed topological depths, uses barycentric ordering to reduce edge crossings, and routes dependencies as curves between depth columns. Edge kinds are exposed in SVG metadata and tooltips instead of repeated labels. Cyclic packages are highlighted without collapsing or hiding any package or dependency.
