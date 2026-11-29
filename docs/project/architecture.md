## Package layout

The architecture favors concrete dependencies. Interfaces represent actual variation between implementations and are introduced only when at least two concrete production implementations exist for the contract. Test doubles, dependency injection, and hypothetical future implementations do not justify an interface on their own. This keeps abstraction aligned with demonstrated design needs rather than speculative extensibility.

The module is one public package plus internal packages that consumers cannot import (D-053). The public
API is defined only in the root package `eventlog`; internal packages never define public types.

| Package | Responsibility |
|---|---|
| `eventlog` (root) | Public API (`Config`, `PrepareLog`, field selectors, `Event`, `Channel`, `ChannelError`) and the process runtime: Channel runtimes, Readers, transaction processors, and decoder registry |
| `internal/identity` | UUID representation and canonical v1 identity encoding with UUID v5 derivation |
| `internal/fieldschema` | Resolving field selections into schemas; typed value capture, encoding, decoding, rollback, and copies |
| `internal/record` | Record types, framing, encoding, embedded canonical JSON Schemas (`internal/record/schemas/`), checksums, and transaction and stream validation |
| `internal/storage` | Segment store, manifest, derived index, recovery, and compaction, expressed as file operations through `internal/filesystem` |
| `internal/filesystem` | The file-system boundary (D-054): an HTTP client used by `internal/storage`, a localhost HTTP server started by `storage.Open`, and a single `Backend` interface the server delegates to. The OS backend uses the local file system and the ownership lock |
| `internal/causal` | Hybrid logical clock used for causal metadata (D-064) |
| `internal/googleauth` | Google sign-in client: loopback OAuth with PKCE, code exchange, token refresh, and the Google ID token (D-080) |
| `internal/drive` | Drive v3 client (D-079) |
| `internal/firebase` | Firebase Authentication and Realtime Database client (D-079) |
| `internal/changeboard` | Reads the change board (D-063) through `internal/firebase` and streams it as the file-system boundary's generic change events (D-083) |
| `internal/drivebackend` | The file-system boundary's backend for the `eventlog` folder on Google Drive, composing `internal/drive` (D-085) |
| `internal/googletest` | Test-only in-process emulator of the Google services above (D-078, D-081) |

![The source-derived package dependency hierarchy, with cycles highlighted](diagrams/package-layers.svg)

The [package dependency diagram](diagrams/package-layers.svg) includes every package discovered by `go list`
for Linux or Windows, including packages with no dependency edges, and every dependency detected from
source (D-086). Its layout is derived only from the graph: strongly connected components are identified
first, the resulting acyclic component graph is assigned topological depths, and repeated barycentric
ordering passes reduce crossings between adjacent depths. Packages in a cycle remain individually visible
and are highlighted; dependencies between depths and within cycles remain drawn. No package name, package
group, layer membership, or package-specific position is configured in the renderer. New, removed, or
renamed packages therefore participate automatically in the same layout calculation. The diagram is the
only generated package-graph artefact, and CI regenerates it from source.

The depth is a visual ordering, not an assertion that every package belongs to a predefined architectural
layer. A dependency can skip depths, and packages without dependencies remain visible at the first depth.
The graph also retains the existing pseudo-nodes for code outside the module and detected disk, program,
and network access. Edge kinds are available on each SVG edge as metadata and in its tooltip, rather than
being repeated as labels across the drawing. The diagram is a navigation aid; the package responsibility
table and the design below remain the architectural specification.

Dependencies point one way: `identity` ← `fieldschema` ← `record` ← `storage` ← root, with `storage` →
`filesystem`; `causal` is used by `record`, `storage`, and the root. The Google service clients,
`changeboard` (which uses `firebase` and `filesystem`), and `drivebackend` (which uses `drive` and `filesystem`) are provider packages: only the web backend
behind the file-system boundary will use them, and no core package imports them. Tests live beside the
code they test.

