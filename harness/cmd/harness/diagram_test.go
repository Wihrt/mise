package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunDiagramErrors(t *testing.T) {
	cases := map[string]struct{ spec, want string }{
		"no section":       {"# T\n", `## Diagramme`},
		"unsupported line": {"## Diagramme\n```mermaid\nflowchart LR\nA -.-> B\n```\n", "A -.-> B"},
		"valid spec":       {"## Diagramme\n```mermaid\nflowchart LR\nA --> B\n```\n", "ERROR not implemented"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "spec.md")
			if err := os.WriteFile(path, []byte(c.spec), 0o600); err != nil {
				t.Fatal(err)
			}
			var out bytes.Buffer
			if code := runDiagram([]string{"--spec", path}, &out, &out); code != 2 {
				t.Errorf("code = %d, want 2", code)
			}
			if !strings.HasPrefix(out.String(), "ERROR ") || !strings.Contains(out.String(), c.want) {
				t.Errorf("output = %q, want ERROR and %q", out.String(), c.want)
			}
		})
	}
}

func TestRunDiagramMissingSpecFile(t *testing.T) {
	var out bytes.Buffer
	if code := runDiagram([]string{"--spec", filepath.Join(t.TempDir(), "none.md")}, &out, &out); code != 2 {
		t.Errorf("code = %d, want 2", code)
	}
	if !strings.HasPrefix(out.String(), "ERROR ") {
		t.Errorf("output = %q", out.String())
	}
}

func TestRunDiagramBadFlag(t *testing.T) {
	var out bytes.Buffer
	if code := runDiagram([]string{"--nope"}, &out, &out); code != 2 {
		t.Errorf("code = %d, want 2", code)
	}
}
