// Package tooling is the use case behind `harness local tooling`: it judges a
// repository against what its stack.toml declares and prints one line per requirement.
package tooling

import (
	"fmt"
	"io"
	"path"
	"strings"

	"github.com/Wihrt/mise/harness/internal/domain/layout"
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
	// MonorepoRoot is monorepo_root and config_roots of the folder's mise config.
	MonorepoRoot(repo string) (bool, []string, error)
	// Read is the content of a file at the root; false when it is absent.
	Read(repo, rel string) (string, bool, error)
}

// Mise resolves the mise configuration of a folder.
type Mise interface {
	Config(dir string) (tooling.MiseConfig, error)
}

// Prek reads the hooks of the folder's prek configuration; false when it has none.
type Prek interface {
	Read(repo string) ([]tooling.Hook, bool, error)
}

// Audit judges a repository.
type Audit struct {
	declarations Declarations
	tree         Tree
	mise         Mise
	prek         Prek
	out          io.Writer
}

// New builds the audit.
func New(declarations Declarations, tree Tree, mise Mise, prek Prek, out io.Writer) *Audit {
	return &Audit{declarations: declarations, tree: tree, mise: mise, prek: prek, out: out}
}

// Run prints the report of the repository and returns 0 (PASS), 1 (FAIL) or 2 (error).
func (a *Audit) Run(repo string) int {
	code, text := a.Text(repo)
	_, _ = io.WriteString(a.out, text)
	return code
}

// Text is the report Run prints, with its exit code.
func (a *Audit) Text(repo string) (int, string) {
	lines, err := a.Judge(repo)
	if err != nil {
		return 2, fmt.Sprintf("ERROR: %v\nFAIL\n", err)
	}
	var text strings.Builder
	for _, l := range lines {
		text.WriteString(l.String() + "\n")
	}
	if tooling.Verdict(lines) {
		return 0, text.String() + "PASS\n"
	}
	return 1, text.String() + "FAIL\n"
}

// Judge is one line per requirement of the repository. A monorepo is judged
// folder by folder: the root, then each service of config_roots.
func (a *Audit) Judge(repo string) ([]tooling.Line, error) {
	lines, d, err := a.folder(repo)
	if err != nil {
		return nil, err
	}
	if d == nil || d.Layout != "monorepo" {
		return lines, nil
	}
	services, err := a.services(repo)
	if err != nil {
		return nil, err
	}
	for _, service := range services {
		more, _, err := a.folder(path.Join(repo, service))
		if err != nil {
			return nil, fmt.Errorf("%s: %w", service, err)
		}
		lines = append(lines, tooling.InFolder(service, more)...)
	}
	tracked, err := a.tree.Tracked(repo)
	if err != nil {
		return nil, err
	}
	return append(lines, tooling.UnlistedFolders(tracked, services)...), nil
}

// Auditor answers the question of the tooling-guard hook: does the repository
// pass, and which lines are MISSING.
type Auditor struct{ audit *Audit }

// NewAuditor builds the answer over an audit.
func NewAuditor(a *Audit) *Auditor { return &Auditor{audit: a} }

// Audit judges the repository.
func (r *Auditor) Audit(repo string) (bool, []string, error) {
	lines, err := r.audit.Judge(repo)
	if err != nil {
		return false, nil, err
	}
	var missing []string
	for _, l := range lines {
		if l.Kind == tooling.Missing {
			missing = append(missing, l.String())
		}
	}
	return tooling.Verdict(lines), missing, nil
}

// services are the folders of config_roots when the root mise config is a monorepo root.
func (a *Audit) services(repo string) ([]string, error) {
	root, configRoots, err := a.tree.MonorepoRoot(repo)
	if err != nil {
		return nil, err
	}
	return layout.Roots(root, configRoots)
}

// folder judges one folder against its stack.toml: the declaration, the socle,
// the needs. It returns the declaration, nil when the folder has none.
func (a *Audit) folder(repo string) ([]tooling.Line, *tooling.Declaration, error) {
	d, found, err := a.declarations.Read(repo)
	if err != nil {
		return nil, nil, err
	}
	if !found {
		return []tooling.Line{{Kind: tooling.Missing, Requirement: "stack.toml", Detail: "lancer repo-init"}}, nil, nil
	}
	if err := d.Validate(); err != nil {
		return nil, nil, err
	}
	tracked, err := a.tree.Tracked(repo)
	if err != nil {
		return nil, nil, err
	}
	coherence, err := a.coherence(repo, d, tracked)
	if err != nil {
		return nil, nil, err
	}
	socle, err := a.socleFacts(repo, tracked)
	if err != nil {
		return nil, nil, err
	}
	lines := []tooling.Line{{Kind: tooling.OK, Requirement: "stack.toml"}}
	lines = append(lines, coherence...)
	lines = append(lines, tooling.Socle(d, socle)...)
	reached := tooling.Reached("check", socle.Mise.Tasks, socle.Hooks)
	lines = append(lines, tooling.Needs(d, socle.Mise.Tasks, reached)...)
	return lines, &d, nil
}

func (a *Audit) coherence(repo string, d tooling.Declaration, tracked []string) ([]tooling.Line, error) {
	facts, err := a.facts(repo, tracked)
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

func (a *Audit) facts(repo string, tracked []string) (tooling.Facts, error) {
	monorepo, _, err := a.tree.MonorepoRoot(repo)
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

// socleFacts gathers what the rows of the socle judge: files of the repository,
// the configuration mise resolves, the hooks prek runs.
func (a *Audit) socleFacts(repo string, tracked []string) (tooling.SocleFacts, error) {
	facts := tooling.SocleFacts{
		DocsReadme: a.tree.Exists(repo, "docs/README.md"),
		Tracked:    tracked,
	}
	for _, name := range tooling.MiseFiles() {
		facts.MisePresent = facts.MisePresent || a.tree.Exists(repo, name)
	}
	var err error
	if facts.Mise, err = a.mise.Config(repo); err != nil {
		return facts, err
	}
	if facts.DocsFile, facts.DocsFilePresent, err = a.tree.Read(repo, "MISE.md"); err != nil {
		return facts, err
	}
	if facts.ADRDir, facts.ADRDirPresent, err = a.tree.Read(repo, ".adr-dir"); err != nil {
		return facts, err
	}
	if facts.Hooks, facts.PrekPresent, err = a.prek.Read(repo); err != nil {
		return facts, err
	}
	return facts, nil
}
