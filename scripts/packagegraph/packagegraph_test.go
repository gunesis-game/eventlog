// docs/code/scripts.md#packagegraph_testgo

package main

import (
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const module = "example.org/m"

func at(line int) position {
	return position{file: "/m/a.go", line: line, column: 1}
}

// RC-04
func TestProbeComparison(t *testing.T) {
	var exact []call
	for _, line := range probeExpected {
		fields := strings.SplitN(line, " ", 2)
		rest := fields[1]
		cut := strings.LastIndex(rest, " ")
		exact = append(exact, call{caller: fields[0], description: rest[:cut], callee: rest[cut+1:]})
	}
	extra := call{caller: "probe/top.Direct", description: "static function call", callee: "probe/top.work"}
	init := call{caller: "probe/top.init", description: "static function call", callee: "probe/bottom.init"}
	if err := compareProbe(append(slices.Clone(exact), extra, init)); err != nil {
		t.Fatalf("the exact answers, a call within a package, and an init call were refused: %v", err)
	}
	decoy := call{caller: "probe/bottom.Run", description: "dynamic method call", callee: "(probe/top.Decoy).Do"}
	if err := compareProbe(append(slices.Clone(exact), decoy)); err == nil {
		t.Fatal("a tool that also reports the decoy, as CHA does, was accepted")
	}
	if err := compareProbe(exact[1:]); err == nil {
		t.Fatal("a tool that misses a dynamic call, as the static algorithm does, was accepted")
	}
}

// RC-05
func TestFunctionNames(t *testing.T) {
	for function, want := range map[string]string{
		"example.org/m/internal/a.F":                          "example.org/m/internal/a",
		"(*example.org/m/internal/a.T).M":                     "example.org/m/internal/a",
		"(example.org/m.T).M$1":                               "example.org/m",
		"slices.SortFunc[[]example.org/m/internal/b.File, x]": "slices",
		"(*os.File).ReadAt":                                   "os",
		"(*net/http.Client).Do":                               "net/http",
		"example.org/m.closeQuietly[*example.org/m.x]":        "example.org/m",
	} {
		if got := packageOf(function); got != want {
			t.Errorf("packageOf(%q) = %q, want %q", function, got, want)
		}
	}
	for function, want := range map[string]bool{
		"example.org/m/internal/a.init":    true,
		"example.org/m/internal/a.init#1":  true,
		"example.org/m/internal/a.initial": false,
		"(*example.org/m.T).init":          false,
	} {
		if got := isInit(function); got != want {
			t.Errorf("isInit(%q) = %v, want %v", function, got, want)
		}
	}
}

// RC-05
func TestBuildGraph(t *testing.T) {
	pkgs := []modulePackage{
		{ImportPath: module, Imports: []string{module + "/internal/a", module + "/internal/types", "fmt"}},
		{ImportPath: module + "/internal/a", Imports: []string{"os"}},
		{ImportPath: module + "/internal/types"},
		{ImportPath: module + "/internal/isolated"},
	}
	calls := []call{
		{caller: module + ".F", description: "static function call", callee: module + "/internal/a.G", position: at(1)},
		{caller: module + ".init", description: "static function call", callee: module + "/internal/types.init", position: at(2)},
		{caller: module + ".F", description: "dynamic method call", callee: "(" + module + "/internal/a.T).M", position: at(3)},
		{caller: module + "/internal/a.Run", description: "dynamic function call", callee: module + ".F$1", position: at(4)},
		{caller: module + "/internal/a.Write", description: "static function call", callee: "os.WriteFile", position: at(5)},
		{caller: module + "/internal/a.Exit", description: "static function call", callee: "os.Exit", position: at(6)},
		{caller: module + "/internal/a.Odd", description: "static function call", callee: "os.Getwd", position: at(7)},
		{caller: module + "/internal/a.Run", description: "static method call", callee: "(*os/exec.Cmd).Run", position: at(8)},
		{caller: module + "/internal/a.Fetch", description: "static method call", callee: "(*net/http.Client).Do", position: at(9)},
		{caller: module + "/internal/a.Fail", description: "dynamic method call", callee: "(*" + module + ".Error).Error", position: at(10)},
		{caller: module + "/internal/a.Flush", description: "dynamic method call", callee: "(*" + module + ".writer).Flush", position: at(11)},
		{caller: module + "/internal/a.Std", description: "dynamic method call", callee: "(*bytes.Buffer).Write", position: at(12)},
	}
	sites := []dynamicSite{
		{pkg: module, function: module + ".F", kind: "interface", owner: module + "/internal/a", called: "M", position: at(3)},
		{pkg: module + "/internal/a", function: module + "/internal/a.Run", kind: "callback", called: "f", position: at(4)},
		{pkg: module + "/internal/a", function: module + "/internal/a.Fail", kind: "interface", owner: "builtin", called: "Error", position: at(10)},
		{pkg: module + "/internal/a", function: module + "/internal/a.Flush", kind: "interface", owner: "net/http", called: "Flush", position: at(11)},
		{pkg: module + "/internal/a", function: module + "/internal/a.Use", kind: "callback", called: "hook", position: at(20)},
		{pkg: module + "/internal/a", function: module + "/internal/a.Std", kind: "interface", owner: "io", called: "Close", position: at(21)},
	}
	g := buildGraph(module, pkgs, calls, sites)
	want := map[string][]string{
		"eventlog>internal/a":     {"call", "interface"},
		"eventlog>internal/types": {"import"},
		"internal/a>eventlog":     {"callback"},
		"internal/a>disk":         {"disk", "program"},
		"internal/a>network":      {"network"},
		"internal/a>outside":      {"callback"},
	}
	if got := g.pairs(); !equalPairs(got, want) {
		t.Fatalf("pairs = %v, want %v", got, want)
	}
	if !g.unclassified["internal/a.Odd → os.Getwd"] || len(g.unclassified) != 1 {
		t.Fatalf("unclassified = %v, want only os.Getwd (os.Exit is known to do no input or output)", g.unclassified)
	}
	if len(g.stdInterface) != 1 || !strings.Contains(strings.Join(sortedKeys(g.stdInterface), ""), "writer).Flush (through net/http.Flush)") {
		t.Fatalf("standard-library interface calls = %v, want only the Flush into the module (not error.Error, not a standard-library target)", g.stdInterface)
	}
	wantPackages := []string{"eventlog", "internal/a", "internal/isolated", "internal/types"}
	if got := sortedKeys(g.packages); !slices.Equal(got, wantPackages) {
		t.Fatalf("package nodes = %v, want %v", got, wantPackages)
	}
}

func equalPairs(a, b map[string][]string) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if !slices.Equal(v, b[k]) {
			return false
		}
	}
	return true
}

