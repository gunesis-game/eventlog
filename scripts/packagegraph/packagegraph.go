// docs/code/scripts.md#packagegraph

package main

import (
	"fmt"
	"os"
	"path/filepath"
)

const diagramPath = "docs/project/diagrams/package-layers.svg"

func main() {
	bin, err := os.MkdirTemp("", "packagegraph")
	if err != nil {
		fail(err)
	}
	defer os.RemoveAll(bin)
	tool, err := installTool(bin)
	if err != nil {
		fail(err)
	}
	if err := verifyTool(tool, "."); err != nil {
		fail(err)
	}
	var module string
	var pkgs []modulePackage
	var calls []call
	var sites []dynamicSite
	for _, goos := range analyzedSystems {
		name, listed, err := listPackages(".", goos)
		if err != nil {
			fail(err)
		}
		found, err := runCallgraph(tool, ".", goos)
		if err != nil {
			fail(err)
		}
		dynamic, err := findDynamicSites(name, listed, goos)
		if err != nil {
			fail(err)
		}
		module = name
		pkgs = mergePackages(pkgs, listed)
		calls = append(calls, found...)
		sites = append(sites, dynamic...)
	}
	g := buildGraph(module, pkgs, calls, sites)
	if err := os.WriteFile(filepath.FromSlash(diagramPath), renderDiagram(g), 0o644); err != nil {
		fail(err)
	}
	fmt.Printf("Package graph: generated diagram with %d package dependencies at %s.\n", len(g.pairs()), diagramPath)
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(2)
}
