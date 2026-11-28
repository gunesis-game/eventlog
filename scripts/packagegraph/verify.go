// docs/code/scripts.md#verifygo

package main

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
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

func verifyTool(tool, root string) error {
	for _, goos := range analyzedSystems {
		calls, err := runCallgraph(tool, filepath.Join(root, "scripts", "packagegraph", "testdata", "probe"), goos)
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
