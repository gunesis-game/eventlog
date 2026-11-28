// docs/code/scripts.md#graphgo

package main

import (
	"fmt"
	"slices"
	"sort"
	"strings"
)

type edgeKey struct {
	from, to, kind string
}

type graph struct {
	module       string
	packages     map[string]bool
	edges        map[edgeKey]map[string]bool
	stdInterface map[string]bool
	unclassified map[string]bool
}

var diskFunctions = map[string]bool{
	"os.Open": true, "os.OpenFile": true, "os.Create": true, "os.ReadFile": true, "os.WriteFile": true,
	"os.ReadDir": true, "os.Mkdir": true, "os.MkdirAll": true, "os.MkdirTemp": true, "os.CreateTemp": true,
	"os.Remove": true, "os.RemoveAll": true, "os.Rename": true, "os.Stat": true, "os.Lstat": true,
	"os.Chmod": true, "os.Chown": true, "os.Chtimes": true, "os.Truncate": true, "os.Link": true,
	"os.Symlink": true, "os.Readlink": true, "os.NewFile": true, "os.DirFS": true,
	"syscall.CreateFile": true, "syscall.Flock": true, "syscall.Open": true, "syscall.Close": true,
	"syscall.FlushFileBuffers": true, "syscall.Fsync": true, "syscall.Ftruncate": true,
	"path/filepath.Glob": true, "path/filepath.Walk": true, "path/filepath.WalkDir": true, "path/filepath.EvalSymlinks": true,
	"io/fs.ReadFile": true, "io/fs.ReadDir": true, "io/fs.Glob": true, "io/fs.WalkDir": true, "io/fs.Stat": true,
}

var networkFunctions = map[string]bool{
	"(*net/http.Client).Do": true, "(*net/http.Client).Get": true, "(*net/http.Client).Post": true,
	"(*net/http.Client).Head": true, "(*net/http.Client).PostForm": true,
	"net/http.Get": true, "net/http.Post": true, "net/http.Head": true, "net/http.PostForm": true,
	"net.Dial": true, "net.DialTimeout": true, "net.Listen": true, "(*net.ListenConfig).Listen": true,
	"(*net/http.Server).Serve": true, "(*net/http.Server).ListenAndServe": true,
}

var reviewedPackages = []string{"os", "syscall", "os/exec", "io/fs"}

var notInputOutput = map[string]bool{
	"os.Exit": true, "os.Environ": true, "os.Getenv": true, "os.LookupEnv": true, "os.Getpid": true, "os.IsNotExist": true, "os.IsExist": true,
	"syscall.UTF16PtrFromString": true, "syscall.UTF16FromString": true, "syscall.Getpid": true,
}

func isStandard(pkg string) bool {
	first, _, _ := strings.Cut(pkg, "/")
	return pkg != "" && !strings.Contains(first, ".")
}

func (g *graph) node(pkg string) string {
	switch {
	case pkg == g.module:
		return "eventlog"
	case strings.HasPrefix(pkg, g.module+"/"):
		return strings.TrimPrefix(pkg, g.module+"/")
	case isStandard(pkg):
		return ""
	default:
		return pkg
	}
}

func (g *graph) add(from, to, kind, detail string) {
	key := edgeKey{from, to, kind}
	if g.edges[key] == nil {
		g.edges[key] = map[string]bool{}
	}
	g.edges[key][detail] = true
}

func (g *graph) short(function string) string {
	return strings.ReplaceAll(function, g.module+"/", "")
}

func calleeKey(callee string) string {
	if i := strings.Index(callee, "$"); i >= 0 {
		callee = callee[:i]
	}
	if i := strings.Index(callee, "["); i >= 0 && !strings.HasPrefix(callee, "(") {
		callee = callee[:i]
	}
	if strings.HasPrefix(callee, "(*os.File).") {
		return "(*os.File)"
	}
	return callee
}

func buildGraph(module string, pkgs []modulePackage, calls []call, sites []dynamicSite) *graph {
	g := &graph{module: module, packages: map[string]bool{}, edges: map[edgeKey]map[string]bool{}, stdInterface: map[string]bool{}, unclassified: map[string]bool{}}
	siteAt := map[position]dynamicSite{}
	for _, s := range sites {
		siteAt[s.position] = s
	}
	resolved := map[position]bool{}
	for _, c := range calls {
		if isInit(c.callee) {
			continue
		}
		from := g.node(packageOf(c.caller))
		if from == "" || !strings.HasPrefix(packageOf(c.caller), module) {
			continue
		}
		resolved[c.position] = true
		calleePkg := packageOf(c.callee)
		detail := g.short(c.caller) + " → " + g.short(c.callee)
		if isStandard(calleePkg) {
			if strings.HasPrefix(c.description, "dynamic") {
				continue
			}
			key := calleeKey(c.callee)
			switch {
			case diskFunctions[key] || key == "(*os.File)":
				g.add(from, "disk", "disk", g.short(c.caller)+" → "+c.callee)
			case strings.HasPrefix(c.callee, "os/exec."), strings.HasPrefix(c.callee, "(*os/exec."):
				g.add(from, "disk", "program", g.short(c.caller)+" → "+c.callee)
			case networkFunctions[key]:
				g.add(from, "network", "network", g.short(c.caller)+" → "+c.callee)
			case slices.Contains(reviewedPackages, calleePkg) && !notInputOutput[key]:
				g.unclassified[g.short(c.caller)+" → "+c.callee] = true
			}
			continue
		}
		to := g.node(calleePkg)
		if to == from {
			continue
		}
		switch {
		case strings.Contains(c.description, "static"):
			g.add(from, to, "call", detail)
		case c.description == "dynamic method call":
			site, ok := siteAt[c.position]
			if ok && (isStandard(site.owner) || site.owner == "builtin") {
				if site.owner != "builtin" && strings.HasPrefix(calleePkg, module) {
					g.stdInterface[fmt.Sprintf("%s → %s (through %s.%s)", g.short(c.caller), g.short(c.callee), site.owner, site.called)] = true
				}
				continue
			}
			g.add(from, to, "interface", detail)
		default:
			g.add(from, to, "callback", detail)
		}
	}
	for _, s := range sites {
		if resolved[s.position] || s.kind == "interface" && (isStandard(s.owner) || s.owner == "builtin") {
			continue
		}
		g.add(g.node(s.pkg), "outside", s.kind, g.short(s.function)+" calls "+s.called)
	}
	for _, p := range pkgs {
		from := g.node(p.ImportPath)
		if from != "" {
			g.packages[from] = true
		}
		for _, imported := range p.Imports {
			to := g.node(imported)
			if to == "" {
				continue
			}
			if !g.connected(from, to) {
				g.add(from, to, "import", "types and constants only")
			}
		}
	}
	return g
}

func (g *graph) connected(from, to string) bool {
	for key := range g.edges {
		if key.from == from && key.to == to && key.kind != "import" {
			return true
		}
	}
	return false
}

func (g *graph) nodes() map[string]bool {
	nodes := map[string]bool{}
	for name := range g.packages {
		nodes[name] = true
	}
	for key := range g.edges {
		nodes[key.from] = true
		nodes[key.to] = true
	}
	return nodes
}

func (g *graph) pairs() map[string][]string {
	pairs := map[string][]string{}
	for key := range g.edges {
		pair := key.from + ">" + key.to
		pairs[pair] = append(pairs[pair], key.kind)
	}
	for pair := range pairs {
		sort.Strings(pairs[pair])
	}
	return pairs
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

