package diagram

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
)

// Render writes both views as Mermaid blocks, nodes and edges sorted, in the subset ParseSpec reads.
func Render(d Diagram) string {
	return renderView(d, Packages, "flowchart LR", "") + renderView(d, Domain, "classDiagram", "class ")
}

func renderView(d Diagram, v View, header, declare string) string {
	keys := make([]string, 0, len(d.Nodes[v]))
	for n := range d.Nodes[v] {
		keys = append(keys, n)
	}
	slices.Sort(keys)
	ids := map[string]string{}
	var b strings.Builder
	b.WriteString("```mermaid\n" + header + "\n")
	for i, n := range keys {
		ids[n] = fmt.Sprintf("n%d", i+1)
		fmt.Fprintf(&b, "  %s%s[%q]\n", declare, ids[n], n)
	}
	edges := make([]Edge, 0, len(d.Edges[v]))
	for e := range d.Edges[v] {
		edges = append(edges, e)
	}
	slices.SortFunc(edges, func(a, b Edge) int { return cmp.Compare(edgeText(a), edgeText(b)) })
	for _, e := range edges {
		if e.Kind == Inherit {
			fmt.Fprintf(&b, "  %s %s %s\n", ids[e.To], e.Kind, ids[e.From])
		} else {
			fmt.Fprintf(&b, "  %s %s %s\n", ids[e.From], e.Kind, ids[e.To])
		}
	}
	b.WriteString("```\n")
	return b.String()
}
