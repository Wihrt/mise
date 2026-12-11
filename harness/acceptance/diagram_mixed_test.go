package acceptance

import (
	"strings"
	"testing"
)

// [DIA-008]
func TestDIA008_GoAndPythonExtractionsAreMerged(t *testing.T) {
	r := newRepo(t)
	base := r.commit(files{
		"mise.toml":     "[tools]\npython = \"3.14\"\n",
		"src/README.md": "base\n",
	}, "base")
	r.commit(files{
		"go.mod":                         "module example.com/app\n\ngo 1.22\n",
		"internal/domain/order/order.go": "package order\n\ntype Order struct{ N int }\n",
		"pyproject.toml":                 "[project]\nname = \"app\"\nversion = \"0\"\n",
		"src/app/domain/invoice.py":      "class Invoice: pass\n",
	}, "change")

	flow := "  order[\"internal/domain/order\"]\n"
	class := "  class Order[\"internal/domain/order.Order\"]\n"
	path := t.TempDir() + "/spec.md"
	write(t, path, diaSpec(flow, class))

	code, out := run(t, r.dir, nil, harness, "diagram", "--repo", r.dir, "--spec", path, "--base", base)
	if code != 1 {
		t.Fatalf("exit code = %d, want 1\n%s", code, out)
	}
	if !strings.Contains(out, "DIFF") {
		t.Fatalf("output lacks DIFF:\n%s", out)
	}
	lines := gapLines(out)
	if !anyLine(lines, "EXTRA", "app.domain.invoice") {
		t.Errorf("no line names the extra Python module:\n%s", out)
	}
	if !anyLine(lines, "EXTRA", "app.domain.invoice.Invoice") {
		t.Errorf("no line names the extra Python class:\n%s", out)
	}
}
