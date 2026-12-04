package diagram

import (
	"reflect"
	"testing"
)

func TestMergeUnitesNodesEdgesAndFiles(t *testing.T) {
	a := New()
	a.AddEdge(Packages, Edge{From: "x", To: "y", Kind: Dep})
	a.AddNode(Domain, "x.T")
	b := New()
	b.AddEdge(Packages, Edge{From: "y", To: "z", Kind: Dep})
	b.AddEdge(Domain, Edge{From: "p.C", To: "p.P", Kind: Inherit})
	got := Extraction{Diagram: a, Files: map[string][]string{"x": {"x/a.go"}, "y": {"y/a.go"}}}.
		Merge(Extraction{Diagram: b, Files: map[string][]string{"y": {"y/a.go", "y/b.py"}, "z": {"z/c.py"}}})

	want := New()
	want.AddEdge(Packages, Edge{From: "x", To: "y", Kind: Dep})
	want.AddEdge(Packages, Edge{From: "y", To: "z", Kind: Dep})
	want.AddNode(Domain, "x.T")
	want.AddEdge(Domain, Edge{From: "p.C", To: "p.P", Kind: Inherit})
	if !reflect.DeepEqual(got.Diagram, want) {
		t.Errorf("diagram = %v, want %v", got.Diagram, want)
	}
	wantFiles := map[string][]string{"x": {"x/a.go"}, "y": {"y/a.go", "y/b.py"}, "z": {"z/c.py"}}
	if !reflect.DeepEqual(got.Files, wantFiles) {
		t.Errorf("files = %v, want %v", got.Files, wantFiles)
	}
}
