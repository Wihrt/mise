package diagram

// Extraction is the diagram read from code, and the files that declare each node.
type Extraction struct {
	Diagram Diagram
	// Files maps a node key to the files, relative to the repository, that declare it.
	Files map[string][]string
}

// Scope holds, per view, the nodes a comparison covers.
type Scope struct {
	Nodes map[View]map[string]bool
}

var views = []View{Packages, Domain}

// ScopeOf is the nodes the spec names plus the nodes of the code declared in a changed file.
func ScopeOf(spec Diagram, got Extraction, changed []string) Scope {
	touched := map[string]bool{}
	for _, f := range changed {
		touched[f] = true
	}
	s := Scope{Nodes: map[View]map[string]bool{Packages: {}, Domain: {}}}
	for _, v := range views {
		for n := range spec.Nodes[v] {
			s.Nodes[v][n] = true
		}
		for n := range got.Diagram.Nodes[v] {
			for _, f := range got.Files[n] {
				if touched[f] {
					s.Nodes[v][n] = true
				}
			}
		}
	}
	return s
}

// Restrict keeps the nodes of d in the scope, and the edges whose two ends are in it.
func Restrict(d Diagram, s Scope) Diagram {
	out := New()
	for _, v := range views {
		for n := range d.Nodes[v] {
			if s.Nodes[v][n] {
				out.AddNode(v, n)
			}
		}
		for e := range d.Edges[v] {
			if s.Nodes[v][e.From] && s.Nodes[v][e.To] {
				out.AddEdge(v, e)
			}
		}
	}
	return out
}
