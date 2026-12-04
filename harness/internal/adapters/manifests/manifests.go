// Package manifests reads what the project files of a folder declare: the [tools] of a mise
// configuration and the [dependency-groups] of a pyproject.toml.
package manifests

import (
	"github.com/pelletier/go-toml/v2"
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
