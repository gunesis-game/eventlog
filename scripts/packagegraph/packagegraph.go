// docs/code/scripts.md#packagegraph

package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const (
	reportPath  = "docs/project/package-graph.md"
	diagramPath = "docs/project/diagrams/package-layers.svg"
)

func main() {
	write := flag.Bool("write", false, "rewrite "+reportPath+" from the code")
	flag.Parse()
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
	report := g.report()
	if *write {
		if err := os.WriteFile(filepath.FromSlash(reportPath), []byte(report), 0o644); err != nil {
			fail(err)
		}
	}
	var problems []string
	committed, err := os.ReadFile(filepath.FromSlash(reportPath))
	if err != nil || strings.ReplaceAll(string(committed), "\r\n", "\n") != report {
		problems = append(problems, reportPath+" is out of date: run go run ./scripts/packagegraph -write and commit it")
	}
	drawn, err := readDiagram(filepath.FromSlash(diagramPath))
	if err != nil {
		fail(err)
	}
	for _, problem := range compareDiagram(g.pairs(), drawn) {
		problems = append(problems, diagramPath+": "+problem)
	}
	if len(problems) > 0 {
		fmt.Println("The package graph and the code differ:")
		for _, problem := range problems {
			fmt.Println("  " + problem)
		}
		os.Exit(1)
	}
	fmt.Printf("Package graph: %d package dependencies, report and diagram match the code.\n", len(g.pairs()))
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(2)
}
