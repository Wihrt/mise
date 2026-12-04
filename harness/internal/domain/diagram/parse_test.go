package diagram

import (
	"errors"
	"strings"
	"testing"
)

func spec(blocks ...string) string {
	s := "# T\n## Diagramme\n"
	for _, b := range blocks {
		s += "```mermaid\n" + b + "\n```\n"
	}
	return s
}

func TestNoSection(t *testing.T) {
	if _, err := ParseSpec("# T\n## Intention\n"); !errors.Is(err, ErrNoSection) {
		t.Fatalf("err = %v", err)
	}
}

func TestFlowchartWithLabels(t *testing.T) {
	d, err := ParseSpec(spec("flowchart LR\n  o[\"internal/domain/order\"] --> p[\"internal/domain/price\"]\n  o"))
	if err != nil {
		t.Fatal(err)
	}
	e := Edge{From: "internal/domain/order", To: "internal/domain/price", Kind: Dep}
	if !d.Edges[Packages][e] || len(d.Edges[Packages]) != 1 || len(d.Nodes[Packages]) != 2 {
		t.Fatalf("diagram = %+v", d)
	}
	if len(d.Edges[Domain])+len(d.Nodes[Domain]) != 0 {
		t.Fatalf("domain not empty: %+v", d)
	}
}

func TestFlowchartLabelAppliesToEveryUse(t *testing.T) {
	d, err := ParseSpec(spec("graph TD\n  a --> b\n  a[\"x\"]\n  b"))
	if err != nil {
		t.Fatal(err)
	}
	if !d.Edges[Packages][Edge{From: "x", To: "b", Kind: Dep}] || len(d.Nodes[Packages]) != 2 {
		t.Fatalf("diagram = %+v", d)
	}
}

func TestClassDiagramInherit(t *testing.T) {
	d, err := ParseSpec(spec("classDiagram\n  Base <|-- Child\n  A --> B"))
	if err != nil {
		t.Fatal(err)
	}
	if !d.Edges[Domain][Edge{From: "Child", To: "Base", Kind: Inherit}] ||
		!d.Edges[Domain][Edge{From: "A", To: "B", Kind: Dep}] || len(d.Nodes[Domain]) != 4 {
		t.Fatalf("diagram = %+v", d)
	}
}

func TestClassBodyIgnored(t *testing.T) {
	d, err := ParseSpec(spec("classDiagram\n  class X {\n    +id string\n  }\n  class Y"))
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Nodes[Domain]) != 2 || !d.Nodes[Domain]["X"] || !d.Nodes[Domain]["Y"] {
		t.Fatalf("diagram = %+v", d)
	}
}

func TestBlocksOutsideSectionIgnored(t *testing.T) {
	md := "## Alternatives\n```mermaid\nnot mermaid\n```\n## Diagramme\n```mermaid\nflowchart LR\n  a\n```\n## Suite\n```mermaid\nzzz\n```\n"
	d, err := ParseSpec(md)
	if err != nil || !d.Nodes[Packages]["a"] {
		t.Fatalf("d = %+v, err = %v", d, err)
	}
}

func TestTextOutsideBlockIgnored(t *testing.T) {
	if _, err := ParseSpec("## Diagramme\nsome text\n```go\nx\n```\n"); err != nil {
		t.Fatal(err)
	}
}

func TestBlocksUnion(t *testing.T) {
	d, err := ParseSpec(spec("flowchart LR\n a --> b", "flowchart LR\n c"))
	if err != nil || len(d.Nodes[Packages]) != 3 {
		t.Fatalf("d = %+v, err = %v", d, err)
	}
}

func TestUnsupportedLine(t *testing.T) {
	for _, b := range []string{
		"flowchart LR\n  A -.-> B",
		"classDiagram\n  A -.-> B",
		"sequenceDiagram\n  A->>B: hi",
		"flowchart LR\n  class X",
	} {
		_, err := ParseSpec(spec(b))
		var le *LineError
		if !errors.As(err, &le) || !strings.Contains(err.Error(), le.Line) {
			t.Fatalf("%q: err = %v", b, err)
		}
	}
	_, err := ParseSpec(spec("flowchart LR\n  A -.-> B"))
	var le *LineError
	if !errors.As(err, &le) || le.Line != "A -.-> B" || err.Error() != "unsupported mermaid line: A -.-> B" {
		t.Fatalf("err = %v", err)
	}
}

func TestConflictingLabels(t *testing.T) {
	if _, err := ParseSpec(spec("flowchart LR\n a[\"x\"]\n a[\"y\"]")); err == nil {
		t.Fatal("no error")
	}
	if _, err := ParseSpec(spec("flowchart LR\n a[\"x\"] --> b\n a[\"x\"]")); err != nil {
		t.Fatal(err)
	}
}

func TestClassLabelKeysDomainNode(t *testing.T) {
	d, err := ParseSpec(spec("classDiagram\n class Order[\"internal/domain/order.Order\"]\n class Item {\n +id string\n }\n Order --> Item"))
	if err != nil {
		t.Fatal(err)
	}
	const order = "internal/domain/order.Order"
	if !d.Nodes[Domain][order] || !d.Nodes[Domain]["Item"] || len(d.Nodes[Domain]) != 2 {
		t.Errorf("nodes = %v", d.Nodes[Domain])
	}
	if !d.Edges[Domain][Edge{From: order, To: "Item", Kind: Dep}] {
		t.Errorf("edges = %v", d.Edges[Domain])
	}
}

func TestConflictingClassLabels(t *testing.T) {
	if _, err := ParseSpec(spec("classDiagram\n class A[\"x.A\"]\n class A[\"y.A\"]")); err == nil {
		t.Fatal("no error")
	}
}

func TestCommentsIgnored(t *testing.T) {
	d, err := ParseSpec(spec("%% first\nflowchart LR\n%% inside\n a --> b"))
	if err != nil {
		t.Fatal(err)
	}
	if !d.Edges[Packages][Edge{From: "a", To: "b", Kind: Dep}] {
		t.Errorf("edges = %v", d.Edges[Packages])
	}
}
