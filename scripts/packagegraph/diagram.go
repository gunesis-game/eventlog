// docs/code/scripts.md#diagramgo

package main

import (
	"fmt"
	"html"
	"os"
	"regexp"
	"slices"
	"sort"
	"strings"
)

var edgeAttribute = regexp.MustCompile(`<[^>]*\bdata-edge="([^"]+)"[^>]*>`)
var packageAttribute = regexp.MustCompile(`<rect\b[^>]*\bdata-package="([^"]+)"[^>]*>`)
var kindsAttribute = regexp.MustCompile(`\bdata-kinds="([^"]*)"`)
var plannedAttribute = regexp.MustCompile(`\bdata-planned="true"`)

type drawnEdges struct {
	nodes   map[string]bool
	kinds   map[string][]string
	planned map[string]bool
}

func readDiagram(path string) (drawnEdges, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return drawnEdges{}, err
	}
	drawn := drawnEdges{nodes: map[string]bool{}, kinds: map[string][]string{}, planned: map[string]bool{}}
	for _, match := range packageAttribute.FindAllStringSubmatch(string(raw), -1) {
		drawn.nodes[html.UnescapeString(match[1])] = true
	}
	for _, match := range edgeAttribute.FindAllStringSubmatch(string(raw), -1) {
		pair := html.UnescapeString(match[1])
		if plannedAttribute.MatchString(match[0]) {
			drawn.planned[pair] = true
			continue
		}
		kinds := kindsAttribute.FindStringSubmatch(match[0])
		if kinds == nil {
			return drawnEdges{}, fmt.Errorf("%s: edge %s has no data-kinds", path, pair)
		}
		for _, kind := range strings.Split(kinds[1], ",") {
			if !slices.Contains(drawn.kinds[pair], kind) {
				drawn.kinds[pair] = append(drawn.kinds[pair], kind)
			}
		}
	}
	for pair := range drawn.kinds {
		sort.Strings(drawn.kinds[pair])
	}
	return drawn, nil
}

func compareDiagram(computedNodes map[string]bool, computed map[string][]string, drawn drawnEdges) []string {
	var problems []string
	for _, name := range sortedKeys(computedNodes) {
		if !drawn.nodes[name] {
			problems = append(problems, fmt.Sprintf("package not drawn: %s", name))
		}
	}
	for _, name := range sortedKeys(drawn.nodes) {
		if !computedNodes[name] {
			problems = append(problems, fmt.Sprintf("package drawn, but not in the code: %s", name))
		}
	}
	for _, pair := range sortedKeys(computed) {
		got, ok := drawn.kinds[pair]
		switch {
		case !ok:
			problems = append(problems, fmt.Sprintf("not drawn: %s (%s)", pair, strings.Join(computed[pair], ", ")))
		case !slices.Equal(got, computed[pair]):
			problems = append(problems, fmt.Sprintf("drawn as %s, but the code has %s: %s", strings.Join(got, ", "), strings.Join(computed[pair], ", "), pair))
		}
		if drawn.planned[pair] {
			problems = append(problems, fmt.Sprintf("drawn as planned, but the code has it: %s", pair))
		}
	}
	for _, pair := range sortedKeys(drawn.kinds) {
		if _, ok := computed[pair]; !ok {
			problems = append(problems, fmt.Sprintf("drawn, but not in the code: %s (%s)", pair, strings.Join(drawn.kinds[pair], ", ")))
		}
	}
	return problems
}

func renderDiagram(g *graph) []byte {
	pairs := g.pairs()
	names := sortedKeys(g.nodes())
	layout := layoutGraph(g)
	const nodeWidth, nodeHeight = 280, 42
	var b strings.Builder
	fmt.Fprintf(&b, "<svg xmlns=\"http://www.w3.org/2000/svg\" width=\"%d\" height=\"%d\" viewBox=\"0 0 %d %d\">\n", layout.width, layout.height, layout.width, layout.height)
	b.WriteString("<title>Package dependency graph generated from source</title><defs><marker id=\"arrow\" markerWidth=\"8\" markerHeight=\"8\" refX=\"7\" refY=\"4\" orient=\"auto\"><path d=\"M0 0 L8 4 L0 8 z\" fill=\"#777\"/></marker></defs>\n")
	b.WriteString("<style>text{font-family:system-ui,sans-serif;fill:#242424}.node{fill:#f3f1ec;stroke:#777;stroke-width:1.2}.node.cyclic{stroke:#c65b48;stroke-width:2.4}.edge{fill:none;stroke:#777;stroke-width:1.15;opacity:.62;marker-end:url(#arrow)}.rank{font-size:11px;fill:#888}.name{font-size:13px;font-weight:600}@media(prefers-color-scheme:dark){text{fill:#eee}.node{fill:#353432;stroke:#aaa}.node.cyclic{stroke:#ff927d}.edge{stroke:#aaa}.rank{fill:#aaa}}</style>\n")
	b.WriteString("<text x=\"20\" y=\"28\" font-size=\"18\" font-weight=\"bold\">Package dependency hierarchy</text>\n")
	edgeKeys := make([]string, 0, len(pairs))
	for pair := range pairs {
		edgeKeys = append(edgeKeys, pair)
	}
	sort.Strings(edgeKeys)
	for _, pair := range edgeKeys {
		from, to, _ := strings.Cut(pair, ">")
		a, c := layout.positions[from], layout.positions[to]
		x1, y1 := a.x+nodeWidth/2, a.y+nodeHeight
		x2, y2 := c.x+nodeWidth/2, c.y
		path := ""
		if a.y == c.y {
			x1, y1 = a.x+nodeWidth, a.y+nodeHeight/2
			x2, y2 = c.x, c.y+nodeHeight/2
			if x2 < x1 {
				x1, x2 = a.x, c.x+nodeWidth
			}
			lift := y1 - 34
			path = fmt.Sprintf("M%d %d C%d %d %d %d %d %d", x1, y1, x1, lift, x2, lift, x2, y2)
		} else {
			midY := (y1 + y2) / 2
			path = fmt.Sprintf("M%d %d C%d %d %d %d %d %d", x1, y1, x1, midY, x2, midY, x2, y2)
		}
		fmt.Fprintf(&b, "<path class=\"edge\" data-edge=\"%s\" data-kinds=\"%s\" d=\"%s\"><title>%s</title></path>\n", html.EscapeString(pair), strings.Join(pairs[pair], ","), path, html.EscapeString(strings.Join(pairs[pair], ", ")))
	}
	maxRank := 0
	for _, p := range layout.positions {
		rank := (p.y - 58) / (nodeHeight + 92)
		if rank > maxRank {
			maxRank = rank
		}
	}
	for rank := 0; rank <= maxRank; rank++ {
		y := 48 + rank*(nodeHeight+92)
		fmt.Fprintf(&b, "<text class=\"rank\" x=\"20\" y=\"%d\">DEPTH %d</text>\n", y, rank)
	}
	for _, name := range names {
		p := layout.positions[name]
		class := "node"
		if layout.cyclic[name] {
			class += " cyclic"
		}
		fmt.Fprintf(&b, "<rect class=\"%s\" data-package=\"%s\" x=\"%d\" y=\"%d\" width=\"%d\" height=\"%d\" rx=\"7\"><title>%s</title></rect>\n", class, html.EscapeString(name), p.x, p.y, nodeWidth, nodeHeight, html.EscapeString(name))
		fmt.Fprintf(&b, "<text class=\"name\" x=\"%d\" y=\"%d\">%s</text>\n", p.x+12, p.y+26, html.EscapeString(name))
	}
	b.WriteString("</svg>\n")
	return []byte(b.String())
}
