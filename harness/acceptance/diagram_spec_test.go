package acceptance

import (
	"strings"
	"testing"
)

// diagramRun builds a Go repository holding the given spec, and the output and exit code of
// `harness diagram` on it with a valid --base.
func diagramRun(t *testing.T, spec string) (int, string) {
	t.Helper()
	r := newRepo(t)
	r.commit(files{
		"go.mod":  "module example.com/app\n\ngo 1.22\n",
		"main.go": "package main\n\nfunc main() {}\n",
		"spec.md": spec,
	}, "init")
	return run(t, r.dir, nil, harness, "diagram", "--repo", r.dir, "--spec", r.dir+"/spec.md", "--base", "HEAD")
}

// [DIA-004]
func TestDIA004_MermaidOutsideSubsetIsAnError(t *testing.T) {
	const refused = "A -.-> B"
	spec := "# Spec\n\n## Diagramme\n\n```mermaid\nclassDiagram\n    " + refused + "\n```\n"
	code, out := diagramRun(t, spec)
	if code != 2 {
		t.Fatalf("exit code = %d, want 2\n%s", code, out)
	}
	if !strings.Contains(out, "ERROR") {
		t.Errorf("output lacks ERROR:\n%s", out)
	}
	if !strings.Contains(out, refused) {
		t.Errorf("output does not cite the refused line %q:\n%s", refused, out)
	}
}

// [DIA-005]
func TestDIA005_SpecWithoutDiagramSection(t *testing.T) {
	code, out := diagramRun(t, "# Spec\n\n## Contexte\n\nRien ici.\n")
	if code != 2 {
		t.Fatalf("exit code = %d, want 2\n%s", code, out)
	}
	if !strings.Contains(out, "## Diagramme") {
		t.Errorf("output does not name the missing section:\n%s", out)
	}
}
