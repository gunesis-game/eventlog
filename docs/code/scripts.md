# Code notes: `scripts`

These notes hold what the scripts' comments used to say. Script files carry no other comments, only a reference to their section here ([coding standard](../standards/coding.md#comments)). Commands and CI use are owned by [commands.md](../project/commands.md).

## check-test-ids.sh

Checks that every Go test names the acceptance scenario it verifies, as the [Testing Standard](../standards/testing.md#traceability) requires and [testing-strategy.md](../project/testing-strategy.md#test-traceability) defines.

A test complies when the comment directly above its `func TestXxx(t *testing.T)`, or an `Example` function's `func ExampleXxx()`, is one line holding only a comma-separated list of IDs, for example `// MD-07, R-02` or `// API-03/04/06, D-050`. The list must contain at least one acceptance ID that exists in [acceptance.md](../project/acceptance.md). `API-03/04/06` is shorthand for API-03, API-04 and API-06. Decision IDs (D-NNN) may appear in the list but do not satisfy it.

Tests that do not comply must be listed in [test-traceability-backlog.md](../project/test-traceability-backlog.md). The check fails when a non-compliant test is missing from the backlog, or when the backlog lists a test that now complies or no longer exists, so the backlog only shrinks.

It also checks the other direction: every acceptance table has a fourth column, Tests, and for each scenario the backticked test names there must be exactly the tests whose ID line names that scenario. It reports scenarios without four columns, tests that name a scenario whose column does not list them, and listed tests that do not name the scenario or do not exist.

Usage: `scripts/check-test-ids.sh` checks and exits 1 on failure; `--list` prints every non-compliant test; `--pairs` prints every `scenario test` pair taken from the ID lines, which is what the Tests columns must hold.

Steps:

- Acceptance IDs are the first column of the acceptance tables.
- For every test file, tracked or new, it records `path TestName` for every test whose comment does not comply, and a `scenario TestName` pair for every acceptance ID a complying test names, expanding the `/` shorthand.
- Backlog rows have the form ``| `path` | `TestName` | classification |``.
- Tests columns are the fourth cell of each scenario row; the names are the backticked words in it, and `—` stands for none.

## checkcomments

`go run ./scripts/checkcomments` enforces the [comment rule](../standards/coding.md#comments) on every Go file, as [testing-strategy.md](../project/testing-strategy.md#comment-check) describes. It parses each file with `go/parser`, so comments inside string literals are not mistaken for comments. A comment passes when it is:

- a `//go:` directive;
- a reference line `// docs/<path>.md` or `// docs/<path>.md#<anchor>`, whose document exists and, when an anchor is given, has a heading with that anchor (GitHub's heading slugs, with `-1`, `-2` suffixes for repeated headings);
- in a `_test.go` file, the one-line doc comment of a `Test`, `Benchmark`, `Fuzz`, or `Example` function holding only IDs that exist in acceptance.md, decisions.md, or benchmarks.md.

It also checks the full-line comments of the shell and Python scripts under `scripts/`: apart from the first line's `#!` interpreter line, each must be a reference line `# docs/<path>.md#<anchor>`. Python docstrings count as comments.

## checkcomments_test.go

The tests build a small repository in a temporary directory: acceptance, decision, and benchmark tables with known IDs, and a code-notes document whose headings cover a plain file heading, a repeated heading (anchors `twice` and `twice-1`), a heading-like line inside a code fence (not a heading), and a heading with backticks and a dash. Each case writes one Go file or script and runs `checkFile` or `checkScript` on it directly, so no `git` listing is involved.

### `TestAllowedCommentsPass`

A build constraint, an embed directive, a reference with and without an anchor, the anchors of repeated and punctuated headings, ID lines on a test, a benchmark, and an example (with a decision range), and a `//` inside a string literal all pass; so do a shell and a Python script holding only their `#!` line, a reference, and a `#` inside a string.

### `TestOtherCommentsFail`

Every other kind of comment is reported: doc and package comments, comments inside a function, trailing and block comments, a reference followed by text, ID lines on a helper, a method, or in a non-test file, an ID line with a description, a two-line test comment, commented-out code, and an empty comment; in scripts, full-line and indented comments, a comment before the `#!` line, and a Python docstring.

### `TestBrokenReferencesAndUnknownIDsFail`

References to a missing document, a missing heading, a third repeat of a heading that exists twice, and a heading-like line inside a code fence are reported as missing targets; ID lines naming an unknown acceptance ID (also inside the `/` shorthand), an unknown decision in a range, an unknown benchmark, or a malformed ID are reported; a script reference to a missing heading is reported.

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
5. combines the discovered package nodes and computed dependencies (`graph.go`); and
6. renders the SVG with explicit `data-package`, `data-edge`, and `data-kinds` metadata (`diagram.go`).

It needs the network the first time, to download the pinned tool into the Go module cache; the tool is not a dependency of the module (D-086).

Why two sources: VTA follows values through the program to the functions an interface call or a function-value call can reach, but when the value comes from outside the analyzed code (the application, or tests) it reports nothing for that call, silently. The type checker sees every such call site, so a site VTA gives no target is reported as calling code supplied from outside the module.

What is left out, and why:

- Calls of a package's generated initializer (`init`): Go generates one per import; they mirror imports, and no code calls them.
- Calls within one package.
- Calls through interfaces the standard library declares, such as `error`, `io.Writer`, and `http.ResponseWriter`: VTA cannot follow values precisely through the standard library, so it places every error type of the program behind each `err.Error()`. Those whose target VTA places in another package of this module are emitted as review warnings, without `error.Error`; they are not drawn.
- Disk, program, and network access are recognized by the standard-library function called directly, from lists in `graph.go`. Calls into `os`, `syscall`, `os/exec`, and `io/fs` that are on none of the lists are emitted as unclassified review warnings, so a new kind of disk access cannot pass unnoticed: each is reviewed and added to a list.

## callgraph.go

### `callgraphTool`

The pinned tool. Its version is at least two weeks old when chosen; a new version is taken only together with a run that passes the probe verification.

### `analyzedSystems`, `hostEnvironment`, `installTool`

The code is analyzed as built for Linux and for Windows, and the results are merged, so files that only one system builds (the ownership lock) are covered and the generated diagram is the same on every machine. The tool is installed once per run into a temporary directory, built for the machine running it; only its analysis is told the system to analyze.

### `runCallgraph`

runCallgraph runs the tool with the VTA algorithm in a directory, for one system, and parses one call per line: caller, kind of call, file, line, column, callee. The position is the call's opening parenthesis, the same position the type checker gives.

### `withoutTypeArguments`

withoutTypeArguments drops the type arguments of a generic function's name, which can themselves hold package paths with slashes.

### `packageOf`

packageOf returns the package of a function name as the tool prints it: `pkg.F`, `(pkg.T).M`, `(*pkg.T).M`, `pkg.F$1` for a closure.

### `isInit`

isInit reports a package's generated initializer: `init`, `init#1`, and their closures.

## sites.go

### `listPackages`

listPackages runs `go list -json` for the module's packages and `go list -m` for its path.

### `mergePackages`

mergePackages joins the package lists of both systems, keeping the imports of each.

### `findDynamicSites`

findDynamicSites type-checks every package from source and records each call through an interface (with the package that declares the interface's method) or of a function value, with the function it is in.

### `classifyCall`

classifyCall leaves out calls of functions and methods by name, conversions, built-in functions, and function literals called where they are written (`go func() { … }()`), which are direct calls.

## graph.go

### `diskFunctions`, `networkFunctions`

The standard-library functions that read or write files, and that use the network: client requests, listening, and serving. `(*os.File)` methods count as disk access; `os/exec` counts as running a program.

### `reviewedPackages`, `notInputOutput`

The packages whose other calls must be reviewed, and the calls in them known to do no input or output.

### `buildGraph`

buildGraph retains every discovered module package as a node, including packages with no edges, and turns calls into package dependencies of these kinds: `call` for a direct call; `interface` for a call through an interface the module declares; `callback` for a function-value call; `import` for an import with no call at all; `disk`, `program`, and `network` for access to them. The pseudo-package `outside` stands for code supplied from outside the module; `disk` and `network` stand for the local disk and the network.

## layout.go

`layoutGraph` derives the drawing from the graph without package-specific configuration. Tarjan's strongly connected components algorithm groups mutually reachable nodes for ranking; the condensation graph is a DAG. A deterministic topological traversal assigns each component its longest-path depth from a source component. Eight alternating barycentric sweeps order components within each depth to reduce crossings with adjacent depths. Nodes in a cyclic component stay individually visible and are marked for emphasis. Isolated nodes are retained at depth zero.

## diagram.go

### `readDiagram`

readDiagram reads package nodes from `data-package` and dependency lines from `data-edge="from>to"` with `data-kinds`, or `data-planned="true"` for a connection the code does not make yet. Lines without these attributes are not package nodes or dependencies.

### `compareDiagram`

compareDiagram reports missing or extra package nodes, a dependency the diagram lacks or draws with other kinds, a line for one the code does not have, and a planned line the code now has.

### `renderDiagram`

Draws packages in computed topological depths, uses barycentric ordering to reduce edge crossings, and routes adjacent-depth dependencies through dedicated orthogonal lanes in the column gaps. Dependencies that skip one or more depths use reserved orthogonal tracks above the nodes. Source and destination ports are distributed along package boundaries to reduce overlapping connectors. Edge kinds are exposed in SVG metadata and tooltips instead of repeated labels. Cyclic packages are highlighted without collapsing or hiding any package or dependency.

### `routeEdges`, `edgeRank`, `portOffset`

routeEdges gives each adjacent-depth dependency a separate vertical lane in its column gap. Dependencies that skip depths, or stay within a cyclic depth, use distinct tracks in the reserved space above the nodes. Endpoint ports are ordered by the opposite endpoint's position so connectors leave and enter packages in a consistent order.

## diagram_test.go

### `TestDiagramUsesOrthogonalEdges`

RC-06 verifies that direct, skip-depth, and same-depth cycle dependencies are rendered with horizontal and vertical SVG path segments, without curved segments or omitted dependency metadata.

## layout_test.go

### `TestLayoutDerivesDepthAndCyclesFromEdges`

A synthetic graph verifies that depths and strongly connected components are inferred from edges, cyclic nodes remain individually positioned, and an isolated node is retained at the source depth.

## verify_test.go

### `TestCallgraphToolRegression`, `verifyTool`, `compareProbe`

The probe program in `testdata/probe` has every kind of call the script relies on, and a decoy: a type implementing an interface that is never passed to it, which a precise analysis must leave out. The RC-04 test installs the pinned tool and runs it against the probe for Linux and Windows; compareProbe requires exactly the known calls between its packages, ignoring calls within a package and initializers. CHA, a coarser algorithm, adds the decoy and every function with a matching signature; the static algorithm misses the dynamic calls; both are refused. The probe's `lib` package holds a function-value call whose value comes from outside, for which VTA reports nothing: the case the type checker covers. The generator itself no longer runs this regression.

## packagegraph_test.go

### `TestProbeComparison`

The exact answers pass, with a call within a package and an initializer ignored; answers with the decoy, as CHA gives, or missing a dynamic call, as the static algorithm gives, are refused.

### `TestFunctionNames`

packageOf on plain functions, methods, closures, generic functions with package paths in their type arguments, and standard-library methods; isInit on initializers and on look-alikes.

### `TestBuildGraph`

Synthetic calls and sites cover every kind: a direct call and a call through a module interface between the same packages, an initializer leaving an import-only dependency, a callback, disk, program, and network access, an unclassified `os` call next to `os.Exit`, a call of `error.Error` and one with a standard-library target left out while a standard-library interface call into the module is listed, and a site with no target becoming `outside`.

### `TestDynamicSites`

On real source: calls through a module interface and through `io.Writer`, of a parameter, of a returned function, and of a function value returned by a call are sites; a direct call, a function literal called in place, a conversion, and a built-in are not.

### `TestDiagramComparison`

An exact drawing passes, with two lines for one dependency's kinds; missing or extra package nodes, a missing line, a line not in the code, wrong kinds, and a planned line the code has are each reported; a line without `data-kinds` is refused.
