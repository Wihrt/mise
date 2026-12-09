package main

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Wihrt/mise/harness/internal/domain/catalog"
)

func TestRunDiagramErrors(t *testing.T) {
	cases := map[string]struct{ spec, want string }{
		"no section":       {"# T\n", `## Diagramme`},
		"unsupported line": {"## Diagramme\n```mermaid\nflowchart LR\nA -.-> B\n```\n", "A -.-> B"},
		"unknown stack":    {"## Diagramme\n```mermaid\nflowchart LR\nA --> B\n```\n", "no diagram extractor"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "spec.md")
			if err := os.WriteFile(path, []byte(c.spec), 0o600); err != nil {
				t.Fatal(err)
			}
			var out bytes.Buffer
			if code := runDiagram([]string{"--repo", t.TempDir(), "--spec", path, "--base", "HEAD"}, &out, &out); code != 2 {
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
	if code := runDiagram([]string{"--spec", filepath.Join(t.TempDir(), "none.md"), "--base", "HEAD"}, &out, &out); code != 2 {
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

func TestRunDiagramBaseRequired(t *testing.T) {
	path := filepath.Join(t.TempDir(), "spec.md")
	if err := os.WriteFile(path, []byte("## Diagramme\n```mermaid\nflowchart LR\nA --> B\n```\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for name, args := range map[string][]string{"with spec": {"--spec", path}, "without spec": {}} {
		t.Run(name, func(t *testing.T) {
			var out bytes.Buffer
			if code := runDiagram(args, &out, &out); code != 2 {
				t.Errorf("code = %d, want 2", code)
			}
			if !strings.HasPrefix(out.String(), "ERROR ") || !strings.Contains(out.String(), "--base") {
				t.Errorf("output = %q", out.String())
			}
		})
	}
}

func TestRunDiagramWithoutSpecPrintsActualDiagram(t *testing.T) {
	dir := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		full := append([]string{"-C", dir, "-c", "user.email=a@b", "-c", "user.name=a"}, args...)
		if out, err := exec.CommandContext(context.Background(), "git", full...).CombinedOutput(); err != nil { //nolint:gosec // G204: fixed test arguments
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	write := func(name, text string) {
		t.Helper()
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	git("init", "-q", "-b", "main")
	write("go.mod", "module example.com/m\n\ngo 1.22\n")
	write("internal/old/old.go", "package old\n")
	git("add", ".")
	git("commit", "-q", "-m", "base")
	write("internal/fresh/fresh.go", "package fresh\n")
	git("add", ".")
	git("commit", "-q", "-m", "change")
	var out bytes.Buffer
	if code := runDiagram([]string{"--repo", dir, "--base", "HEAD~1"}, &out, &out); code != 0 {
		t.Fatalf("code = %d\n%s", code, out.String())
	}
	if !strings.Contains(out.String(), `"internal/fresh"`) || strings.Contains(out.String(), "internal/old") {
		t.Errorf("output = %q", out.String())
	}
	out.Reset()
	if code := runDiagram([]string{"--repo", dir, "--base", "nope"}, &out, &out); code != 2 || !strings.HasPrefix(out.String(), "ERROR ") {
		t.Errorf("unknown base: code = %d, output = %q", code, out.String())
	}
}

func TestRunDiagramVerdicts(t *testing.T) {
	dir := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		full := append([]string{"-C", dir, "-c", "user.email=a@b", "-c", "user.name=a"}, args...)
		if out, err := exec.CommandContext(context.Background(), "git", full...).CombinedOutput(); err != nil { //nolint:gosec // G204: fixed test arguments
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	write := func(p, text string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	git("init", "-q", "-b", "main")
	write(filepath.Join(dir, "go.mod"), "module example.com/m\n\ngo 1.22\n")
	write(filepath.Join(dir, "internal/old/old.go"), "package old\n")
	git("add", ".")
	git("commit", "-q", "-m", "base")
	write(filepath.Join(dir, "internal/fresh/fresh.go"), "package fresh\n")
	git("add", ".")
	git("commit", "-q", "-m", "change")

	fence := "```"
	spec := func(node string) string {
		return "## Diagramme\n\n" + fence + "mermaid\nflowchart LR\n  n[\"" + node + "\"]\n" + fence +
			"\n\n" + fence + "mermaid\nclassDiagram\n" + fence + "\n"
	}
	cases := map[string]struct {
		node, verdict string
		code          int
	}{
		"identical": {"internal/fresh", "IDENTICAL", 0},
		"different": {"internal/other", "DIFF", 1},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "spec.md")
			write(path, spec(c.node))
			var out bytes.Buffer
			code := runDiagram([]string{"--repo", dir, "--spec", path, "--base", "HEAD~1"}, &out, &out)
			if code != c.code || !strings.Contains(out.String(), c.verdict) {
				t.Errorf("code = %d, output = %q, want %d and %s", code, out.String(), c.code, c.verdict)
			}
		})
	}
}

func TestEveryDiagramToolHasExtractor(t *testing.T) {
	for _, tool := range catalog.All() {
		if !tool.Diagram {
			continue
		}
		if extractorsByTool[tool.ID] == nil {
			t.Errorf("tool %s has Diagram set but no extractor", tool.ID)
		}
		if stackExtractors()[tool.Skill] == nil {
			t.Errorf("no extractor under the skill %s of tool %s", tool.Skill, tool.ID)
		}
	}
}
