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

func edgeRank(point graphPoint, layout graphLayout) int {
	return (point.x - 58) / (layout.nodeWidth + layout.gapX)
}

func edgeKindClass(kind string) string {
	switch kind {
	case "call", "import", "interface", "callback", "disk", "network", "program":
		return "kind-" + kind
	default:
		return "kind-other"
	}
}

func compactPackageNames(names []string) map[string]string {
	labels := make(map[string]string, len(names))
	parts := make(map[string][]string, len(names))
	for _, name := range names {
		parts[name] = strings.Split(name, "/")
	}
	for _, name := range names {
		p := parts[name]
		labels[name] = p[len(p)-1]
	}
	for {
		owners := map[string][]string{}
		for name, label := range labels {
			owners[label] = append(owners[label], name)
		}
		changed := false
		for label, names := range owners {
			if len(names) < 2 {
				continue
			}
			for _, name := range names {
				p := parts[name]
				current := len(strings.Split(labels[name], "/"))
				if current < len(p) {
					labels[name] = strings.Join(p[len(p)-current-1:], "/")
					changed = true
				}
			}
			_ = label
		}
		if !changed {
			break
		}
	}
	return labels
}

func renderDiagram(g *graph) []byte {
	pairs := g.pairs()
	layout := layoutGraph(g)
	names := sortedKeys(g.nodes())
	sort.Slice(names, func(i, j int) bool {
		a, b := layout.positions[names[i]], layout.positions[names[j]]
		ra, rb := edgeRank(a, layout), edgeRank(b, layout)
		if ra != rb {
			return ra < rb
		}
		if a.y != b.y {
			return a.y < b.y
		}
		return names[i] < names[j]
	})

	const (
		labelWidth = 270
		cellWidth  = 36
		cellHeight = 24
		matrixTop  = 230
		left       = 20
	)
	matrixLeft := left + labelWidth
	width := matrixLeft + len(names)*cellWidth + 24
	height := matrixTop + len(names)*cellHeight + 34
	labels := compactPackageNames(names)

	kindsPresent := map[string]bool{}
	for _, kinds := range pairs {
		for _, kind := range kinds {
			kindsPresent[kind] = true
		}
	}
	kindOrder := []string{"call", "import", "interface", "callback", "disk", "network", "program"}
	var b strings.Builder
	fmt.Fprintf(&b, "<svg xmlns=\"http://www.w3.org/2000/svg\" width=\"100%%\" height=\"auto\" viewBox=\"0 0 %d %d\">\n", width, height)
	b.WriteString("<title>Package dependency matrix generated from source</title>\n")
	b.WriteString("<style>svg{max-width:100%;height:auto}text{font-family:system-ui,sans-serif;fill:#242424}.title{font-size:18px;font-weight:700}.subtitle{font-size:12px;fill:#666}.axis{font-size:11px;fill:#444}.column{font-size:10px;fill:#666}.depth{font-size:10px;fill:#888}.row-label{font-size:12px;font-weight:600}.row-marker{fill:#777}.grid{fill:#f6f6f4;stroke:#e1e1de;stroke-width:.7}.cell{cursor:help}.cell-bg{fill:#fff;stroke:#d2d2ce;stroke-width:.8}.kind-call{fill:#4779a8}.kind-import{fill:#8795a5}.kind-interface{fill:#8a68a8}.kind-callback{fill:#b17a3d}.kind-disk{fill:#4c9272}.kind-network{fill:#398f9c}.kind-program{fill:#b45d55}.kind-other{fill:#777}.separator{stroke:#999;stroke-width:1.2;stroke-dasharray:3 3}.legend-text{font-size:10px;fill:#555}.cell:hover .cell-bg{stroke:#222;stroke-width:1.8}.cell:hover{filter:brightness(.92)}@media(prefers-color-scheme:dark){text{fill:#eee}.subtitle,.axis,.column,.depth,.legend-text{fill:#bbb}.grid{fill:#292929;stroke:#444}.cell-bg{fill:#383838;stroke:#666}.separator{stroke:#aaa}.cell:hover .cell-bg{stroke:#fff}}</style>\n")
	b.WriteString("<text class=\"title\" x=\"20\" y=\"28\">Package dependencies</text>\n")
	b.WriteString("<text class=\"subtitle\" x=\"20\" y=\"48\">Rows depend on columns. Each filled cell is a direct dependency; hover for its exact relationship.</text>\n")

	legendX := 20
	for _, kind := range kindOrder {
		if !kindsPresent[kind] {
			continue
		}
		fmt.Fprintf(&b, "<rect class=\"%s\" x=\"%d\" y=\"66\" width=\"10\" height=\"10\" rx=\"2\"/><text class=\"legend-text\" x=\"%d\" y=\"75\">%s</text>\n",
			edgeKindClass(kind), legendX, legendX+14, html.EscapeString(kind))
		legendX += 24 + len(kind)*7
	}

	fmt.Fprintf(&b, "<text class=\"axis\" x=\"%d\" y=\"%d\">DEPENDS ON →</text>\n", matrixLeft, matrixTop-10)
	b.WriteString("<text class=\"axis\" x=\"20\" y=\"215\">PACKAGE ↓</text>\n")

	// Mark rank boundaries on both axes. Ranks and package order come entirely from the graph.
	for i, name := range names {
		p := layout.positions[name]
		rank := edgeRank(p, layout)
		x := matrixLeft + i*cellWidth
		y := matrixTop + i*cellHeight
		if i == 0 || rank != edgeRank(layout.positions[names[i-1]], layout) {
			fmt.Fprintf(&b, "<text class=\"depth\" x=\"%d\" y=\"%d\">D%d</text>\n", x+2, 105, rank)
			if i > 0 {
				fmt.Fprintf(&b, "<path class=\"separator\" d=\"M%d %d V%d M%d %d H%d\"/>\n",
					x, matrixTop-4, height-24, left, y, width-24)
			}
		}
		fmt.Fprintf(&b, "<text class=\"column\" transform=\"translate(%d %d) rotate(-55)\" text-anchor=\"start\"><title>%s</title>%s</text>\n",
			x+cellWidth/2, matrixTop-8, html.EscapeString(name), html.EscapeString(labels[name]))
		fmt.Fprintf(&b, "<rect class=\"row-marker\" data-package=\"%s\" x=\"%d\" y=\"%d\" width=\"5\" height=\"5\" rx=\"1\"/>\n",
			html.EscapeString(name), matrixLeft-7, y+9)
		fmt.Fprintf(&b, "<text class=\"row-label\" x=\"%d\" y=\"%d\" text-anchor=\"end\">%s</text>\n",
			matrixLeft-12, y+16, html.EscapeString(name))
	}

	for fromIndex, from := range names {
		for toIndex, to := range names {
			x := matrixLeft + toIndex*cellWidth
			y := matrixTop + fromIndex*cellHeight
			fmt.Fprintf(&b, "<rect class=\"grid\" x=\"%d\" y=\"%d\" width=\"%d\" height=\"%d\"/>\n", x, y, cellWidth, cellHeight)
			kinds := pairs[from+">"+to]
			if len(kinds) == 0 {
				continue
			}
			pair := from + ">" + to
			fmt.Fprintf(&b, "<g class=\"cell\" data-edge=\"%s\" data-from=\"%s\" data-to=\"%s\" data-kinds=\"%s\"><title>%s → %s: %s</title>\n",
				html.EscapeString(pair), html.EscapeString(from), html.EscapeString(to),
				html.EscapeString(strings.Join(kinds, ",")),
				html.EscapeString(from), html.EscapeString(to), html.EscapeString(strings.Join(kinds, ", ")))
			fmt.Fprintf(&b, "<rect class=\"cell-bg\" x=\"%d\" y=\"%d\" width=\"%d\" height=\"%d\" rx=\"3\"/>\n",
				x+2, y+2, cellWidth-4, cellHeight-4)
			innerWidth := float64(cellWidth-8) / float64(len(kinds))
			for index, kind := range kinds {
				segmentX := float64(x+4) + float64(index)*innerWidth
				fmt.Fprintf(&b, "<rect class=\"%s\" x=\"%.2f\" y=\"%d\" width=\"%.2f\" height=\"%d\" rx=\"1\"/>\n",
					edgeKindClass(kind), segmentX, y+4, innerWidth, cellHeight-8)
			}
			b.WriteString("</g>\n")
		}
	}
	b.WriteString("</svg>\n")
	return []byte(b.String())
}
