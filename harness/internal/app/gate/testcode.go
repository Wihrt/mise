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
// it, and the absolute folders a go.mod or a go.work names, which the commit cannot show: one line each. Every
// production Go file of the repository counts, built here or not; nothing is executed.
func (g *Gate) TestCode(repo, head string) ([]string, error) {
	top, err := g.rootOf(g.files.Resolve(repo))
	if err != nil {
		return nil, err
	}
	tree, err := g.tree(top, head)
	if err != nil {
		return nil, err
	}
	modules := map[string]module{}
	work, err := workspaceOf(tree, modules)
	if err != nil {
		return nil, err
	}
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
	return append(refusals(work, modules), lines...), nil
}

// refusals are the lines of the files read that name a folder the gate cannot judge.
func refusals(work workspace, modules map[string]module) []string {
	lines := work.refused
	for _, dir := range slices.Sorted(maps.Keys(modules)) {
		lines = append(lines, modules[dir].refused...)
	}
	return lines
}

// reachesTests tells whether an import path may lead to a folder of tests: one of a module of the repository, or one of
// vendor/, beside a go.mod or a go.work.
func reachesTests(tree *revision.Tree, imported string, own module, work workspace) bool {
	found := foldersOf(imported, own.folders, work.folders)
	for _, dir := range append([]string{own.dir}, work.dirs...) {
		if vendored := path.Join(dir, "vendor", imported); tree.Holds(vendored) {
			found = append(found, vendored)
		}
	}
	return slices.ContainsFunc(found, func(folder string) bool {
		return !strings.HasPrefix(folder, "../") && holdsTests(tree, folder)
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

// folders are all the folders that may hold a module, by module path: go picks one, the gate reads them all.
type folders map[string][]string

func (f folders) add(more folders) {
	for module, at := range more {
		f[module] = append(f[module], at...)
	}
}

// foldersOf are the folders of the repository that may hold the package of an import path: those of every module path it
// starts with, the longest first.
func foldersOf(imported string, known ...folders) []string {
	var found []string
	parts := strings.Split(imported, "/")
	for dropped := range parts {
		module, rest := parts[:len(parts)-dropped], parts[len(parts)-dropped:]
		for _, of := range known {
			for _, at := range of[strings.Join(module, "/")] {
				found = append(found, path.Join(at, path.Join(rest...)))
			}
		}
	}
	return found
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

// replaced adds the folders that file puts in the place of modules, and refuses the absolute ones.
func replaced(into folders, file string, replaces []*modfile.Replace) []string {
	var refused []string
	for _, r := range replaces {
		switch {
		// A folder is written from here: ./ or ../, never a module path.
		case strings.HasPrefix(r.New.Path, "."):
			into[r.Old.Path] = append(into[r.Old.Path], path.Join(path.Dir(file), r.New.Path))
		case modfile.IsDirectoryPath(r.New.Path):
			refused = append(refused, absolute(file, r.New.Path))
		}
	}
	return refused
}

// absolute is the line of a folder written from the root of the machine.
func absolute(file, folder string) string {
	return "ABSOLUTE FOLDER " + rules.Escape(file) + " " + rules.Escape(folder)
}

// module is what the module of a folder knows: where its go.mod is, the folders it provides by import path, and the
// lines of those it may not name.
type module struct {
	dir     string
	folders folders
	refused []string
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
	file := path.Join(dir, "go.mod")
	mod, err := parseGoMod(tree, file)
	if err != nil {
		return module{}, err
	}
	m := module{dir: dir, folders: folders{}}
	if mod.Module != nil {
		m.folders[mod.Module.Mod.Path] = []string{dir}
	}
	m.refused = replaced(m.folders, file, mod.Replace)
	known[dir] = m
	return m, nil
}

// workspace is what the go.work files of the repository add for any module.
type workspace struct {
	dirs    []string
	folders folders
	refused []string
}

func workspaceOf(tree *revision.Tree, known map[string]module) (workspace, error) {
	w := workspace{folders: folders{}}
	for _, file := range tree.Paths() {
		if path.Base(file) != "go.work" || testFolder(path.Dir(file)) || !tree.IsFile(file) {
			continue
		}
		if err := w.add(tree, known, file); err != nil {
			return w, err
		}
	}
	return w, nil
}

func (w *workspace) add(tree *revision.Tree, known map[string]module, file string) error {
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
		if path.IsAbs(use.Path) {
			w.refused = append(w.refused, absolute(file, use.Path))
			continue
		}
		of, err := moduleOf(tree, known, path.Join(dir, use.Path))
		if err != nil {
			return err
		}
		w.folders.add(of.folders)
	}
	w.refused = append(w.refused, replaced(w.folders, file, work.Replace)...)
	return nil
}
