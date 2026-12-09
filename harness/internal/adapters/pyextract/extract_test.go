package pyextract

import (
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/Wihrt/mise/harness/internal/domain/diagram"
)

func extract(t *testing.T) diagram.Extraction {
	t.Helper()
	got, err := New().Extract("testdata")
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

func TestPythonImportsIncludingRelativeAndTypeChecking(t *testing.T) {
	got := extract(t)
	want := []string{
		"app", "app.domain", "app.domain.base", "app.domain.item", "app.domain.order",
		"app.domain.other", "app.domain.price", "app.service",
	}
	if have := sorted(got.Diagram.Nodes[diagram.Packages]); !reflect.DeepEqual(have, want) {
		t.Errorf("package nodes = %v, want %v", have, want)
	}
	const d = "app.domain."
	wantEdges := map[diagram.Edge]bool{
		{From: "app.service", To: d + "order", Kind: diagram.Dep}: true, // from app.domain import order
		{From: d + "order", To: d + "item", Kind: diagram.Dep}:    true, // from . import item
		{From: d + "order", To: d + "base", Kind: diagram.Dep}:    true, // relative
		{From: d + "order", To: d + "price", Kind: diagram.Dep}:   true,
		{From: d + "order", To: d + "other", Kind: diagram.Dep}:   true, // TYPE_CHECKING
	}
	if have := got.Diagram.Edges[diagram.Packages]; !reflect.DeepEqual(have, wantEdges) {
		t.Errorf("edges = %v, want %v", have, wantEdges)
	}
	if f := got.Files["app.domain.order"]; !reflect.DeepEqual(f, []string{"src/app/domain/order.py"}) {
		t.Errorf("files = %v", f)
	}
}

func TestPythonInheritance(t *testing.T) {
	got := extract(t).Diagram.Edges[diagram.Domain]
	e := diagram.Edge{From: "app.domain.order.Order", To: "app.domain.base.Entity", Kind: diagram.Inherit}
	if !got[e] {
		t.Errorf("edges = %v, want %v", got, e)
	}
}

func TestPythonAnnotations(t *testing.T) {
	got := extract(t).Diagram.Edges[diagram.Domain]
	const o = "app.domain.order.Order"
	want := map[diagram.Edge]bool{
		{From: o, To: "app.domain.base.Entity", Kind: diagram.Inherit}: true,
		{From: o, To: "app.domain.price.Price", Kind: diagram.Dep}:     true, // plain, Optional, string
		{From: o, To: "app.domain.item.Item", Kind: diagram.Dep}:       true, // | None and list
		{From: o, To: "app.domain.other.Other", Kind: diagram.Dep}:     true, // dict
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("edges = %v, want %v", got, want)
	}
}

func TestPrivateClassesAbsent(t *testing.T) {
	got := extract(t)
	want := []string{
		"app.domain.base.Entity", "app.domain.item.Item", "app.domain.order.Order",
		"app.domain.other.Other", "app.domain.price.Price",
	}
	if have := sorted(got.Diagram.Nodes[diagram.Domain]); !reflect.DeepEqual(have, want) {
		t.Errorf("domain nodes = %v, want %v", have, want)
	}
	if f := got.Files["app.domain.price.Price"]; !reflect.DeepEqual(f, []string{"src/app/domain/price.py"}) {
		t.Errorf("files = %v", f)
	}
}

func TestPythonMissingIsError(t *testing.T) {
	t.Setenv("PATH", "")
	if _, err := New().Extract("testdata"); err == nil {
		t.Error("want an error without mise")
	}
}

func TestScriptFailureCarriesStderr(t *testing.T) {
	_, err := New().Extract("testdata/broken")
	if err == nil || !strings.Contains(err.Error(), "SyntaxError") {
		t.Errorf("err = %v, want one carrying the script's stderr", err)
	}
}
