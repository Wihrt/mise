// Package tooling is the use case behind `harness local tooling`: it judges a
// repository against what its stack.toml declares and prints one line per requirement.
package tooling

import (
	"fmt"
	"io"
	"path"

	"github.com/Wihrt/mise/harness/internal/domain/tooling"
)

// Declarations reads the declaration of a repository; false when it has none.
type Declarations interface {
	Read(repo string) (tooling.Declaration, bool, error)
}

// Tree tells what a repository holds.
type Tree interface {
	Tracked(repo string) ([]string, error)
	Exists(repo, rel string) bool
	MonorepoRoot(repo string) (bool, error)
}

// Audit judges a repository.
type Audit struct {
	declarations Declarations
	tree         Tree
	out          io.Writer
}

// New builds the audit.
func New(declarations Declarations, tree Tree, out io.Writer) *Audit {
	return &Audit{declarations: declarations, tree: tree, out: out}
}

// Run prints the report of the repository and returns 0 (PASS), 1 (FAIL) or 2 (error).
func (a *Audit) Run(repo string) int {
	d, found, err := a.declarations.Read(repo)
	if err != nil {
		return a.fail(err)
	}
	if !found {
		return a.report([]tooling.Line{{Kind: tooling.Missing, Requirement: "stack.toml", Detail: "lancer repo-init"}})
	}
	if err := d.Validate(); err != nil {
		return a.fail(err)
	}
	coherence, err := a.coherence(repo, d)
	if err != nil {
		return a.fail(err)
	}
	lines := []tooling.Line{{Kind: tooling.OK, Requirement: "stack.toml"}}
	lines = append(lines, coherence...)
	lines = append(lines, tooling.Needs(d)...)
	return a.report(lines)
}

func (a *Audit) coherence(repo string, d tooling.Declaration) ([]tooling.Line, error) {
	facts, err := a.facts(repo)
	if err != nil {
		return nil, err
	}
	findings := tooling.Coherence(d, facts)
	if len(findings) == 0 {
		return []tooling.Line{{Kind: tooling.OK, Requirement: "declaration"}}, nil
	}
	var lines []tooling.Line
	for _, f := range findings {
		lines = append(lines, tooling.Line{Kind: tooling.Missing, Requirement: "declaration", Detail: f.Detail})
	}
	return lines, nil
}

func (a *Audit) facts(repo string) (tooling.Facts, error) {
	tracked, err := a.tree.Tracked(repo)
	if err != nil {
		return tooling.Facts{}, err
	}
	monorepo, err := a.tree.MonorepoRoot(repo)
	if err != nil {
		return tooling.Facts{}, err
	}
	facts := tooling.Facts{
		GoMod:            a.tree.Exists(repo, "go.mod"),
		PyprojectWithSrc: a.tree.Exists(repo, "pyproject.toml") && a.tree.Exists(repo, "src"),
		Dockerfile:       a.tree.Exists(repo, "Dockerfile"),
		MonorepoRoot:     monorepo,
	}
	for _, f := range tracked {
		if path.Base(f) == "Chart.yaml" {
			facts.Chart = true
		}
	}
	return facts, nil
}

// report prints the lines and the verdict.
func (a *Audit) report(lines []tooling.Line) int {
	for _, l := range lines {
		_, _ = fmt.Fprintln(a.out, l)
	}
	if tooling.Verdict(lines) {
		_, _ = fmt.Fprintln(a.out, "PASS")
		return 0
	}
	_, _ = fmt.Fprintln(a.out, "FAIL")
	return 1
}

func (a *Audit) fail(err error) int {
	_, _ = fmt.Fprintf(a.out, "ERROR: %v\nFAIL\n", err)
	return 2
}
