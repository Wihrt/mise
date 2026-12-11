package acceptance

import (
	"strings"
	"testing"
)

const diaFence = "```"

// diaGoRepo builds a Go module whose first commit (the base) holds the untouched packages and
// whose second commit adds the packages under change. It returns the repository and the base.
func diaGoRepo(t *testing.T) (*repo, string) {
	t.Helper()
	r := newRepo(t)
	base := r.commit(files{
		"go.mod":                     "module example.com/app\n\ngo 1.22\n",
		"internal/legacy/old/old.go": "package old\n\nfunc F() {}\n",
		"internal/domain/old/old.go": "package old\n\ntype Old struct{ N int }\n",
	}, "base")
	r.commit(files{
		"internal/domain/customer/customer.go": "package customer\n\ntype Customer struct{ Name string }\n",
		"internal/domain/order/order.go": "package order\n\nimport \"example.com/app/internal/domain/customer\"\n\n" +
			"type Order struct{ Owner *customer.Customer }\n",
		"internal/app/place/place.go": "package place\n\nimport \"example.com/app/internal/domain/order\"\n\n" +
			"func Place(o order.Order) {}\n",
	}, "change")
	return r, base
}

func diaSpec(flow, class string) string {
	return "# Spec\n\n## Diagramme\n\n" +
		diaFence + "mermaid\nflowchart LR\n" + flow + diaFence + "\n\n" +
		diaFence + "mermaid\nclassDiagram\n" + class + diaFence + "\n"
}

func diaRunGo(t *testing.T, spec string) (int, string) {
	t.Helper()
	r, base := diaGoRepo(t)
	path := t.TempDir() + "/spec.md"
	write(t, path, spec)
	return run(t, r.dir, nil, harness, "diagram", "--repo", r.dir, "--spec", path, "--base", base)
}

const diaFlowSame = `  order["internal/domain/order"]
	customer["internal/domain/customer"]
	place["internal/app/place"]
	order --> customer
	place --> order
`

const diaClassSame = `  class Order["internal/domain/order.Order"]
	class Customer["internal/domain/customer.Customer"]
	Order --> Customer
`

// diaDiffSpec names a package absent from the code and omits one import edge and one field edge.
func diaDiffSpec() string {
	flow := `  order["internal/domain/order"]
	customer["internal/domain/customer"]
	place["internal/app/place"]
	ghost["internal/domain/ghost"]
	order --> customer
`
	class := `  class Order["internal/domain/order.Order"]
	class Customer["internal/domain/customer.Customer"]
`
	return diaSpec(flow, class)
}

// gapLines returns the lines following the DIFF verdict.
func gapLines(out string) []string {
	_, after, ok := strings.Cut(out, "DIFF")
	if !ok {
		return nil
	}
	var lines []string
	for _, l := range strings.Split(after, "\n") {
		if strings.TrimSpace(l) != "" {
			lines = append(lines, l)
		}
	}
	return lines
}

func anyLine(lines []string, all ...string) bool {
	for _, l := range lines {
		ok := true
		for _, s := range all {
			if !strings.Contains(l, s) {
				ok = false
			}
		}
		if ok {
			return true
		}
	}
	return false
}

// [DIA-001]
func TestDIA001_IdenticalDiagram(t *testing.T) {
	code, out := diaRunGo(t, diaSpec(diaFlowSame, diaClassSame))
	if code != 0 {
		t.Fatalf("exit code = %d, want 0\n%s", code, out)
	}
	if !strings.Contains(out, "IDENTICAL") {
		t.Errorf("output lacks IDENTICAL:\n%s", out)
	}
	if !strings.Contains(out, diaFence+"mermaid") || !strings.Contains(out, "flowchart") || !strings.Contains(out, "classDiagram") {
		t.Errorf("output lacks the actual flowchart and classDiagram blocks:\n%s", out)
	}
}

// [DIA-002]
func TestDIA002_NamedGaps(t *testing.T) {
	code, out := diaRunGo(t, diaDiffSpec())
	if code != 1 {
		t.Fatalf("exit code = %d, want 1\n%s", code, out)
	}
	if !strings.Contains(out, "DIFF") {
		t.Fatalf("output lacks DIFF:\n%s", out)
	}
	lines := gapLines(out)
	if !anyLine(lines, "MISSING", "internal/domain/ghost") {
		t.Errorf("no line names the missing package:\n%s", out)
	}
	if !anyLine(lines, "EXTRA", "internal/app/place", "internal/domain/order") {
		t.Errorf("no line names the extra import edge:\n%s", out)
	}
	if !anyLine(lines, "EXTRA", "Order", "Customer") {
		t.Errorf("no line names the extra domain edge:\n%s", out)
	}
}

// [DIA-006]
func TestDIA006_UntouchedPackagesAreNotGaps(t *testing.T) {
	code, out := diaRunGo(t, diaDiffSpec())
	if code != 1 {
		t.Fatalf("exit code = %d, want 1\n%s", code, out)
	}
	lines := gapLines(out)
	if !anyLine(lines, "MISSING") {
		t.Fatalf("no gap line to check against:\n%s", out)
	}
	for _, l := range lines {
		for _, s := range []string{"internal/legacy/old", "internal/domain/old", "Old"} {
			if strings.Contains(l, s) {
				t.Errorf("gap line names the untouched package %q: %s", s, l)
			}
		}
	}
}
