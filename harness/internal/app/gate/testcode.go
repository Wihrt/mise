package gate

import (
	"maps"
	"path"
	"strings"

	"github.com/Wihrt/mise/harness/internal/app/revision"
	"github.com/Wihrt/mise/harness/internal/domain/coverage"
	"github.com/Wihrt/mise/harness/internal/domain/gofunc"
	"github.com/Wihrt/mise/harness/internal/domain/rules"
)

// TestCode names the imports by which production Go code of the commit reaches a folder of tests, where no gate judges
// it: one line each. Every production Go file of the repository counts, built here or not; nothing is executed.
func (g *Gate) TestCode(repo, head string) ([]string, error) {
	top, err := g.rootOf(g.files.Resolve(repo))
	if err != nil {
		return nil, err
	}
	tree, err := g.tree(top, head)
	if err != nil {
		return nil, err
	}
	workspace, err := workspaceFolders(tree)
	if err != nil {
		return nil, err
	}
	modules := map[string]map[string]string{}
	var lines []string
	for _, file := range tree.Paths() {
		if !goProduction(file) || !tree.IsFile(file) {
			continue
		}
		folders, err := moduleFolders(tree, modules, path.Dir(file))
		if err != nil {
			return nil, err
		}
		found, err := testImports(tree, file, folders, workspace)
		if err != nil {
			return nil, err
		}
		lines = append(lines, found...)
	}
	return lines, nil
}

// testImports are the lines of the imports by which a file reaches a folder of tests.
func testImports(tree *revision.Tree, file string, own, workspace map[string]string) ([]string, error) {
	src, err := tree.Read(file)
	if err != nil {
		return nil, err
	}
	var lines []string
	for _, imported := range gofunc.Imports(src) {
		if folder, ok := folderOf(imported, own, workspace); ok && holdsTests(tree, folder) {
			lines = append(lines, "TEST CODE IN PRODUCTION "+rules.Escape(file)+" "+rules.Escape(imported))
		}
	}
	return lines, nil
}

// tree lists the files of the commit judged, HEAD unless one is named.
func (g *Gate) tree(top, head string) (*revision.Tree, error) {
	head, err := g.headOf(top, head)
	if err != nil {
		return nil, err
	}
	return revision.Open(g.git, top, head)
}

// holdsTests tells whether a folder of the repository, or the one its link leads to, is one of tests. A folder outside
// the repository holds none of its code.
func holdsTests(tree *revision.Tree, folder string) bool {
	return !strings.HasPrefix(folder, "../") && (testFolder(folder) || testFolder(tree.Resolve(folder)))
}

// testFolder tells whether the Go files of a folder are tests, by the rule every gate reads.
func testFolder(folder string) bool { return coverage.IsTestPath(folder + "/package.go") }

// folderOf is the folder of the repository that holds the package of an import path: that of the longest module path it
// starts with. The workspace decides over the module, as it does for go.
func folderOf(imported string, own, workspace map[string]string) (string, bool) {
	for module := imported; module != "." && module != "/"; module = path.Dir(module) {
		for _, folders := range []map[string]string{workspace, own} {
			if at, ok := folders[module]; ok {
				return path.Join(at, strings.TrimPrefix(imported, module)), true
			}
		}
	}
	return "", false
}

// modFile reads a go.mod or a go.work of the commit.
func modFile(tree *revision.Tree, file string) (gofunc.ModFile, error) {
	text, err := tree.Read(file)
	return gofunc.ParseModFile(text), err
}

// replaced adds the folders a file of dir puts in the place of modules.
func replaced(folders map[string]string, dir string, m gofunc.ModFile) {
	for module, target := range m.Replaces {
		folders[module] = path.Join(dir, target)
	}
}

// moduleFolders are the folders the module of dir knows by path: its own, and those it replaces. known keeps them by the
// folder of the go.mod.
func moduleFolders(tree *revision.Tree, known map[string]map[string]string, dir string) (map[string]string, error) {
	for !tree.IsFile(path.Join(dir, "go.mod")) {
		if dir == "." {
			return nil, nil
		}
		dir = path.Dir(dir)
	}
	if folders, ok := known[dir]; ok {
		return folders, nil
	}
	m, err := modFile(tree, path.Join(dir, "go.mod"))
	if err != nil {
		return nil, err
	}
	folders := map[string]string{}
	if m.Module != "" {
		folders[m.Module] = dir
	}
	replaced(folders, dir, m)
	known[dir] = folders
	return folders, nil
}

// workspaceFolders are what the go.work files of the repository add for any module.
func workspaceFolders(tree *revision.Tree) (map[string]string, error) {
	folders := map[string]string{}
	for _, file := range tree.Paths() {
		if path.Base(file) != "go.work" || testFolder(path.Dir(file)) || !tree.IsFile(file) {
			continue
		}
		work, err := modFile(tree, file)
		if err != nil {
			return nil, err
		}
		dir := path.Dir(file)
		for _, use := range work.Uses {
			used := map[string]map[string]string{}
			of, err := moduleFolders(tree, used, path.Join(dir, use))
			if err != nil {
				return nil, err
			}
			maps.Copy(folders, of)
		}
		replaced(folders, dir, work)
	}
	return folders, nil
}
