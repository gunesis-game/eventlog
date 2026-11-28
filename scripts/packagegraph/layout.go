// docs/code/scripts.md#layoutgo

package main

import (
	"math"
	"sort"
	"strings"
)

type graphPoint struct {
	x, y int
}

type graphLayout struct {
	positions map[string]graphPoint
	cyclic    map[string]bool
	width     int
	height    int
	gapX      int
	nodeWidth int
	nodeHeight int
}

type graphComponent struct {
	nodes    []string
	incoming map[int]bool
	outgoing map[int]bool
	rank     int
}

func layoutGraph(g *graph) graphLayout {
	names := sortedKeys(g.nodes())
	adjacency := map[string][]string{}
	for pair := range g.pairs() {
		from, to, _ := strings.Cut(pair, ">")
		adjacency[from] = append(adjacency[from], to)
	}
	for name := range adjacency {
		sort.Strings(adjacency[name])
	}
	components := stronglyConnected(names, adjacency)
	componentOf := map[string]int{}
	cyclic := map[string]bool{}
	for i, members := range components {
		for _, name := range members {
			componentOf[name] = i
			if len(members) > 1 || contains(adjacency[name], name) {
				cyclic[name] = true
			}
		}
	}
	nodes := make([]graphComponent, len(components))
	for i, members := range components {
		nodes[i] = graphComponent{nodes: members, incoming: map[int]bool{}, outgoing: map[int]bool{}}
	}
	for from, targets := range adjacency {
		a := componentOf[from]
		for _, to := range targets {
			b := componentOf[to]
			if a != b {
				nodes[a].outgoing[b] = true
				nodes[b].incoming[a] = true
			}
		}
	}
	indegree := make([]int, len(nodes))
	ready := make([]int, 0, len(nodes))
	for i := range nodes {
		indegree[i] = len(nodes[i].incoming)
		if indegree[i] == 0 {
			ready = append(ready, i)
		}
	}
	sortComponents(ready, nodes)
	for len(ready) > 0 {
		current := ready[0]
		ready = ready[1:]
		next := make([]int, 0, len(nodes[current].outgoing))
		for target := range nodes[current].outgoing {
			next = append(next, target)
		}
		sortComponents(next, nodes)
		for _, target := range next {
			if nodes[target].rank < nodes[current].rank+1 {
				nodes[target].rank = nodes[current].rank + 1
			}
			indegree[target]--
			if indegree[target] == 0 {
				ready = append(ready, target)
				sortComponents(ready, nodes)
			}
		}
	}
	orders := map[int][]int{}
	for i := range nodes {
		orders[nodes[i].rank] = append(orders[nodes[i].rank], i)
	}
	maxRank := 0
	for rank := range orders {
		if rank > maxRank {
			maxRank = rank
		}
	}
	for rank := 0; rank <= maxRank; rank++ {
		sortComponents(orders[rank], nodes)
	}
	for pass := 0; pass < 8; pass++ {
		for rank := 1; rank <= maxRank; rank++ {
			reorderLayer(orders[rank], nodes, orders, rank, true)
		}
		for rank := maxRank - 1; rank >= 0; rank-- {
			reorderLayer(orders[rank], nodes, orders, rank, false)
		}
	}
	const nodeWidth, nodeHeight, gapY, margin = 280, 42, 28, 40
	// Give each edge between adjacent depths its own vertical routing lane.
	// Longer edges use reserved lanes above the nodes instead.
	adjacentCounts := map[int]int{}
	longEdgeCount := 0
	ranks := map[string]int{}
	for name, point := range map[string]graphPoint{} {
		_ = name
		_ = point
	}
	for pair := range g.pairs() {
		from, to, _ := strings.Cut(pair, ">")
		a, b := nodes[componentOf[from]].rank, nodes[componentOf[to]].rank
		ranks[from], ranks[to] = a, b
		if b-a == 1 {
			adjacentCounts[a]++
		} else if b-a > 1 {
			longEdgeCount++
		}
	}
	maxAdjacent := 0
	for _, count := range adjacentCounts {
		if count > maxAdjacent {
			maxAdjacent = count
		}
	}
	gapX := max(120, (maxAdjacent+1)*12+24)
	routeTop := 0
	if longEdgeCount > 0 {
		routeTop = 80 + longEdgeCount*10
	}
	maxHeight := 0
	for rank := 0; rank <= maxRank; rank++ {
		layer := orders[rank]
		total := len(layer)*nodeHeight + max(0, len(layer)-1)*gapY
		if total > maxHeight {
			maxHeight = total
		}
	}
	if maxHeight == 0 {
		maxHeight = nodeHeight
	}
	positions := map[string]graphPoint{}
	for rank := 0; rank <= maxRank; rank++ {
		layer := orders[rank]
		total := len(layer)*nodeHeight + max(0, len(layer)-1)*gapY
		x := 58 + rank*(nodeWidth+gapX)
		y := margin + routeTop + (maxHeight-total)/2
		for _, component := range layer {
			for _, name := range nodes[component].nodes {
				positions[name] = graphPoint{x: x, y: y}
				y += nodeHeight
			}
			y += gapY
		}
	}
	return graphLayout{
		positions: positions,
		cyclic: cyclic,
		width: 58 + (maxRank+1)*(nodeWidth+gapX) + margin,
		height: maxHeight + margin*2 + routeTop,
		gapX: gapX, nodeWidth: nodeWidth, nodeHeight: nodeHeight,
	}
}

