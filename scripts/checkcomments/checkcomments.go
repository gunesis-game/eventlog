// docs/code/scripts.md#checkcomments

package main

import (
	"bufio"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"
)

var (
	referenceLine = regexp.MustCompile(`^// (docs/[A-Za-z0-9_./-]+\.md)(?:#([A-Za-z0-9_-]+))?$`)
	idItem        = regexp.MustCompile(`^(?:([A-Z]+)-([0-9]{2}(?:/[0-9]{2})*)|(D-[0-9]{3}(?:/D-[0-9]{3})*)|(B-[A-Z]+[0-9]+))$`)
	tableID       = regexp.MustCompile(`^\| ([A-Z]+-[0-9]{2,3}|B-[A-Z]+[0-9]+) \|`)
	testFuncName  = regexp.MustCompile(`^(Test|Benchmark|Fuzz|Example)`)
)

func main() {
	root := "."
	if len(os.Args) > 1 {
		root = os.Args[1]
	}
	known, err := knownIDs(root)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	files, err := goFiles(root)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	anchors := map[string]map[string]bool{}
	var problems []string
	for _, file := range files {
		found, err := checkFile(root, file, known, anchors)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
		problems = append(problems, found...)
	}
	scripts, err := scriptFiles(root)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	for _, file := range scripts {
		found, err := checkScript(root, file, anchors)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
		problems = append(problems, found...)
	}
	if len(problems) > 0 {
		fmt.Println("Comments that are neither a documentation reference, a //go: directive, nor a test's ID line:")
		for _, p := range problems {
			fmt.Println("  " + p)
		}
		os.Exit(1)
	}
	fmt.Printf("Comments: %d Go files and %d scripts checked; every comment is a reference, directive, or test ID line.\n", len(files), len(scripts))
}

func goFiles(root string) ([]string, error) {
	out, err := exec.Command("git", "-C", root, "ls-files", "--cached", "--others", "--exclude-standard", "*.go").Output()
	if err != nil {
		return nil, fmt.Errorf("list Go files: %w", err)
	}
	return strings.Fields(string(out)), nil
}

func knownIDs(root string) (map[string]bool, error) {
	known := map[string]bool{}
	for _, doc := range []string{"docs/project/acceptance.md", "docs/project/decisions.md", "docs/project/benchmarks.md"} {
		f, err := os.Open(filepath.Join(root, doc))
		if err != nil {
			return nil, err
		}
		scanner := bufio.NewScanner(f)
		scanner.Buffer(make([]byte, 1<<20), 1<<20)
		for scanner.Scan() {
			if m := tableID.FindStringSubmatch(scanner.Text()); m != nil {
				known[m[1]] = true
			}
		}
		f.Close()
		if err := scanner.Err(); err != nil {
			return nil, err
		}
	}
	return known, nil
}

func checkFile(root, file string, known map[string]bool, anchors map[string]map[string]bool) ([]string, error) {
	fset := token.NewFileSet()
	parsed, err := parser.ParseFile(fset, filepath.Join(root, file), nil, parser.ParseComments)
	if err != nil {
		return nil, err
	}
	testDocs := map[*ast.CommentGroup]bool{}
	if strings.HasSuffix(file, "_test.go") {
		for _, decl := range parsed.Decls {
			if fn, ok := decl.(*ast.FuncDecl); ok && fn.Recv == nil && fn.Doc != nil && testFuncName.MatchString(fn.Name.Name) {
				testDocs[fn.Doc] = true
			}
		}
	}
	var problems []string
	for _, group := range parsed.Comments {
		for i, comment := range group.List {
			line := comment.Text
			position := fset.Position(comment.Pos())
			where := fmt.Sprintf("%s:%d: %s", file, position.Line, line)
			switch {
			case strings.HasPrefix(line, "//go:"):
			case referenceLine.MatchString(line):
				if reason := checkReference(root, line, anchors); reason != "" {
					problems = append(problems, where+" ("+reason+")")
				}
			case testDocs[group] && i == 0 && len(group.List) == 1:
				if reason := checkIDLine(line, known); reason != "" {
					problems = append(problems, where+" ("+reason+")")
				}
			default:
				problems = append(problems, where)
			}
		}
	}
	return problems, nil
}

