// docs/code/scripts.md#callgraphgo

package main

import (
	"bufio"
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

const callgraphTool = "golang.org/x/tools/cmd/callgraph@v0.52.0"

type call struct {
	caller      string
	callee      string
	description string
	position    position
}

type position struct {
	file   string
	line   int
	column int
}

var analyzedSystems = []string{"linux", "windows"}

func hostEnvironment() []string {
	var env []string
	for _, entry := range os.Environ() {
		if !strings.HasPrefix(entry, "GOOS=") && !strings.HasPrefix(entry, "GOARCH=") {
			env = append(env, entry)
		}
	}
	return env
}

func installTool(dir string) (string, error) {
	cmd := exec.Command("go", "install", callgraphTool)
	cmd.Env = append(hostEnvironment(), "GOBIN="+dir)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("install %s: %w\n%s", callgraphTool, err, stderr.String())
	}
	matches, err := filepath.Glob(filepath.Join(dir, "callgraph*"))
	if err != nil || len(matches) != 1 {
		return "", fmt.Errorf("install %s: the tool is not in %s", callgraphTool, dir)
	}
	return matches[0], nil
}

func runCallgraph(tool, root, goos string) ([]call, error) {
	format := "{{.Caller}}\t{{.Description}}\t{{.Filename}}\t{{.Line}}\t{{.Column}}\t{{.Callee}}"
	cmd := exec.Command(tool, "-algo=vta", "-format="+format, "./...")
	cmd.Dir = root
	cmd.Env = append(hostEnvironment(), "GOOS="+goos, "GOARCH=amd64", "CGO_ENABLED=0")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("run %s: %w\n%s", callgraphTool, err, stderr.String())
	}
	var calls []call
	scanner := bufio.NewScanner(bytes.NewReader(out))
	scanner.Buffer(make([]byte, 1<<20), 1<<20)
	for scanner.Scan() {
		fields := strings.Split(scanner.Text(), "\t")
		if len(fields) != 6 {
			return nil, fmt.Errorf("unexpected callgraph line %q", scanner.Text())
		}
		line, _ := strconv.Atoi(fields[3])
		column, _ := strconv.Atoi(fields[4])
		calls = append(calls, call{
			caller:      fields[0],
			description: fields[1],
			position:    position{file: normalizeFile(fields[2]), line: line, column: column},
			callee:      fields[5],
		})
	}
	return calls, scanner.Err()
}

func normalizeFile(name string) string {
	return strings.ToLower(strings.ReplaceAll(name, `\`, "/"))
}

func withoutTypeArguments(function string) string {
	var b strings.Builder
	depth := 0
	for _, r := range function {
		switch {
		case r == '[':
			depth++
		case r == ']':
			depth--
		case depth == 0:
			b.WriteRune(r)
		}
	}
	return b.String()
}

func packageOf(function string) string {
	name := strings.TrimLeft(withoutTypeArguments(function), "(*")
	slash := strings.LastIndex(name, "/")
	dot := strings.Index(name[slash+1:], ".")
	if dot < 0 {
		return ""
	}
	return name[:slash+1+dot]
}

func isInit(function string) bool {
	pkg := packageOf(function)
	if pkg == "" {
		return false
	}
	rest := strings.TrimLeft(withoutTypeArguments(function), "(*")[len(pkg)+1:]
	return rest == "init" || strings.HasPrefix(rest, "init#") || strings.HasPrefix(rest, "init$")
}
