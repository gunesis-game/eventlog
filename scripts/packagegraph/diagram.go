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

type routedEdge struct {
	pair      string
	from, to  string
	fromPoint graphPoint
	toPoint   graphPoint
	track     int
	long      bool
}

func edgeRank(point graphPoint, layout graphLayout) int {
	return (point.x - 58) / (layout.nodeWidth + layout.gapX)
}

func portOffset(index, count, span int) int {
	if count <= 1 {
		return span / 2
	}
	return 5 + index*(span-10)/(count-1)
}

func routeEdges(g *graph, layout graphLayout, pairs map[string][]string) []routedEdge {
	byGap := map[int][]string{}
	var longPairs []string
	for pair := range pairs {
		from, to, _ := strings.Cut(pair, ">")
		a, b := layout.positions[from], layout.positions[to]
		if edgeRank(b, layout)-edgeRank(a, layout) != 1 {
			longPairs = append(longPairs, pair)
		} else {
			byGap[edgeRank(a, layout)] = append(byGap[edgeRank(a, layout)], pair)
		}
	}
	var routed []routedEdge
	for _, keys := range byGap {
		sort.Slice(keys, func(i, j int) bool {
			a1, b1, _ := strings.Cut(keys[i], ">")
			a2, b2, _ := strings.Cut(keys[j], ">")
			p1, q1 := layout.positions[a1], layout.positions[b1]
			p2, q2 := layout.positions[a2], layout.positions[b2]
			if p1.y != p2.y {
				return p1.y < p2.y
			}
			if q1.y != q2.y {
				return q1.y < q2.y
			}
			return keys[i] < keys[j]
		})
		outgoing, incoming := map[string][]string{}, map[string][]string{}
		for _, pair := range keys {
			from, to, _ := strings.Cut(pair, ">")
			outgoing[from] = append(outgoing[from], pair)
			incoming[to] = append(incoming[to], pair)
		}
		for name := range outgoing {
			sort.Slice(outgoing[name], func(i, j int) bool {
				_, a, _ := strings.Cut(outgoing[name][i], ">")
				_, b, _ := strings.Cut(outgoing[name][j], ">")
				pa, pb := layout.positions[a], layout.positions[b]
				if pa.y != pb.y {
					return pa.y < pb.y
				}
				return a < b
			})
		}
		for name := range incoming {
			sort.Slice(incoming[name], func(i, j int) bool {
				a, _, _ := strings.Cut(incoming[name][i], ">")
				b, _, _ := strings.Cut(incoming[name][j], ">")
				pa, pb := layout.positions[a], layout.positions[b]
				if pa.y != pb.y {
					return pa.y < pb.y
				}
				return a < b
			})
		}
		for lane, pair := range keys {
			from, to, _ := strings.Cut(pair, ">")
			a, b := layout.positions[from], layout.positions[to]
			sourceIndex, targetIndex := slices.Index(outgoing[from], pair), slices.Index(incoming[to], pair)
			sx := a.x + layout.nodeWidth
			tx := b.x
			sy := a.y + portOffset(sourceIndex, len(outgoing[from]), layout.nodeHeight)
			ty := b.y + portOffset(targetIndex, len(incoming[to]), layout.nodeHeight)
			trackX := a.x + layout.nodeWidth + (lane+1)*layout.gapX/(len(keys)+1)
			routed = append(routed, routedEdge{pair: pair, from: from, to: to, fromPoint: graphPoint{sx, sy}, toPoint: graphPoint{tx, ty}, track: trackX})
		}
	}
	sort.Slice(longPairs, func(i, j int) bool {
		a, b, _ := strings.Cut(longPairs[i], ">")
		c, d, _ := strings.Cut(longPairs[j], ">")
		pa, pb := layout.positions[a], layout.positions[c]
		if pa.y != pb.y {
			return pa.y < pb.y
		}
		qa, qb := layout.positions[b], layout.positions[d]
		if qa.y != qb.y {
			return qa.y < qb.y
		}
		return longPairs[i] < longPairs[j]
	})
	longOut, longIn := map[string][]string{}, map[string][]string{}
	for _, pair := range longPairs {
		from, to, _ := strings.Cut(pair, ">")
		longOut[from] = append(longOut[from], pair)
		longIn[to] = append(longIn[to], pair)
	}
	for name := range longOut {
		sort.Slice(longOut[name], func(i, j int) bool {
			_, a, _ := strings.Cut(longOut[name][i], ">")
			_, b, _ := strings.Cut(longOut[name][j], ">")
			return layout.positions[a].y < layout.positions[b].y
		})
	}
	for name := range longIn {
		sort.Slice(longIn[name], func(i, j int) bool {
			a, _, _ := strings.Cut(longIn[name][i], ">")
			b, _, _ := strings.Cut(longIn[name][j], ">")
			return layout.positions[a].y < layout.positions[b].y
		})
	}
	for lane, pair := range longPairs {
		from, to, _ := strings.Cut(pair, ">")
		a, b := layout.positions[from], layout.positions[to]
		sourceIndex, targetIndex := slices.Index(longOut[from], pair), slices.Index(longIn[to], pair)
		sx := a.x + portOffset(sourceIndex, len(longOut[from]), layout.nodeWidth)
		tx := b.x + portOffset(targetIndex, len(longIn[to]), layout.nodeWidth)
		routed = append(routed, routedEdge{
			pair:      pair,
			from:      from,
			to:        to,
			fromPoint: graphPoint{sx, a.y},
			toPoint:   graphPoint{tx, b.y},
			track:     64 + lane*10,
			long:      true,
		})
	}
	sort.Slice(routed, func(i, j int) bool { return routed[i].pair < routed[j].pair })
	return routed
}

