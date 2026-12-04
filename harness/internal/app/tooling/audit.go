// Package tooling is the use case behind `harness local tooling`: it judges a
// repository against what its stack.toml declares and prints one line per requirement.
package tooling

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/Wihrt/mise/harness/internal/domain/catalog"
	"github.com/Wihrt/mise/harness/internal/domain/layout"
	"github.com/Wihrt/mise/harness/internal/domain/tooling"
	"github.com/pelletier/go-toml/v2"
)

// Declarations reads the declaration of a repository; false when it has none.
type Declarations interface {
	Read(repo string) (tooling.Declaration, bool, error)
}

// Tree tells what a repository holds.
type Tree interface {
	Tracked(repo string) ([]string, error)
	Exists(repo, rel string) bool
	// Escapes reports a folder that exists and resolves (symbolic links, ..) outside the repository.
	Escapes(repo, rel string) bool
	// MonorepoRoot is monorepo_root and config_roots of the folder's mise config.
	MonorepoRoot(repo string) (bool, []string, error)
	// Read is the content of a file at the root; false when it is absent.
	Read(repo, rel string) (string, bool, error)
}

// Mise resolves the mise configuration of a folder.
type Mise interface {
	// Config is what mise resolves for dir; it stops with ctx.
	Config(ctx context.Context, dir string) (tooling.MiseConfig, error)
}

// Prek reads the hooks of the folder's prek configuration.
type Prek interface {
	// Read is the hooks of the first of the given configuration files (names relative to repo).
	Read(repo string, files []string) ([]tooling.Hook, error)
}

// Audit judges a repository.
type Audit struct {
	declarations Declarations
	tree         Tree
	mise         Mise
	prek         Prek
	out          io.Writer
	timeout      time.Duration
}

// Bounded is the audit with another bound on its whole run.
func (a *Audit) Bounded(timeout time.Duration) *Audit {
	b := *a
	b.timeout = timeout
	return &b
}

// New builds the audit.
func New(declarations Declarations, tree Tree, mise Mise, prek Prek, out io.Writer) *Audit {
	return &Audit{declarations: declarations, tree: tree, mise: mise, prek: prek, out: out, timeout: 20 * time.Second} // the whole audit of a repository, mise calls included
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
	ctx, cancel := context.WithTimeout(context.Background(), a.timeout)
	defer cancel()
	lines, err := a.judge(ctx, repo)
	if err != nil && ctx.Err() != nil {
		return nil, errors.New("audit timed out")
	}
	return lines, err
}

func (a *Audit) judge(ctx context.Context, repo string) ([]tooling.Line, error) {
	lines, d, err := a.folder(ctx, repo, false)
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
		more, _, err := a.folder(ctx, path.Join(repo, service), true)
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
	roots, err := layout.Roots(root, configRoots)
	if err != nil {
		return nil, err
	}
	for _, r := range roots {
		if a.tree.Escapes(repo, r) {
			return nil, fmt.Errorf("config_roots entry %q resolves outside the repository", r)
		}
	}
	return roots, nil
}

// folder judges one folder against its stack.toml: the declaration, the socle,
// the needs. It returns the declaration, nil when the folder has none.
func (a *Audit) folder(ctx context.Context, repo string, service bool) ([]tooling.Line, *tooling.Declaration, error) {
	tracked, err := a.tree.Tracked(repo)
	if err != nil {
		return nil, nil, err
	}
	if !slices.Contains(tracked, "stack.toml") {
		detail := "lancer repo-init"
		if a.tree.Exists(repo, "stack.toml") {
			detail = "stack.toml is not tracked by git"
		}
		return []tooling.Line{{Kind: tooling.Missing, Requirement: "stack.toml", Detail: detail}}, nil, nil
	}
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
	coherence, err := a.coherence(repo, d, tracked)
	if err != nil {
		return nil, nil, err
	}
	socle, err := a.socleFacts(ctx, repo, tracked)
	if err != nil {
		return nil, nil, err
	}
	lines := []tooling.Line{{Kind: tooling.OK, Requirement: "stack.toml"}}
	lines = append(lines, coherence...)
	if service {
		lines = append(lines, tooling.ServiceSocle(socle)...)
	} else {
		lines = append(lines, tooling.Socle(d, socle)...)
	}
	reached := tooling.Reached("check", socle.Mise.Tasks, socle.Hooks)
	lines = append(lines, tooling.Needs(d, socle.Mise.Tasks, reached)...)
	if !service {
		declared, err := a.declaredTools(repo, tracked)
		if err != nil {
			return nil, nil, err
		}
		pkgs, err := a.pyprojectPackages(repo, tracked)
		if err != nil {
			return nil, nil, err
		}
		lines = append(lines, tooling.Dependencies(listed(d), declared, pkgs, tooling.SetupScripts(socle.Mise.Tasks))...)
		lines = append(lines, tooling.SetupReached(socle.Mise.Tasks, tooling.Reached("check", socle.Mise.Tasks, nil)))
	}
	return lines, &d, nil
}

// listed are the catalogue entries of the tools the declaration lists.
func listed(d tooling.Declaration) []catalog.Tool {
	var tools []catalog.Tool
	for _, id := range d.Tools {
		if tool, ok := catalog.Lookup(id); ok {
			tools = append(tools, tool)
		}
	}
	return tools
}

