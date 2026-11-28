// docs/code/scripts.md#diagramgo

package main

import (
	"html"
	"strings"
	"testing"
)

// RC-06
func TestDiagramUsesOrthogonalEdges(t *testing.T) {
	g := &graph{
		packages: map[string]bool{"source": true, "middle": true, "target": true, "last": true},
		edges:    map[edgeKey]map[string]bool{},
	}
	g.add("source", "middle", "call", "")
	g.add("middle", "source", "call", "")
	g.add("source", "last", "callback", "")
	g.add("middle", "target", "interface", "")
	g.add("target", "last", "call", "")

	svg := string(renderDiagram(g))
	if !strings.Contains(svg, `width="100%"`) {
		t.Fatal("diagram does not scale to its display width")
	}
	if strings.Contains(svg, " C") {
		t.Fatal("diagram still contains curved edge segments")
	}
	for _, command := range []string{" H", " V"} {
		if !strings.Contains(svg, command) {
			t.Fatalf("orthogonal edge routing is missing %q segments", command)
		}
	}
	for _, pair := range []string{"source>middle", "source>last", "middle>target", "middle>source"} {
		if !strings.Contains(svg, "data-edge=\""+html.EscapeString(pair)+"\"") {
			t.Errorf("orthogonal rendering omitted dependency %s", pair)
		}
	}
	if !strings.Contains(svg, `data-from="source"`) || !strings.Contains(svg, `data-to="last"`) {
		t.Fatal("dependency endpoints are not exposed for inspection")
	}
}
