// docs/code/scripts.md#layout_testgo

package main

import "testing"

// RC-06
func TestLayoutDerivesDepthAndCyclesFromEdges(t *testing.T) {
	g := &graph{
		packages: map[string]bool{
			"source":   true,
			"alpha":    true,
			"beta":     true,
			"terminal": true,
			"isolated": true,
		},
		edges: map[edgeKey]map[string]bool{},
	}
	g.add("source", "alpha", "call", "")
	g.add("source", "beta", "call", "")
	g.add("alpha", "beta", "call", "")
	g.add("beta", "alpha", "call", "")
	g.add("alpha", "terminal", "call", "")
	g.add("beta", "terminal", "call", "")
	layout := layoutGraph(g)
	if len(layout.positions) != len(g.nodes()) {
		t.Fatalf("layout positions = %d, want every graph node (%d)", len(layout.positions), len(g.nodes()))
	}
	source := layout.positions["source"]
	alpha := layout.positions["alpha"]
	beta := layout.positions["beta"]
	terminal := layout.positions["terminal"]
	isolated := layout.positions["isolated"]
	if source.x >= alpha.x || alpha.x != beta.x || alpha.y == beta.y || beta.x >= terminal.x {
		t.Fatalf("derived horizontal positions do not follow the graph: source=%v alpha=%v beta=%v terminal=%v", source, alpha, beta, terminal)
	}
	if !layout.cyclic["alpha"] || !layout.cyclic["beta"] || layout.cyclic["source"] || layout.cyclic["terminal"] {
		t.Fatalf("cycle membership was not derived from strongly connected components: %v", layout.cyclic)
	}
	if isolated.x != source.x {
		t.Fatalf("an unconnected node should remain in the source depth: isolated=%v source=%v", isolated, source)
	}
}
