package diagram

import (
	"cmp"
	"slices"
)

// Gap is a difference between the spec and the code: MISSING from the code or EXTRA to the spec.
type Gap struct {
	Kind string
	View View
	Node string
	Edge *Edge
}

// String is the gap as one line, e.g. "MISSING node packages internal/domain/x".
func (g Gap) String() string {
	if g.Edge != nil {
		return g.Kind + " edge " + string(g.View) + " " + edgeText(*g.Edge)
	}
	return g.Kind + " node " + string(g.View) + " " + g.Node
}

func edgeText(e Edge) string {
	if e.Kind == Inherit {
		return e.To + " " + string(e.Kind) + " " + e.From
	}
	return e.From + " " + string(e.Kind) + " " + e.To
}

// Compare lists the gaps inside the scope: nodes, and edges whose two ends are in the scope.
func Compare(want, got Diagram, s Scope) []Gap {
	w, g := Restrict(want, s), Restrict(got, s)
	var gaps []Gap
	for _, v := range views {
		for n := range w.Nodes[v] {
			if !g.Nodes[v][n] {
				gaps = append(gaps, Gap{Kind: "MISSING", View: v, Node: n})
			}
		}
		for n := range g.Nodes[v] {
			if !w.Nodes[v][n] {
				gaps = append(gaps, Gap{Kind: "EXTRA", View: v, Node: n})
			}
		}
		for e := range w.Edges[v] {
			if !g.Edges[v][e] {
				gaps = append(gaps, Gap{Kind: "MISSING", View: v, Edge: &e})
			}
		}
		for e := range g.Edges[v] {
			if !w.Edges[v][e] {
				gaps = append(gaps, Gap{Kind: "EXTRA", View: v, Edge: &e})
			}
		}
	}
	slices.SortFunc(gaps, func(a, b Gap) int { return cmp.Compare(a.String(), b.String()) })
	return gaps
}