// RC-05
func TestDynamicSites(t *testing.T) {
	source := `package p

import "io"

type Store interface{ Close() error }

func direct() {}

func F(s Store, w io.Writer, hook func(), get func() func()) {
	direct()
	s.Close()
	w.Write(nil)
	hook()
	get()()
	func() {}()
	_ = string([]byte("x"))
	_ = len("x")
}
`
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "p.go", source, 0)
	if err != nil {
		t.Fatal(err)
	}
	info := &types.Info{Uses: map[*ast.Ident]types.Object{}, Selections: map[*ast.SelectorExpr]*types.Selection{}, Types: map[ast.Expr]types.TypeAndValue{}}
	if _, err := (&types.Config{Importer: importer.Default()}).Check("example.org/p", fset, []*ast.File{file}, info); err != nil {
		t.Fatal(err)
	}
	var found []string
	ast.Inspect(file, func(n ast.Node) bool {
		if c, ok := n.(*ast.CallExpr); ok {
			if site, ok := classifyCall(c, info); ok {
				found = append(found, site.kind+" "+site.owner+" "+site.called)
			}
		}
		return true
	})
	want := []string{"interface example.org/p Close", "interface io Write", "callback  hook", "callback  function value", "callback  get"}
	slices.Sort(found)
	slices.Sort(want)
	if !slices.Equal(found, want) {
		t.Fatalf("dynamic sites = %q, want %q", found, want)
	}
}


// RC-06
func TestDiagramIncludesUnconnectedPackages(t *testing.T) {
	g := buildGraph(module, []modulePackage{{ImportPath: module}, {ImportPath: module + "/internal/isolated"}}, nil, nil)
	path := filepath.Join(t.TempDir(), "diagram.svg")
	if err := os.WriteFile(path, renderDiagram(g), 0o644); err != nil {
		t.Fatal(err)
	}
	drawn, err := readDiagram(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"eventlog", "internal/isolated"} {
		if !drawn.nodes[name] {
			t.Errorf("package %q is missing from the rendered diagram", name)
		}
	}
	if len(drawn.kinds) != 0 {
		t.Fatalf("an edge-free package graph rendered dependencies: %v", drawn.kinds)
	}
}

// RC-06
func TestDiagramComparison(t *testing.T) {
	svg := `<svg>
<rect class="node" data-package="a"/>
<rect class="node" data-package="b"/>
<rect class="node" data-package="outside"/>
<path class="dep" data-edge="a&gt;b" data-kinds="call" d="M0 0"/>
<path class="cbk" data-edge="a&gt;outside" data-kinds="callback" d="M0 0"/>
<path class="cbk" data-edge="a&gt;outside" data-kinds="interface" d="M0 0"/>
<path class="plan" data-edge="c&gt;d" data-planned="true" d="M0 0"/>
<path class="emu" d="M0 0"/>
</svg>`
	path := filepath.Join(t.TempDir(), "d.svg")
	if err := os.WriteFile(path, []byte(svg), 0o644); err != nil {
		t.Fatal(err)
	}
	drawn, err := readDiagram(path)
	if err != nil {
		t.Fatal(err)
	}
	exact := map[string][]string{"a>b": {"call"}, "a>outside": {"callback", "interface"}}
	nodes := map[string]bool{"a": true, "b": true, "outside": true}
	if problems := compareDiagram(nodes, exact, drawn); len(problems) != 0 {
		t.Fatalf("an exact drawing reported %q", problems)
	}
	for name, computed := range map[string]map[string][]string{
		"not drawn":           {"a>b": {"call"}, "a>outside": {"callback", "interface"}, "b>c": {"call"}},
		"drawn, not in code":  {"a>outside": {"callback", "interface"}},
		"wrong kinds":         {"a>b": {"import"}, "a>outside": {"callback", "interface"}},
		"planned but in code": {"a>b": {"call"}, "a>outside": {"callback", "interface"}, "c>d": {"call"}},
	} {
		if problems := compareDiagram(nodes, computed, drawn); len(problems) == 0 {
			t.Errorf("%s: no problem reported", name)
		}
	}
	if problems := compareDiagram(map[string]bool{"a": true, "b": true, "outside": true, "missing": true}, exact, drawn); len(problems) == 0 {
		t.Error("a missing package node was not reported")
	}
	if problems := compareDiagram(map[string]bool{"a": true}, exact, drawn); len(problems) == 0 {
		t.Error("an extra package node was not reported")
	}
	bad := filepath.Join(t.TempDir(), "bad.svg")
	if err := os.WriteFile(bad, []byte(`<path data-edge="a>b" d="M0 0"/>`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := readDiagram(bad); err == nil {
		t.Fatal("an edge without data-kinds was accepted")
	}
}
