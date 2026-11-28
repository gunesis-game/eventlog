// docs/code/scripts.md#checkcomments_testgo

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func fixture(t *testing.T) (string, map[string]bool) {
	t.Helper()
	root := t.TempDir()
	write(t, root, "docs/project/acceptance.md", "| ID | Scenario | Pass condition | Tests |\n|---|---|---|---|\n| AA-01 | One | Passes. | — |\n| AA-02 | Two | Passes. | — |\n")
	write(t, root, "docs/project/decisions.md", "| ID | Decision |\n|---|---|\n| D-001 | First |\n| D-002 | Second |\n")
	write(t, root, "docs/project/benchmarks.md", "| ID | Workload |\n|---|---|\n| B-X01 | Work |\n")
	write(t, root, "docs/code/x.md", "# Notes\n\n## file.go\n\n## Twice\n\n## Twice\n\n```text\n## Not a heading\n```\n\n## `Quoted` — dash\n")
	known, err := knownIDs(root)
	if err != nil {
		t.Fatal(err)
	}
	return root, known
}

func write(t *testing.T, root, rel, content string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func goProblems(t *testing.T, root string, known map[string]bool, rel, content string) []string {
	t.Helper()
	write(t, root, rel, content)
	problems, err := checkFile(root, rel, known, map[string]map[string]bool{})
	if err != nil {
		t.Fatal(err)
	}
	return problems
}

func scriptProblems(t *testing.T, root, rel, content string) []string {
	t.Helper()
	write(t, root, rel, content)
	problems, err := checkScript(root, rel, map[string]map[string]bool{})
	if err != nil {
		t.Fatal(err)
	}
	return problems
}

// RC-01
func TestAllowedCommentsPass(t *testing.T) {
	root, known := fixture(t)
	files := map[string]string{
		"a.go":       "//go:build linux\n\n// docs/code/x.md#filego\n\npackage a\n\nimport _ \"embed\"\n\n//go:embed a.go\nvar s string\n\nvar u = \"http://example.com // not a comment\"\n",
		"a_test.go":  "// docs/code/x.md\n\npackage a\n\nimport \"testing\"\n\n// AA-01, AA-02, D-001/D-002\nfunc TestA(t *testing.T) {}\n\n// B-X01\nfunc BenchmarkA(b *testing.B) {}\n\n// AA-01\nfunc ExampleA() {}\n",
		"anchors.go": "// docs/code/x.md#twice\n// docs/code/x.md#twice-1\n// docs/code/x.md#quoted--dash\n\npackage a\n",
	}
	for rel, content := range files {
		if problems := goProblems(t, root, known, rel, content); len(problems) != 0 {
			t.Errorf("%s: problems = %q, want none", rel, problems)
		}
	}
	scripts := map[string]string{
		"scripts/a.sh": "#!/usr/bin/env bash\n# docs/code/x.md#filego\necho '# not a comment'\n",
		"scripts/a.py": "#!/usr/bin/env python3\n# docs/code/x.md#twice\nprint('# not a comment')\n",
	}
	for rel, content := range scripts {
		if problems := scriptProblems(t, root, rel, content); len(problems) != 0 {
			t.Errorf("%s: problems = %q, want none", rel, problems)
		}
	}
}

// RC-02
func TestOtherCommentsFail(t *testing.T) {
	root, known := fixture(t)
	cases := map[string]struct{ rel, content string }{
		"doc comment":           {"doc.go", "package a\n\n// F does a thing.\nfunc F() {}\n"},
		"package comment":       {"pkg.go", "// Package a is a package.\npackage a\n"},
		"inline comment":        {"inline.go", "package a\n\nfunc F() {\n\t// a step\n\t_ = 1\n}\n"},
		"trailing comment":      {"trailing.go", "package a\n\nvar x = 1 // one\n"},
		"block comment":         {"block.go", "package a\n\n/* block */\nvar x = 1\n"},
		"reference with text":   {"text.go", "// docs/code/x.md see here\n\npackage a\n"},
		"ID line on a helper":   {"helper_test.go", "package a\n\n// AA-01\nfunc helper() {}\n"},
		"ID line with text":     {"text_test.go", "package a\n\nimport \"testing\"\n\n// AA-01: it works\nfunc TestText(t *testing.T) {}\n"},
		"ID line outside tests": {"ids.go", "package a\n\n// AA-01\nfunc TestNotATestFile() {}\n"},
		"two-line test comment": {"two_test.go", "package a\n\nimport \"testing\"\n\n// AA-01\n// AA-02\nfunc TestTwo(t *testing.T) {}\n"},
		"ID line on a method":   {"method_test.go", "package a\n\ntype T struct{}\n\n// AA-01\nfunc (T) TestM() {}\n"},
		"commented-out code":    {"code.go", "package a\n\n// var y = 2\nvar x = 1\n"},
		"empty comment":         {"empty.go", "package a\n\n//\nvar x = 1\n"},
	}
	for name, c := range cases {
		problems := goProblems(t, root, known, c.rel, c.content)
		if len(problems) == 0 {
			t.Errorf("%s: no problem reported", name)
		}
	}
	scripts := map[string]string{
		"full-line comment":     "#!/bin/sh\n# runs things\necho hi\n",
		"indented comment":      "#!/bin/sh\nif true; then\n  # inside\n  echo hi\nfi\n",
		"comment before #! end": "# not first\n#!/bin/sh\n",
	}
	for name, content := range scripts {
		if problems := scriptProblems(t, root, "scripts/"+strings.ReplaceAll(name, " ", "-")+".sh", content); len(problems) == 0 {
			t.Errorf("%s: no problem reported", name)
		}
	}
	if problems := scriptProblems(t, root, "scripts/doc.py", "#!/usr/bin/env python3\ndef f():\n    \"\"\"Does f.\"\"\"\n    return 1\n"); len(problems) != 1 {
		t.Errorf("docstring: problems = %q, want one", problems)
	}
}

// RC-03
func TestBrokenReferencesAndUnknownIDsFail(t *testing.T) {
	root, known := fixture(t)
	cases := map[string]string{
		"missing document":          "// docs/code/missing.md\n\npackage a\n",
		"missing heading":           "// docs/code/x.md#nope\n\npackage a\n",
		"third repeat of a heading": "// docs/code/x.md#twice-2\n\npackage a\n",
		"heading inside a fence":    "// docs/code/x.md#not-a-heading\n\npackage a\n",
	}
	for name, content := range cases {
		if problems := goProblems(t, root, known, "ref.go", content); len(problems) != 1 || !strings.Contains(problems[0], "no such") {
			t.Errorf("%s: problems = %q, want one missing-target problem", name, problems)
		}
	}
	ids := map[string]string{
		"unknown acceptance ID":     "AA-03",
		"unknown in shorthand":      "AA-01/03",
		"unknown decision":          "D-001/D-999",
		"unknown benchmark":         "B-Y01",
		"no acceptance prefix form": "AA-1",
	}
	for name, list := range ids {
		content := "package a\n\nimport \"testing\"\n\n// " + list + "\nfunc TestX(t *testing.T) {}\n"
		if problems := goProblems(t, root, known, "ids_test.go", content); len(problems) != 1 {
			t.Errorf("%s: problems = %q, want one", name, problems)
		}
	}
	if problems := scriptProblems(t, root, "scripts/ref.sh", "#!/bin/sh\n# docs/code/x.md#nope\n"); len(problems) != 1 || !strings.Contains(problems[0], "no such heading") {
		t.Errorf("script reference: problems = %q, want one missing-heading problem", problems)
	}
}