func stronglyConnected(names []string, adjacency map[string][]string) [][]string {
	index := 0
	indices := map[string]int{}
	low := map[string]int{}
	onStack := map[string]bool{}
	var stack []string
	var components [][]string
	var visit func(string)
	visit = func(name string) {
		index++
		indices[name] = index
		low[name] = index
		stack = append(stack, name)
		onStack[name] = true
		for _, target := range adjacency[name] {
			if indices[target] == 0 {
				visit(target)
				if low[target] < low[name] {
					low[name] = low[target]
				}
			} else if onStack[target] && indices[target] < low[name] {
				low[name] = indices[target]
			}
		}
		if low[name] == indices[name] {
			var members []string
			for {
				last := stack[len(stack)-1]
				stack = stack[:len(stack)-1]
				onStack[last] = false
				members = append(members, last)
				if last == name {
					break
				}
			}
			sort.Strings(members)
			components = append(components, members)
		}
	}
	for _, name := range names {
		if indices[name] == 0 {
			visit(name)
		}
	}
	sort.Slice(components, func(i, j int) bool {
		return strings.Join(components[i], "\x00") < strings.Join(components[j], "\x00")
	})
	return components
}

func contains(values []string, value string) bool {
	for _, item := range values {
		if item == value {
			return true
		}
	}
	return false
}

func sortComponents(values []int, components []graphComponent) {
	sort.Slice(values, func(i, j int) bool {
		a, b := strings.Join(components[values[i]].nodes, "\x00"), strings.Join(components[values[j]].nodes, "\x00")
		return a < b
	})
}

func reorderLayer(layer []int, components []graphComponent, orders map[int][]int, rank int, downward bool) {
	type position struct {
		component int
		value     float64
		old       int
	}
	neighborRank := rank - 1
	if !downward {
		neighborRank = rank + 1
	}
	positions := make(map[int]float64)
	for _, component := range orders[neighborRank] {
		positions[component] = float64(len(positions))
	}
	values := make([]position, 0, len(layer))
	for old, component := range layer {
		neighbors := components[component].incoming
		if !downward {
			neighbors = components[component].outgoing
		}
		total, count := 0.0, 0
		for neighbor := range neighbors {
			if value, ok := positions[neighbor]; ok {
				total += value
				count++
			}
		}
		barycenter := float64(old)
		if count > 0 {
			barycenter = total / float64(count)
		}
		values = append(values, position{component: component, value: barycenter, old: old})
	}
	sort.SliceStable(values, func(i, j int) bool {
		if math.Abs(values[i].value-values[j].value) < 0.000001 {
			return values[i].old < values[j].old
		}
		return values[i].value < values[j].value
	})
	for i, value := range values {
		layer[i] = value.component
	}
}