func renderDiagram(g *graph) []byte {
	pairs := g.pairs()
	names := sortedKeys(g.nodes())
	layout := layoutGraph(g)
	var b strings.Builder
	fmt.Fprintf(&b, "<svg xmlns=\"http://www.w3.org/2000/svg\" width=\"100%%\" height=\"auto\" viewBox=\"0 0 %d %d\">\n", layout.width, layout.height)
	b.WriteString("<title>Package dependency graph generated from source</title><defs><marker id=\"arrow\" markerWidth=\"8\" markerHeight=\"8\" refX=\"7\" refY=\"4\" orient=\"auto\"><path d=\"M0 0 L8 4 L0 8 z\" fill=\"#777\"/></marker></defs>\n")
	b.WriteString("<style>svg{max-width:100%;height:auto}text{font-family:system-ui,sans-serif;fill:#242424}.node{fill:#f3f1ec;stroke:#777;stroke-width:1.2}.node.cyclic{stroke:#c65b48;stroke-width:2.4}.edge{fill:none;stroke:#777;stroke-width:1;opacity:.16;marker-end:url(#arrow);stroke-linejoin:round;transition:opacity .12s,stroke-width .12s}.edge:hover{opacity:.95;stroke-width:2.2}.rank{font-size:11px;fill:#888}.name{font-size:13px;font-weight:600}@media(prefers-color-scheme:dark){text{fill:#eee}.node{fill:#353432;stroke:#aaa}.node.cyclic{stroke:#ff927d}.edge{stroke:#aaa}.rank{fill:#aaa}}</style>\n")
	b.WriteString("<text x=\"20\" y=\"28\" font-size=\"18\" font-weight=\"bold\">Package dependency hierarchy</text>\n")
	maxRank := 0
	for _, p := range layout.positions {
		rank := edgeRank(p, layout)
		if rank > maxRank {
			maxRank = rank
		}
	}
	for rank := 0; rank <= maxRank; rank++ {
		x := 58 + rank*(layout.nodeWidth+layout.gapX)
		fmt.Fprintf(&b, "<text class=\"rank\" x=\"%d\" y=\"48\">DEPTH %d</text>\n", x, rank)
	}
	for _, edge := range routeEdges(g, layout, pairs) {
		var path string
		if edge.long {
			path = fmt.Sprintf("M%d %d V%d H%d V%d", edge.fromPoint.x, edge.fromPoint.y, edge.track, edge.toPoint.x, edge.toPoint.y)
		} else {
			path = fmt.Sprintf("M%d %d H%d V%d H%d", edge.fromPoint.x, edge.fromPoint.y, edge.track, edge.toPoint.y, edge.toPoint.x)
		}
		from, to, _ := strings.Cut(edge.pair, ">")
		description := from + " → " + to + ": " + strings.Join(pairs[edge.pair], ", ")
		fmt.Fprintf(&b, "<path class=\"edge\" data-edge=\"%s\" data-from=\"%s\" data-to=\"%s\" data-kinds=\"%s\" d=\"%s\"><title>%s</title></path>\n", html.EscapeString(edge.pair), html.EscapeString(from), html.EscapeString(to), strings.Join(pairs[edge.pair], ","), path, html.EscapeString(description))
	}
	for _, name := range names {
		p := layout.positions[name]
		class := "node"
		if layout.cyclic[name] {
			class += " cyclic"
		}
		fmt.Fprintf(&b, "<rect class=\"%s\" data-package=\"%s\" x=\"%d\" y=\"%d\" width=\"%d\" height=\"%d\" rx=\"7\"><title>%s</title></rect>\n", class, html.EscapeString(name), p.x, p.y, layout.nodeWidth, layout.nodeHeight, html.EscapeString(name))
		fmt.Fprintf(&b, "<text class=\"name\" x=\"%d\" y=\"%d\">%s</text>\n", p.x+12, p.y+26, html.EscapeString(name))
	}
	b.WriteString("</svg>\n")
	return []byte(b.String())
}
