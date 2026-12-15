// Package pyextract reads the package and domain diagrams of a Python project under src/.
package pyextract

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/Wihrt/mise/harness/internal/domain/diagram"
)

//go:embed extract.py
var script string

// Extractor reads a Python project with an embedded script run by python through mise.
type Extractor struct{}

// New builds the adapter.
func New() *Extractor { return &Extractor{} }

type class struct {
	Bases  []string `json:"bases"`
	Fields []string `json:"fields"`
}

type module struct {
	File    string           `json:"file"`
	Imports []string         `json:"imports"`
	Classes map[string]class `json:"classes"`
}

// Extract returns the package diagram of the modules in dir/src, and the domain diagram of those
// with a "domain" path segment. Keys are dotted from src/.
func (x *Extractor) Extract(dir string) (diagram.Extraction, error) {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return diagram.Extraction{}, err
	}
	modules, err := run(dir)
	if err != nil {
		return diagram.Extraction{}, err
	}
	out := diagram.Extraction{Diagram: diagram.New(), Files: map[string][]string{}}
	for name, m := range modules {
		out.Diagram.AddNode(diagram.Packages, name)
		out.Files[name] = []string{m.File}
		if isDomain(name) {
			for cls := range m.Classes {
				if !strings.HasPrefix(cls, "_") {
					out.Diagram.AddNode(diagram.Domain, name+"."+cls)
					out.Files[name+"."+cls] = []string{m.File}
				}
			}
		}
	}
	for name, m := range modules {
		for _, imp := range m.Imports {
			if _, ok := modules[imp]; ok {
				out.Diagram.AddEdge(diagram.Packages, diagram.Edge{From: name, To: imp, Kind: diagram.Dep})
			}
		}
		for cls, c := range m.Classes {
			from := name + "." + cls
			if !out.Diagram.Nodes[diagram.Domain][from] {
				continue
			}
			for _, base := range c.Bases {
				addDomainEdge(out.Diagram, from, base, diagram.Inherit)
			}
			for _, field := range c.Fields {
				addDomainEdge(out.Diagram, from, field, diagram.Dep)
			}
		}
	}
	return out, nil
}

func addDomainEdge(d diagram.Diagram, from, to string, kind diagram.EdgeKind) {
	if d.Nodes[diagram.Domain][to] {
		d.AddEdge(diagram.Domain, diagram.Edge{From: from, To: to, Kind: kind})
	}
}

func isDomain(name string) bool {
	for _, seg := range strings.Split(name, ".") {
		if seg == "domain" {
			return true
		}
	}
	return false
}

func run(dir string) (map[string]module, error) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	// Name python so that mise installs only it, not every missing tool of the loaded configs.
	cmd := exec.CommandContext(ctx, "mise", "exec", "python", "--", "python", "-I", "-")
	cmd.Dir = dir
	cmd.Stdin = strings.NewReader(script)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("python: %w: %s", err, strings.TrimSpace(stderr.String()))
	}
	var res struct {
		Modules map[string]module `json:"modules"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
		return nil, fmt.Errorf("python output: %w", err)
	}
	return res.Modules, nil
}
