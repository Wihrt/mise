package gofunc

import (
	"go/parser"
	"go/token"
	"strconv"
	"strings"
)

// Imports are the paths a Go source imports, whatever its build constraints. What the parser reads of a source it
// refuses counts.
func Imports(src string) []string {
	file, _ := parser.ParseFile(token.NewFileSet(), "", src, parser.ImportsOnly)
	var paths []string
	for _, spec := range file.Imports {
		if p, err := strconv.Unquote(spec.Path.Value); err == nil {
			paths = append(paths, p)
		}
	}
	return paths
}

// ModFile is what a go.mod or a go.work says of where the code of an import path is.
type ModFile struct {
	Module string
	// Uses are the module folders of a go.work.
	Uses []string
	// Replaces are the module paths replaced by a folder, as the file writes it.
	Replaces map[string]string
}

// ParseModFile reads the module, use and replace directives, alone or in a block.
func ParseModFile(text string) ModFile {
	m := ModFile{Replaces: map[string]string{}}
	block := ""
	for _, line := range strings.Split(text, "\n") {
		line, _, _ = strings.Cut(line, "//")
		words := strings.Fields(strings.ReplaceAll(line, `"`, ""))
		switch {
		case len(words) == 0:
		case words[len(words)-1] == "(":
			block = words[0]
		case words[0] == ")":
			block = ""
		case block != "":
			m.add(block, words)
		default:
			m.add(words[0], words[1:])
		}
	}
	return m
}

func (m *ModFile) add(directive string, words []string) {
	if len(words) == 0 {
		return
	}
	switch directive {
	case "module":
		m.Module = words[0]
	case "use":
		m.Uses = append(m.Uses, words[0])
	case "replace":
		// A folder is written from here: ./ or ../, never a module path.
		if target := words[len(words)-1]; strings.HasPrefix(target, ".") {
			m.Replaces[words[0]] = target
		}
	}
}
