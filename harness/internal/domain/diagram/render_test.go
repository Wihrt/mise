package diagram

import (
	"reflect"
	"strings"
	"testing"
)

func TestRenderRoundTrip(t *testing.T) {
	d := New()
	d.AddEdge(Packages, dep("internal/domain/order", "internal/domain/price"))
	d.AddNode(Packages, "internal/app")
	d.AddEdge(Domain, dep("internal/domain/order.Order", "internal/domain/price.Price"))
	d.AddEdge(Domain, Edge{From: "app.Child", To: "app.Base", Kind: Inherit})
	got, err := ParseSpec("## Diagramme\n" + Render(d))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, d) {
		t.Errorf("round trip = %+v, want %+v", got, d)
	}
}

func TestRenderIsSorted(t *testing.T) {
	d := New()
	d.AddEdge(Packages, dep("b", "a"))
	d.AddEdge(Packages, dep("a", "b"))
	d.AddEdge(Domain, Edge{From: "b.C", To: "a.P", Kind: Inherit})
	want := "```mermaid\nflowchart LR\n  n1[\"a\"]\n  n2[\"b\"]\n  n1 --> n2\n  n2 --> n1\n```\n" +
		"```mermaid\nclassDiagram\n  class n1[\"a.P\"]\n  class n2[\"b.C\"]\n  n1 <|-- n2\n```\n"
	if got := Render(d); got != want {
		t.Errorf("render =\n%s\nwant\n%s", got, want)
	}
	if !strings.HasPrefix(Render(New()), "```mermaid\nflowchart LR\n```\n```mermaid\nclassDiagram\n```\n") {
		t.Errorf("empty render = %q", Render(New()))
	}
}