// declaredTools are the tools the tracked mise configuration files of the folder declare in [tools],
// whether or not mise resolves them.
func (a *Audit) declaredTools(repo string, tracked []string) ([]tooling.Tool, error) {
	var tools []tooling.Tool
	for _, file := range inTracked(tooling.MiseFiles(), tracked) {
		body, _, err := a.tree.Read(repo, file)
		if err != nil {
			return nil, err
		}
		var doc struct {
			Tools map[string]any `toml:"tools"`
		}
		if err := toml.Unmarshal([]byte(body), &doc); err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}
		for name := range doc.Tools {
			tools = append(tools, tooling.Tool{Name: name, Source: file})
		}
	}
	return tools, nil
}

// pyprojectPackages are the packages of the dependency groups of the pyproject.toml of the folder.
func (a *Audit) pyprojectPackages(repo string, tracked []string) ([]string, error) {
	if !slices.Contains(tracked, "pyproject.toml") {
		return nil, nil
	}
	body, _, err := a.tree.Read(repo, "pyproject.toml")
	if err != nil {
		return nil, err
	}
	return GroupPackages(body)
}

// GroupPackages are the dependencies written in the [dependency-groups] of a pyproject.toml.
func GroupPackages(pyproject string) ([]string, error) {
	var doc struct {
		Groups map[string][]any `toml:"dependency-groups"`
	}
	if err := toml.Unmarshal([]byte(pyproject), &doc); err != nil {
		return nil, fmt.Errorf("pyproject.toml: %w", err)
	}
	var pkgs []string
	for _, group := range doc.Groups {
		for _, entry := range group {
			if spec, ok := entry.(string); ok {
				pkgs = append(pkgs, spec)
			}
		}
	}
	return pkgs, nil
}

func (a *Audit) coherence(repo string, d tooling.Declaration, tracked []string) ([]tooling.Line, error) {
	monorepo, _, err := a.tree.MonorepoRoot(repo)
	if err != nil {
		return nil, err
	}
	has := func(rel string) bool {
		return slices.ContainsFunc(tracked, func(f string) bool { return f == rel || strings.HasPrefix(f, rel+"/") })
	}
	named := func(_, name string) bool {
		return slices.ContainsFunc(tracked, func(f string) bool { return path.Base(f) == name })
	}
	in := catalog.InDir(".", has, named)
	in.Exposes, in.Layout = d.Exposes, d.Layout
	detected := catalog.Detected(in)
	findings := tooling.Coherence(d, detected, monorepo)
	if len(findings) == 0 {
		return []tooling.Line{{Kind: tooling.OK, Requirement: "declaration"}}, nil
	}
	var lines []tooling.Line
	for _, f := range findings {
		lines = append(lines, tooling.Line{Kind: tooling.Missing, Requirement: f.Requirement, Detail: f.Detail})
	}
	return lines, nil
}

// socleFacts gathers what the rows of the socle judge: the files git tracks
// (a file on the disk only does not count, and is named), the configuration mise
// resolves, the hooks prek runs.
func (a *Audit) socleFacts(ctx context.Context, repo string, tracked []string) (tooling.SocleFacts, error) {
	facts := tooling.SocleFacts{
		DocsReadme:      slices.Contains(tracked, "docs/README.md"),
		DocsFilePresent: slices.Contains(tracked, "MISE.md"),
		ADRDirPresent:   slices.Contains(tracked, ".adr-dir"),
		MisePresent:     anyIn(tracked, tooling.MiseFiles()),
		Tracked:         tracked,
		Untracked:       a.untracked(repo, tracked),
	}
	cfg, err := a.mise.Config(ctx, repo)
	if err != nil {
		return facts, err
	}
	facts.Mise, facts.Dropped = tooling.OwnSources(cfg, tracked)
	if err := a.readBodies(repo, facts.Mise.Tasks, tracked); err != nil {
		return facts, err
	}
	if facts.DocsFilePresent {
		if facts.DocsFile, _, err = a.tree.Read(repo, "MISE.md"); err != nil {
			return facts, err
		}
	}
	if facts.ADRDirPresent {
		if facts.ADRDir, _, err = a.tree.Read(repo, ".adr-dir"); err != nil {
			return facts, err
		}
	}
	if configs := inTracked(tooling.PrekFiles(), tracked); len(configs) > 0 {
		facts.PrekPresent = true
		if facts.Hooks, err = a.prek.Read(repo, configs); err != nil {
			return facts, err
		}
	}
	return facts, nil
}

// readBodies gives each task whose tracked file lies in the folder the content of that file.
func (a *Audit) readBodies(repo string, tasks map[string]tooling.Task, tracked []string) error {
	for name, t := range tasks {
		if t.File == "" || !slices.Contains(tracked, t.File) {
			continue
		}
		body, _, err := a.tree.Read(repo, t.File)
		if err != nil {
			return err
		}
		t.Body = body
		tasks[name] = t
	}
	return nil
}

// untracked are the files the socle looks for that are on the disk and not tracked by git.
func (a *Audit) untracked(repo string, tracked []string) []string {
	var files []string
	candidates := slices.Concat(tooling.MiseFiles(), tooling.PrekFiles(), tooling.RenovateFiles(), []string{"MISE.md", ".adr-dir", "docs/README.md"})
	for _, f := range candidates {
		if !slices.Contains(tracked, f) && a.tree.Exists(repo, f) {
			files = append(files, f)
		}
	}
	return files
}

// inTracked keeps the names that are tracked, in their order.
func inTracked(names, tracked []string) []string {
	return slices.DeleteFunc(slices.Clone(names), func(n string) bool { return !slices.Contains(tracked, n) })
}

func anyIn(tracked, names []string) bool { return len(inTracked(names, tracked)) > 0 }
