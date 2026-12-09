// Package catalog is the list of tools the harness knows: how each is detected,
// what it needs, what it requires and which skill describes it.
package catalog

import "path"

// InDir builds the Inputs of dir from a has over paths relative to the
// repository and a named over a folder and a file name, so that each command
// keeps its own source of files and none rewrites the detection rules.
func InDir(dir string, has func(rel string) bool, named func(dir, name string) bool) Inputs {
	return Inputs{
		Has:   func(name string) bool { return has(path.Join(dir, name)) },
		Named: func(name string) bool { return named(dir, name) },
	}
}

// Kind tells whether a tool is a language stack or applies across stacks.
type Kind string

const (
	Stack      Kind = "stack"
	Transverse Kind = "transverse"
)

// Inputs are the facts about the folder judged.
type Inputs struct {
	Has func(rel string) bool
	// Named reports a file called name at any depth below the folder judged.
	Named   func(name string) bool
	Exposes []string
	Layout  string
}

// Source is where a dependency is declared.
type Source string

const (
	Mise      Source = "mise"
	MiseKey   Source = "mise-key"
	Pyproject Source = "pyproject"
	Setup     Source = "setup"
	Tracked   Source = "tracked"
)

// Requirement is a dependency of a tool. Install is the word the setup task
// must contain for a Setup source.
type Requirement struct {
	Source  Source
	Name    string
	Install string
}

// Tool is one entry of the catalogue.
type Tool struct {
	ID       string
	Kind     Kind
	Rule     string
	Detect   func(Inputs) bool
	Needs    []string
	Requires []Requirement
	Skill    string
	Diagram  bool
	Image    bool
}

func mise(names ...string) []Requirement {
	var out []Requirement
	for _, n := range names {
		out = append(out, Requirement{Source: Mise, Name: n})
	}
	return out
}

func join(parts ...[]Requirement) []Requirement {
	var out []Requirement
	for _, p := range parts {
		out = append(out, p...)
	}
	return out
}

var tools = []Tool{
	{
		ID: "go", Kind: Stack, Rule: "go.mod and cmd/ or internal/",
		Detect: func(in Inputs) bool {
			return in.Has("go.mod") && (in.Has("cmd") || in.Has("internal"))
		},
		Needs:    []string{"unit", "architecture", "acceptance", "mutation"},
		Requires: mise("go", "gotestsum", "golangci-lint", "gremlins"),
		Skill:    "stack-go-app", Diagram: true, Image: false,
	},
	{
		ID: "python", Kind: Stack, Rule: "pyproject.toml and src/",
		Detect: func(in Inputs) bool {
			return in.Has("pyproject.toml") && in.Has("src")
		},
		Needs: []string{"unit", "architecture", "acceptance", "mutation"},
		Requires: join(mise("uv", "ruff", "ty"),
			[]Requirement{
				{Source: Pyproject, Name: "pytest"},
				{Source: Pyproject, Name: "pytest-gremlins"},
				{Source: Tracked, Name: "uv.lock"},
				{Source: Setup, Name: "project packages", Install: "uv sync"},
			}),
		Skill: "stack-py-app", Diagram: true,
	},
	{
		ID: "docker", Kind: Transverse, Rule: "Dockerfile",
		Detect:   func(in Inputs) bool { return in.Has("Dockerfile") },
		Needs:    []string{"vuln", "secrets", "acceptance"},
		Requires: mise("hadolint", "trivy"),
		Skill:    "docker-build-strategies", Image: true,
	},
	{
		ID: "helm", Kind: Transverse, Rule: "Chart.yaml",
		Detect: func(in Inputs) bool { return in.Named("Chart.yaml") },
		Needs:  []string{"unit", "mutation", "architecture", "sast"},
		Requires: join(mise("helm", "kubeconform", "trivy", "helm-mutation-test", "helm-schema", "helm-docs"),
			[]Requirement{{Source: MiseKey, Name: "github:Wihrt/mise"}, {Source: Setup, Name: "helm-unittest", Install: "helm-unittest"}}),
		Skill: "helm-chart-authoring",
	},
}

// All lists the entries in a fixed order.
func All() []Tool {
	return append([]Tool(nil), tools...)
}

// Lookup finds an entry by identifier.
func Lookup(id string) (Tool, bool) {
	for _, t := range tools {
		if t.ID == id {
			return t, true
		}
	}
	return Tool{}, false
}

// Detected lists the entries whose rule holds for in, in catalogue order.
func Detected(in Inputs) []Tool {
	var out []Tool
	for _, t := range tools {
		if t.Detect(in) {
			out = append(out, t)
		}
	}
	return out
}
