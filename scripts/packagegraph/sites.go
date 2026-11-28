// docs/code/scripts.md#sitesgo

package main

import (
	"encoding/json"
	"fmt"
	"go/ast"
	"go/build"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

type modulePackage struct {
	ImportPath    string
	Dir           string
	GoFiles       []string
	Imports       []string
	EmbedPatterns []string
}

type dynamicSite struct {
	pkg      string
	function string
	kind     string
	owner    string
	called   string
	position position
}

func listPackages(root, goos string) (string, []modulePackage, error) {
	cmd := exec.Command("go", "list", "-json", "./...")
	cmd.Dir = root
	cmd.Env = append(hostEnvironment(), "GOOS="+goos, "GOARCH=amd64", "CGO_ENABLED=0")
	out, err := cmd.Output()
	if err != nil {
		return "", nil, fmt.Errorf("go list: %w", err)
	}
	module := exec.Command("go", "list", "-m")
	module.Dir = root
	name, err := module.Output()
	if err != nil {
		return "", nil, fmt.Errorf("go list -m: %w", err)
	}
	var pkgs []modulePackage
	decoder := json.NewDecoder(strings.NewReader(string(out)))
	for decoder.More() {
		var p modulePackage
		if err := decoder.Decode(&p); err != nil {
			return "", nil, err
		}
		pkgs = append(pkgs, p)
	}
	return strings.TrimSpace(string(name)), pkgs, nil
}

func findDynamicSites(module string, pkgs []modulePackage, goos string) ([]dynamicSite, error) {
	build.Default.GOOS = goos
	build.Default.GOARCH = "amd64"
	build.Default.CgoEnabled = false
	fset := token.NewFileSet()
	imp := importer.ForCompiler(fset, "source", nil).(types.ImporterFrom)
	var sites []dynamicSite
	for _, p := range pkgs {
		var files []*ast.File
		for _, name := range p.GoFiles {
			f, err := parser.ParseFile(fset, filepath.Join(p.Dir, name), nil, 0)
			if err != nil {
				return nil, err
			}
			files = append(files, f)
		}
		info := &types.Info{
			Uses:       map[*ast.Ident]types.Object{},
			Selections: map[*ast.SelectorExpr]*types.Selection{},
			Types:      map[ast.Expr]types.TypeAndValue{},
			Defs:       map[*ast.Ident]types.Object{},
		}
		conf := types.Config{Importer: imp}
		if _, err := conf.Check(p.ImportPath, fset, files, info); err != nil {
			return nil, fmt.Errorf("type-check %s: %w", p.ImportPath, err)
		}
		for _, f := range files {
			ast.Inspect(f, func(n ast.Node) bool {
				decl, ok := n.(*ast.FuncDecl)
				if !ok {
					return true
				}
				function := functionName(p.ImportPath, decl, info)
				ast.Inspect(decl, func(n ast.Node) bool {
					c, ok := n.(*ast.CallExpr)
					if !ok {
						return true
					}
					if site, ok := classifyCall(c, info); ok {
						pos := fset.Position(c.Lparen)
						site.pkg = p.ImportPath
						site.function = function
						site.position = position{file: normalizeFile(pos.Filename), line: pos.Line, column: pos.Column}
						sites = append(sites, site)
					}
					return true
				})
				return false
			})
		}
	}
	return sites, nil
}

func functionName(pkg string, decl *ast.FuncDecl, info *types.Info) string {
	if decl.Recv == nil || len(decl.Recv.List) == 0 {
		return pkg + "." + decl.Name.Name
	}
	recv := info.Types[decl.Recv.List[0].Type].Type
	pointer := ""
	if p, ok := recv.(*types.Pointer); ok {
		pointer = "*"
		recv = p.Elem()
	}
	name := recv.String()
	if named, ok := recv.(*types.Named); ok {
		name = named.Obj().Pkg().Path() + "." + named.Obj().Name()
	}
	return "(" + pointer + name + ")." + decl.Name.Name
}

func classifyCall(c *ast.CallExpr, info *types.Info) (dynamicSite, bool) {
	fun := ast.Unparen(c.Fun)
	if _, literal := fun.(*ast.FuncLit); literal {
		return dynamicSite{}, false
	}
	if tv, ok := info.Types[fun]; ok && tv.IsType() {
		return dynamicSite{}, false
	}
	if sel, ok := fun.(*ast.SelectorExpr); ok {
		if selection, ok := info.Selections[sel]; ok && selection.Kind() == types.MethodVal {
			if _, isInterface := selection.Recv().Underlying().(*types.Interface); isInterface {
				owner := "builtin"
				if selection.Obj().Pkg() != nil {
					owner = selection.Obj().Pkg().Path()
				}
				return dynamicSite{kind: "interface", owner: owner, called: sel.Sel.Name}, true
			}
			return dynamicSite{}, false
		}
	}
	var obj types.Object
	switch e := fun.(type) {
	case *ast.Ident:
		obj = info.Uses[e]
	case *ast.SelectorExpr:
		obj = info.Uses[e.Sel]
	case *ast.IndexExpr, *ast.IndexListExpr:
		return dynamicSite{}, false
	}
	switch obj.(type) {
	case *types.Func, *types.Builtin, *types.TypeName:
		return dynamicSite{}, false
	}
	tv, ok := info.Types[fun]
	if !ok {
		return dynamicSite{}, false
	}
	if _, isSignature := tv.Type.Underlying().(*types.Signature); !isSignature {
		return dynamicSite{}, false
	}
	called := "function value"
	if obj != nil {
		called = obj.Name()
	}
	return dynamicSite{kind: "callback", called: called}, true
}

func mergePackages(into, more []modulePackage) []modulePackage {
	index := map[string]int{}
	for i, p := range into {
		index[p.ImportPath] = i
	}
	for _, p := range more {
		i, ok := index[p.ImportPath]
		if !ok {
			index[p.ImportPath] = len(into)
			into = append(into, p)
			continue
		}
		for _, imported := range p.Imports {
			if !slices.Contains(into[i].Imports, imported) {
				into[i].Imports = append(into[i].Imports, imported)
			}
		}
	}
	return into
}
