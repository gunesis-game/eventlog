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
	const nodeWidth, nodeHeight, gapX, gapY = 240, 42, 80, 68
	columns := 3
	rows := (len(names) + columns - 1) / columns
	width := columns*nodeWidth + (columns-1)*gapX + 40
	height := rows*(nodeHeight+gapY) + 70
	positions := map[string][2]int{}
	for i, name := range names {
		col, row := i%columns, i/columns
		positions[name] = [2]int{20 + col*(nodeWidth+gapX), 50 + row*(nodeHeight+gapY)}
	}
	var b strings.Builder
	fmt.Fprintf(&b, "<svg xmlns=\"http://www.w3.org/2000/svg\" width=\"%d\" height=\"%d\" viewBox=\"0 0 %d %d\">\n", width, height, width, height)
	b.WriteString("<title>Package dependency graph generated from source</title><defs><marker id=\"arrow\" markerWidth=\"8\" markerHeight=\"8\" refX=\"7\" refY=\"4\" orient=\"auto\"><path d=\"M0 0 L8 4 L0 8 z\" fill=\"#777\"/></marker></defs>\n")
	b.WriteString("<style>text{font-family:system-ui,sans-serif;fill:#242424}.node{fill:#f3f1ec;stroke:#777;stroke-width:1.2}.edge{fill:none;stroke:#777;stroke-width:1.1;marker-end:url(#arrow)}.label{font-size:11px;fill:#555}.name{font-size:13px;font-weight:600}@media(prefers-color-scheme:dark){text{fill:#eee}.node{fill:#353432;stroke:#aaa}.edge{stroke:#aaa}.label{fill:#bbb}}</style>\n")
	b.WriteString("<text x=\"20\" y=\"28\" font-size=\"18\" font-weight=\"bold\">Package dependency graph</text>\n")
	edgeKeys := make([]string, 0, len(pairs))
	for pair := range pairs {
		edgeKeys = append(edgeKeys, pair)
	}
	sort.Strings(edgeKeys)
	for _, pair := range edgeKeys {
		from, to, _ := strings.Cut(pair, ">")
		a, c := positions[from], positions[to]
		x1, y1 := a[0]+nodeWidth/2, a[1]+nodeHeight/2
		x2, y2 := c[0]+nodeWidth/2, c[1]+nodeHeight/2
		fmt.Fprintf(&b, "<path class=\"edge\" data-edge=\"%s\" data-kinds=\"%s\" d=\"M%d %d L%d %d\"/>\n", html.EscapeString(pair), strings.Join(pairs[pair], ","), x1, y1, x2, y2)
		fmt.Fprintf(&b, "<text class=\"label\" x=\"%d\" y=\"%d\" text-anchor=\"middle\">%s</text>\n", (x1+x2)/2, (y1+y2)/2-4, html.EscapeString(strings.Join(pairs[pair], ", ")))
	}
	for _, name := range names {
		p := positions[name]
		fmt.Fprintf(&b, "<rect class=\"node\" data-package=\"%s\" x=\"%d\" y=\"%d\" width=\"%d\" height=\"%d\" rx=\"6\"/>\n", html.EscapeString(name), p[0], p[1], nodeWidth, nodeHeight)
		fmt.Fprintf(&b, "<text class=\"name\" x=\"%d\" y=\"%d\">%s</text>\n", p[0]+12, p[1]+26, html.EscapeString(name))
	}
	b.WriteString("</svg>\n")
	return []byte(b.String())
}
