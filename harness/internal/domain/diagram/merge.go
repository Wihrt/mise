package diagram

import "slices"

// Merge returns the union of two extractions: nodes and edges of each view, and the
// files that declare each node.
func (e Extraction) Merge(o Extraction) Extraction {
	out := Extraction{Diagram: New(), Files: map[string][]string{}}
	for _, src := range []Extraction{e, o} {
		for v, nodes := range src.Diagram.Nodes {
			for n := range nodes {
				out.Diagram.AddNode(v, n)
			}
		}
		for v, edges := range src.Diagram.Edges {
			for ed := range edges {
				out.Diagram.AddEdge(v, ed)
			}
		}
		for n, files := range src.Files {
			for _, f := range files {
				if !slices.Contains(out.Files[n], f) {
					out.Files[n] = append(out.Files[n], f)
				}
			}
		}
	}
	return out
}
