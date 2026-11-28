// docs/code/scripts.md#diagramgo

package main

import (
	"fmt"
	"os"
	"regexp"
	"slices"
	"sort"
	"strings"
)

var edgeAttribute = regexp.MustCompile(`<[^>]*\bdata-edge="([^"]+)"[^>]*>`)
var kindsAttribute = regexp.MustCompile(`\bdata-kinds="([^"]*)"`)
var plannedAttribute = regexp.MustCompile(`\bdata-planned="true"`)

type drawnEdges struct {
	kinds   map[string][]string
	planned map[string]bool
}

func readDiagram(path string) (drawnEdges, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return drawnEdges{}, err
	}
	drawn := drawnEdges{kinds: map[string][]string{}, planned: map[string]bool{}}
	for _, match := range edgeAttribute.FindAllStringSubmatch(string(raw), -1) {
		pair := match[1]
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

func compareDiagram(computed map[string][]string, drawn drawnEdges) []string {
	var problems []string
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
