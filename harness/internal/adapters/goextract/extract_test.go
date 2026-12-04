package goextract

import (
	"reflect"
	"sort"
	"testing"

	"github.com/Wihrt/mise/harness/internal/domain/diagram"
)

func extract(t *testing.T) diagram.Extraction {
	t.Helper()
	got, err := New().Extract("testdata/mod")
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func sorted(set map[string]bool) []string {
	var out []string
	for k := range set {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func TestKeysAreModuleRelative(t *testing.T) {
	got := extract(t)
	want := []string{"internal/app", "internal/domain/order", "internal/domain/price"}
	if have := sorted(got.Diagram.Nodes[diagram.Packages]); !reflect.DeepEqual(have, want) {
		t.Errorf("package nodes = %v, want %v", have, want)
	}
	files := got.Files["internal/domain/order"]
	if !reflect.DeepEqual(files, []string{"internal/domain/order/order.go"}) {
		t.Errorf("files = %v", files)
	}
}

func TestImportEdges(t *testing.T) {
	got := extract(t).Diagram.Edges[diagram.Packages]
	want := map[diagram.Edge]bool{
		{From: "internal/app", To: "internal/domain/order", Kind: diagram.Dep}:          true,
		{From: "internal/domain/order", To: "internal/domain/price", Kind: diagram.Dep}: true,
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("edges = %v, want %v", got, want)
	}
}

func TestDomainNodesAreExportedStructsAndInterfaces(t *testing.T) {
	got := extract(t)
	want := []string{
		"internal/domain/order.Base", "internal/domain/order.Child", "internal/domain/order.Holder",
		"internal/domain/order.Item", "internal/domain/order.Order", "internal/domain/order.Reader",
		"internal/domain/order.Set", "internal/domain/price.Price",
	}
	if have := sorted(got.Diagram.Nodes[diagram.Domain]); !reflect.DeepEqual(have, want) {
		t.Errorf("domain nodes = %v, want %v", have, want)
	}
	if f := got.Files["internal/domain/price.Price"]; !reflect.DeepEqual(f, []string{"internal/domain/price/price.go"}) {
		t.Errorf("files = %v", f)
	}
}

func TestFieldEdges(t *testing.T) {
	got := extract(t).Diagram.Edges[diagram.Domain]
	const o = "internal/domain/order."
	want := map[diagram.Edge]bool{
		{From: o + "Order", To: o + "Item", Kind: diagram.Dep}:                     true, // map[string][]*Item and Set[Item]
		{From: o + "Order", To: "internal/domain/price.Price", Kind: diagram.Dep}:  true,
		{From: o + "Order", To: o + "Set", Kind: diagram.Dep}:                      true,
		{From: o + "Order", To: o + "Base", Kind: diagram.Dep}:                     true, // array
		{From: o + "Child", To: o + "Base", Kind: diagram.Dep}:                     true, // embedded
		{From: o + "Holder", To: "internal/domain/price.Price", Kind: diagram.Dep}: true, // alias followed
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("edges = %v, want %v", got, want)
	}
}

func TestGoListFailure(t *testing.T) {
	if _, err := New().Extract(t.TempDir()); err == nil {
		t.Error("want an error outside a module")
	}
}
