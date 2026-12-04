package diagram

import (
	"reflect"
	"testing"
)

func dep(from, to string) Edge { return Edge{From: from, To: to, Kind: Dep} }

func scopeOfAll(ds ...Diagram) Scope {
	s := Scope{Nodes: map[View]map[string]bool{Packages: {}, Domain: {}}}
	for _, d := range ds {
		for _, v := range views {
			for n := range d.Nodes[v] {
				s.Nodes[v][n] = true
			}
		}
	}
	return s
}

func pkgDiagram(edges ...Edge) Diagram {
	d := New()
	for _, e := range edges {
		d.AddEdge(Packages, e)
	}
	return d
}

func TestIdentical(t *testing.T) {
	d := pkgDiagram(dep("a", "b"))
	if gaps := Compare(d, d, scopeOfAll(d)); len(gaps) != 0 {
		t.Errorf("gaps = %v", gaps)
	}
}

func TestMissingNode(t *testing.T) {
	want, got := pkgDiagram(dep("a", "b")), New()
	got.AddNode(Packages, "a")
	gaps := Compare(want, got, scopeOfAll(want))
	var lines []string
	for _, g := range gaps {
		lines = append(lines, g.String())
	}
	want2 := []string{"MISSING edge packages a --> b", "MISSING node packages b"}
	if !reflect.DeepEqual(lines, want2) {
		t.Errorf("gaps = %v, want %v", lines, want2)
	}
}

func TestExtraNodeAndEdge(t *testing.T) {
	want, got := New(), pkgDiagram(dep("a", "b"))
	want.AddNode(Packages, "a")
	want.AddNode(Packages, "b")
	d := New()
	d.AddEdge(Domain, Edge{From: "Child", To: "Base", Kind: Inherit})
	gaps := Compare(want, got, scopeOfAll(got))
	if len(gaps) != 1 || gaps[0].String() != "EXTRA edge packages a --> b" {
		t.Errorf("gaps = %v", gaps)
	}
	gaps = Compare(New(), d, scopeOfAll(d))
	var lines []string
	for _, g := range gaps {
		lines = append(lines, g.String())
	}
	exp := []string{"EXTRA edge domain Base <|-- Child", "EXTRA node domain Base", "EXTRA node domain Child"}
	if !reflect.DeepEqual(lines, exp) {
		t.Errorf("gaps = %v, want %v", lines, exp)
	}
}

func TestOutOfScopeIgnored(t *testing.T) {
	got := pkgDiagram(dep("a", "b"))
	want := New()
	if gaps := Compare(want, got, scopeOfAll(want)); len(gaps) != 0 {
		t.Errorf("gaps = %v", gaps)
	}
}

func TestEdgeWithOneEndOutOfScopeIgnored(t *testing.T) {
	got := pkgDiagram(dep("a", "b"))
	s := scopeOfAll(New())
	s.Nodes[Packages]["a"] = true
	if gaps := Compare(New(), got, s); len(gaps) != 1 || gaps[0].String() != "EXTRA node packages a" {
		t.Errorf("gaps = %v", gaps)
	}
}

func TestGapsAreSorted(t *testing.T) {
	want := New()
	want.AddNode(Domain, "z")
	want.AddNode(Packages, "b")
	want.AddNode(Packages, "a")
	got := New()
	gaps := Compare(want, got, scopeOfAll(want))
	var lines []string
	for _, g := range gaps {
		lines = append(lines, g.String())
	}
	exp := []string{"MISSING node domain z", "MISSING node packages a", "MISSING node packages b"}
	if !reflect.DeepEqual(lines, exp) {
		t.Errorf("gaps = %v, want %v", lines, exp)
	}
}

func TestScopeOf(t *testing.T) {
	spec := New()
	spec.AddNode(Packages, "named")
	spec.AddNode(Domain, "named.T")
	got := Extraction{Diagram: New(), Files: map[string][]string{
		"touched": {"x/a.go", "x/b.go"}, "touched.T": {"x/b.go"}, "quiet": {"y/c.go"}, "quiet.T": {"y/c.go"},
	}}
	for _, n := range []string{"touched", "quiet"} {
		got.Diagram.AddNode(Packages, n)
		got.Diagram.AddNode(Domain, n+".T")
	}
	s := ScopeOf(spec, got, []string{"x/b.go"})
	wantPk := map[string]bool{"named": true, "touched": true}
	wantDom := map[string]bool{"named.T": true, "touched.T": true}
	if !reflect.DeepEqual(s.Nodes[Packages], wantPk) || !reflect.DeepEqual(s.Nodes[Domain], wantDom) {
		t.Errorf("scope = %v", s.Nodes)
	}
}

func TestRestrict(t *testing.T) {
	d := pkgDiagram(dep("a", "b"), dep("a", "c"))
	s := scopeOfAll(New())
	s.Nodes[Packages]["a"], s.Nodes[Packages]["b"] = true, true
	r := Restrict(d, s)
	if len(r.Nodes[Packages]) != 2 || len(r.Edges[Packages]) != 1 || !r.Edges[Packages][dep("a", "b")] {
		t.Errorf("restricted = %+v", r)
	}
}
