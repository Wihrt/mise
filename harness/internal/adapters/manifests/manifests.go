// Package manifests reads what the project files of a folder declare: the [tools] of a mise
// configuration and the [dependency-groups] of a pyproject.toml.
package manifests

import (
	"path"

	"github.com/pelletier/go-toml/v2"
	"go.yaml.in/yaml/v3"
)

// Parser reads the content of project files.
type Parser struct{}

// New builds the parser.
func New() *Parser { return &Parser{} }

// MiseTools are the names written in the [tools] of a mise configuration, whether or not mise resolves them.
func (*Parser) MiseTools(body string) ([]string, error) {
	var doc struct {
		Tools map[string]any `toml:"tools"`
	}
	if err := toml.Unmarshal([]byte(body), &doc); err != nil {
		return nil, err
	}
	var names []string
	for name := range doc.Tools {
		names = append(names, name)
	}
	return names, nil
}

// GroupPackages are the dependencies written in the [dependency-groups] of a pyproject.toml.
func (*Parser) GroupPackages(pyproject string) ([]string, error) {
	var doc struct {
		Groups map[string][]any `toml:"dependency-groups"`
	}
	if err := toml.Unmarshal([]byte(pyproject), &doc); err != nil {
		return nil, err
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

// CICommands are the commands a CI file runs: the run: of the steps of a GitHub workflow, the
// script: of the jobs of .gitlab-ci.yml (a string or a list).
func (*Parser) CICommands(file, body string) ([]string, error) {
	if path.Base(file) == ".gitlab-ci.yml" {
		var doc map[string]any
		if err := yaml.Unmarshal([]byte(body), &doc); err != nil {
			return nil, err
		}
		var commands []string
		for _, job := range doc {
			if fields, ok := job.(map[string]any); ok {
				commands = append(commands, scriptLines(fields["script"])...)
			}
		}
		return commands, nil
	}
	var doc struct {
		Jobs map[string]struct {
			Steps []struct {
				Run string `yaml:"run"`
			} `yaml:"steps"`
		} `yaml:"jobs"`
	}
	if err := yaml.Unmarshal([]byte(body), &doc); err != nil {
		return nil, err
	}
	var commands []string
	for _, job := range doc.Jobs {
		for _, step := range job.Steps {
			commands = append(commands, step.Run)
		}
	}
	return commands, nil
}

// scriptLines are the commands of a script: value, written as a string or as a list.
func scriptLines(script any) []string {
	if one, ok := script.(string); ok {
		return []string{one}
	}
	var commands []string
	if list, ok := script.([]any); ok {
		for _, item := range list {
			if line, ok := item.(string); ok {
				commands = append(commands, line)
			}
		}
	}
	return commands
}