func checkReference(root, line string, anchors map[string]map[string]bool) string {
	m := referenceLine.FindStringSubmatch(line)
	doc, anchor := m[1], m[2]
	headings, ok := anchors[doc]
	if !ok {
		var err error
		headings, err = headingAnchors(filepath.Join(root, doc))
		if err != nil {
			return "no such document"
		}
		anchors[doc] = headings
	}
	if anchor != "" && !headings[anchor] {
		return "no such heading"
	}
	return ""
}

func checkIDLine(line string, known map[string]bool) string {
	items := strings.Split(strings.TrimPrefix(line, "// "), ", ")
	for _, item := range items {
		m := idItem.FindStringSubmatch(item)
		if m == nil {
			return "not an ID list"
		}
		switch {
		case m[1] != "":
			for _, number := range strings.Split(m[2], "/") {
				if !known[m[1]+"-"+number] {
					return "unknown ID " + m[1] + "-" + number
				}
			}
		case m[3] != "":
			for _, decision := range strings.Split(m[3], "/") {
				if !known[decision] {
					return "unknown decision " + decision
				}
			}
		case m[4] != "":
			if !known[m[4]] {
				return "unknown benchmark " + m[4]
			}
		}
	}
	return ""
}

func headingAnchors(path string) (map[string]bool, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	anchors := map[string]bool{}
	seen := map[string]int{}
	inFence := false
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 1<<20), 1<<20)
	for scanner.Scan() {
		line := strings.TrimRight(scanner.Text(), "\r")
		if strings.HasPrefix(line, "```") {
			inFence = !inFence
			continue
		}
		if inFence || !strings.HasPrefix(line, "#") {
			continue
		}
		heading := strings.TrimSpace(strings.TrimLeft(line, "#"))
		slug := slugOf(heading)
		if n := seen[slug]; n > 0 {
			anchors[fmt.Sprintf("%s-%d", slug, n)] = true
		} else {
			anchors[slug] = true
		}
		seen[slug]++
	}
	return anchors, scanner.Err()
}

func slugOf(heading string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(heading) {
		switch {
		case unicode.IsLetter(r), unicode.IsDigit(r), r == '-', r == '_':
			b.WriteRune(r)
		case r == ' ':
			b.WriteRune('-')
		}
	}
	return b.String()
}

var scriptReference = regexp.MustCompile(`^# (docs/[A-Za-z0-9_./-]+\.md)(?:#([A-Za-z0-9_-]+))?$`)

func scriptFiles(root string) ([]string, error) {
	out, err := exec.Command("git", "-C", root, "ls-files", "--cached", "--others", "--exclude-standard", "scripts/*.sh", "scripts/*.py").Output()
	if err != nil {
		return nil, fmt.Errorf("list scripts: %w", err)
	}
	return strings.Fields(string(out)), nil
}

func checkScript(root, file string, anchors map[string]map[string]bool) ([]string, error) {
	raw, err := os.ReadFile(filepath.Join(root, file))
	if err != nil {
		return nil, err
	}
	var problems []string
	for number, line := range strings.Split(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n") {
		trimmed := strings.TrimSpace(line)
		where := fmt.Sprintf("%s:%d: %s", file, number+1, trimmed)
		switch {
		case number == 0 && strings.HasPrefix(trimmed, "#!"):
		case strings.HasSuffix(file, ".py") && strings.Contains(trimmed, `"""`):
			problems = append(problems, where+" (docstring)")
		case !strings.HasPrefix(trimmed, "#"):
		case scriptReference.MatchString(trimmed):
			reference := "// " + strings.TrimPrefix(trimmed, "# ")
			if reason := checkReference(root, reference, anchors); reason != "" {
				problems = append(problems, where+" ("+reason+")")
			}
		default:
			problems = append(problems, where)
		}
	}
	return problems, nil
}
