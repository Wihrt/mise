// Package diagram models the change diagrams of a spec and of the code: packages and
// domain types with their relations.
package diagram

// View is one of the two diagrams compared.
type View string

// The two views.
const (
	Packages View = "packages"
	Domain   View = "domain"
)

// EdgeKind is the relation an Edge carries.
type EdgeKind string

// The two relations.
const (
	Dep     EdgeKind = "-->"
	Inherit EdgeKind = "<|--"
)

// Edge is a relation between two nodes. For Inherit, From is the child and To the parent.
type Edge struct {
	From, To string
	Kind     EdgeKind
}

// Diagram holds the nodes and the edges of each view.
type Diagram struct {
	Nodes map[View]map[string]bool
	Edges map[View]map[Edge]bool
}

// New returns an empty diagram.
func New() Diagram {
	return Diagram{
		Nodes: map[View]map[string]bool{Packages: {}, Domain: {}},
		Edges: map[View]map[Edge]bool{Packages: {}, Domain: {}},
	}
}

// AddNode adds a node to a view.
func (d Diagram) AddNode(v View, key string) { d.Nodes[v][key] = true }

// AddEdge adds an edge and its two nodes to a view.
func (d Diagram) AddEdge(v View, e Edge) {
	d.AddNode(v, e.From)
	d.AddNode(v, e.To)
	d.Edges[v][e] = true
}
