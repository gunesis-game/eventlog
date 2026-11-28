// docs/code/eventlog.md#publicapi_testgo

package eventlog

import (
	"bytes"
	"flag"
	"go/ast"
	"go/doc"
	"go/parser"
	"go/printer"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

var updatePublicAPI = flag.Bool("update-public-api", false, "rewrite testdata/public-api.golden from the current public API")

func publicAPI(t *testing.T) string {
	t.Helper()
	fset := token.NewFileSet()
	names, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	var files []*ast.File
	for _, name := range names {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(fset, name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, file)
	}
	pkg, err := doc.NewFromFiles(fset, files, "github.com/gunesis-game/eventlog")
	if err != nil {
		t.Fatal(err)
	}
	var entries []string
	print := func(node any) {
		var b bytes.Buffer
		if err := printer.Fprint(&b, fset, node); err != nil {
			t.Fatal(err)
		}
		entries = append(entries, b.String())
	}
	for _, v := range append(pkg.Consts, pkg.Vars...) {
		print(v.Decl)
	}
	for _, f := range pkg.Funcs {
		print(signature(f.Decl))
	}
	for _, typ := range pkg.Types {
		print(typ.Decl)
		for _, v := range append(typ.Consts, typ.Vars...) {
			print(v.Decl)
		}
		for _, f := range append(typ.Funcs, typ.Methods...) {
			print(signature(f.Decl))
		}
	}
	sort.Strings(entries)
	return strings.Join(entries, "\n\n") + "\n"
}

func signature(decl *ast.FuncDecl) *ast.FuncDecl {
	without := *decl
	without.Body = nil
	return &without
}

// API-13, API-01
func TestPublicAPIIsApproved(t *testing.T) {
	got := publicAPI(t)
	golden := filepath.Join("testdata", "public-api.golden")
	if *updatePublicAPI {
		if err := os.MkdirAll("testdata", 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(golden, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(golden)
	if err != nil {
		t.Fatalf("read the approved public API: %v", err)
	}
	if got != strings.ReplaceAll(string(want), "\r\n", "\n") {
		t.Fatalf("the public API differs from the approved %s; an approved change updates it with -update-public-api.\ncurrent:\n%s", golden, got)
	}
}
