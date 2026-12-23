package gate

import (
	"maps"
	"path"
	"slices"
	"strings"

	"golang.org/x/mod/modfile"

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
	work, err := workspaceOf(tree)
	if err != nil {
		return nil, err
	}
	modules := map[string]module{}
	var lines []string
	for _, file := range tree.Paths() {
		if !goProduction(file) || !tree.IsFile(file) {
			continue
		}
		own, err := moduleOf(tree, modules, path.Dir(file))
		if err != nil {
			return nil, err
		}
		found, err := testImports(tree, file, own, work)
		if err != nil {
			return nil, err
		}
		lines = append(lines, found...)
	}
	return lines, nil
}

// reachesTests tells whether an import path leads to a folder of tests: that of a module of the repository, else one of
// vendor/, beside a go.mod or a go.work.
func reachesTests(tree *revision.Tree, imported string, own module, work workspace) bool {
	if folder, ok := folderOf(imported, own.folders, work.folders); ok && !strings.HasPrefix(folder, "../") {
		return holdsTests(tree, folder)
	}
	return slices.ContainsFunc(append([]string{own.dir}, work.dirs...), func(dir string) bool {
		vendored := path.Join(dir, "vendor", imported)
		return tree.Holds(vendored) && holdsTests(tree, vendored)
	})
}

// testImports are the lines of the imports by which a file reaches a folder of tests.
func testImports(tree *revision.Tree, file string, own module, work workspace) ([]string, error) {
	src, err := tree.Read(file)
	if err != nil {
		return nil, err
	}
	var lines []string
	for _, imported := range gofunc.Imports(src) {
		if reachesTests(tree, imported, own, work) {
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

// holdsTests tells whether a folder of the repository, or the one its link leads to, is one of tests.
func holdsTests(tree *revision.Tree, folder string) bool {
	return testFolder(folder) || testFolder(tree.Resolve(folder))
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

// parseGoMod reads a go.mod of the commit, as go does.
func parseGoMod(tree *revision.Tree, file string) (*modfile.File, error) {
	text, err := tree.Read(file)
	if err != nil {
		return nil, err
	}
	mod, err := modfile.Parse(file, []byte(text), anyVersion)
	if err != nil {
		return nil, failf("cannot read the go.mod: %v", err)
	}
	return mod, nil
}

// anyVersion leaves a version as it is written: only paths are read.
func anyVersion(_, version string) (string, error) { return version, nil }

// replaced adds the folders a file of dir puts in the place of modules.
func replaced(folders map[string]string, dir string, replaces []*modfile.Replace) {
	for _, r := range replaces {
		// A folder is written from here: ./ or ../, never a module path.
		if strings.HasPrefix(r.New.Path, ".") {
			folders[r.Old.Path] = path.Join(dir, r.New.Path)
		}
	}
}

// module is what the module of a folder knows: where its go.mod is, and the folders it provides by import path.
type module struct {
	dir     string
	folders map[string]string
}

// moduleOf is the module of dir: its own folder, and those it replaces. known keeps them by the folder of the go.mod. A
// folder under no go.mod provides nothing.
func moduleOf(tree *revision.Tree, known map[string]module, dir string) (module, error) {
	for !tree.IsFile(path.Join(dir, "go.mod")) {
		if dir == "." {
			return module{dir: dir}, nil
		}
		dir = path.Dir(dir)
	}
	if m, ok := known[dir]; ok {
		return m, nil
	}
	mod, err := parseGoMod(tree, path.Join(dir, "go.mod"))
	if err != nil {
		return module{}, err
	}
	folders := map[string]string{}
	if mod.Module != nil {
		folders[mod.Module.Mod.Path] = dir
	}
	replaced(folders, dir, mod.Replace)
	known[dir] = module{dir: dir, folders: folders}
	return known[dir], nil
}

// workspace is what the go.work files of the repository add for any module.
type workspace struct {
	dirs    []string
	folders map[string]string
}

func workspaceOf(tree *revision.Tree) (workspace, error) {
	w := workspace{folders: map[string]string{}}
	for _, file := range tree.Paths() {
		if path.Base(file) != "go.work" || testFolder(path.Dir(file)) || !tree.IsFile(file) {
			continue
		}
		if err := w.add(tree, file); err != nil {
			return w, err
		}
	}
	return w, nil
}

func (w *workspace) add(tree *revision.Tree, file string) error {
	text, err := tree.Read(file)
	if err != nil {
		return err
	}
	work, err := modfile.ParseWork(file, []byte(text), anyVersion)
	if err != nil {
		return failf("cannot read the go.work: %v", err)
	}
	dir := path.Dir(file)
	w.dirs = append(w.dirs, dir)
	for _, use := range work.Use {
		of, err := moduleOf(tree, map[string]module{}, path.Join(dir, use.Path))
		if err != nil {
			return err
		}
		maps.Copy(w.folders, of.folders)
	}
	replaced(w.folders, dir, work.Replace)
	return nil
}
