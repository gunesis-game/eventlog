// docs/code/scripts.md#verify_testgo

package main

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

var probeExpected = []string{
	"probe/bottom.Apply dynamic function call (probe/top.Impl).Do",
	"probe/bottom.Apply dynamic function call probe/top.Callback$1",
	"probe/bottom.Run dynamic method call (probe/top.Impl).Do",
	"probe/top.Callback static function call probe/bottom.Apply",
	"probe/top.Deferred deferred static function call probe/bottom.Helper",
	"probe/top.Direct static function call probe/bottom.Helper",
	"probe/top.Generic static function call probe/bottom.Map[int]",
	"probe/top.Go concurrent static function call probe/bottom.Helper",
	"probe/top.MethodValue static function call probe/bottom.Apply",
	"probe/top.ViaInterface static function call probe/bottom.Run",
}

// RC-04
func TestCallgraphToolRegression(t *testing.T) {
	bin := t.TempDir()
	tool, err := installTool(bin)
	if err != nil {
		t.Fatal(err)
	}
	if err := verifyTool(tool, filepath.Join("testdata", "probe")); err != nil {
		t.Fatal(err)
	}
}

func verifyTool(tool, probeRoot string) error {
	for _, goos := range analyzedSystems {
		calls, err := runCallgraph(tool, probeRoot, goos)
		if err != nil {
			return err
		}
		if err := compareProbe(calls); err != nil {
			return fmt.Errorf("for %s: %w", goos, err)
		}
	}
	return nil
}

func compareProbe(calls []call) error {
	var got []string
	for _, c := range calls {
		if !strings.HasPrefix(packageOf(c.caller), "probe/") || !strings.HasPrefix(packageOf(c.callee), "probe/") || packageOf(c.caller) == packageOf(c.callee) || isInit(c.callee) {
			continue
		}
		got = append(got, c.caller+" "+c.description+" "+c.callee)
	}
	slices.Sort(got)
	got = slices.Compact(got)
	if !slices.Equal(got, probeExpected) {
		return fmt.Errorf("%s no longer gives the known answers on the probe program in scripts/packagegraph/testdata/probe:\ngot:\n  %s\nwant:\n  %s", callgraphTool, strings.Join(got, "\n  "), strings.Join(probeExpected, "\n  "))
	}
	return nil
}
