# Package graph

The package layer diagram is generated directly from source by `scripts/packagegraph`. The Go verification workflow regenerates it after the checks pass and commits the updated SVG to `main` when it changes. It is not maintained manually.

[Generated package layer diagram](diagrams/package-layers.svg) · [Generator source](../../scripts/packagegraph)

The graph captures detected package calls, imports, callbacks/interfaces, and selected disk/network/program interactions. It omits calls within a package and some standard-library/interface relationships the analysis cannot resolve reliably.