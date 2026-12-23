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

// The verdicts of TestCode. A folder or a file production code leads to is in the commit and judged, or refused.
const (
	testCode = "TEST CODE IN PRODUCTION"
	outside  = "FOLDER OUTSIDE THE REPOSITORY"
	unjudged = "UNJUDGED GO FILE"
)

// TestCode names what production Go code of the commit leads to that no gate judges, one line each: an import of a
// folder of tests, or of one the commit cannot show; a folder outside the repository that a go.mod or a go.work names; a
// linked file. Every production Go file of the repository counts, built here or not; nothing is executed.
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
		if !goProduction(file) {
			continue
		}
		found, err := fileLines(tree, modules, work, file)
		if err != nil {
			return nil, err
		}
		lines = append(lines, found...)
	}
	return append(refusals(work, modules), lines...), nil
}

// fileLines are the lines of one production Go file: where it leads when it is a link, and its imports.
func fileLines(tree *revision.Tree, known map[string]module, work workspace, file string) ([]string, error) {
	lines := linked(tree, file)
	if !tree.IsFile(file) {
		return lines, nil
	}
	own, err := moduleOf(tree, known, path.Dir(file))
	if err != nil {
		return nil, err
	}
	found, err := testImports(tree, file, own, work)
	return append(lines, found...), err
}

// linked refuses a Go file that is a link, unless it leads to production Go of the commit, judged where it is.
func linked(tree *revision.Tree, file string) []string {
	target, link := tree.Link(file)
	if !link {
		return nil
	}
	at, _ := tree.Follow(file)
	switch {
	case !tree.IsFile(file):
		return []string{line(outside, file, target)}
	case goProduction(at):
		return nil
	case coverage.IsTestPath(at):
		return []string{line(testCode, file, at)}
	}
	return []string{line(unjudged, file, at)}
}

// line is a verdict on what a file names.
func line(verdict, file, named string) string {
	return verdict + " " + rules.Escape(file) + " " + rules.Escape(named)
}

// refusals are the lines of the go.mod and go.work files read.
func refusals(work workspace, modules map[string]module) []string {
	lines := work.refused
	for _, dir := range slices.Sorted(maps.Keys(modules)) {
		lines = append(lines, modules[dir].refused...)
	}
	return lines
}

// verdictOn judges where an import path may lead: the folders of the modules of the repository, and those of vendor/,
// beside a go.mod or a go.work. Empty when nothing is wrong, as when no folder of the repository provides it.
func verdictOn(tree *revision.Tree, imported string, own module, work workspace) string {
	found := foldersOf(imported, own.folders, work.folders)
	for _, dir := range append([]string{own.dir}, work.dirs...) {
		vendored := path.Join(dir, "vendor", imported)
		if _, ok := tree.Follow(vendored); !ok || tree.HoldsGo(vendored) {
			found = append(found, vendored)
		}
	}
	lost := func(folder string) bool {
		_, ok := tree.Follow(folder)
		return !ok
	}
	// One folder the commit cannot follow is enough, and so is having none that holds the package.
	absent := len(found) > 0 && !slices.ContainsFunc(found, tree.HoldsGo)
	switch {
	case slices.ContainsFunc(found, func(folder string) bool { return holdsTests(tree, folder) }):
		return testCode
	case absent || slices.ContainsFunc(found, lost):
		return outside
	}
	return ""
}

// testImports are the lines of the imports of a file that are refused.
func testImports(tree *revision.Tree, file string, own module, work workspace) ([]string, error) {
	src, err := tree.Read(file)
	if err != nil {
		return nil, err
	}
	var lines []string
	for _, imported := range gofunc.Imports(src) {
		if verdict := verdictOn(tree, imported, own, work); verdict != "" {
			lines = append(lines, line(verdict, file, imported))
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
	at, ok := tree.Follow(folder)
	return testFolder(folder) || ok && testFolder(at)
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

// replaced adds the folders that file puts in the place of modules, and refuses those outside the repository: written
// from the root of the machine, or leading above that of the repository, even to come back.
func replaced(into folders, file string, replaces []*modfile.Replace) []string {
	var refused []string
	for _, r := range replaces {
		// Another module is no folder.
		if !modfile.IsDirectoryPath(r.New.Path) {
			continue
		}
		// A folder of the repository is written from here: ./ or ../
		at := path.Join(path.Dir(file), r.New.Path)
		if !strings.HasPrefix(r.New.Path, ".") || strings.HasPrefix(at+"/", "../") {
			refused = append(refused, line(outside, file, r.New.Path))
			continue
		}
		into[r.Old.Path] = append(into[r.Old.Path], at)
	}
	return refused
}

// module is what the module of a folder knows: where its go.mod is, the folders it provides by import path, and the
// lines of those it may not name.
type module struct {
	dir     string
	folders folders
	refused []string
}

// moduleOf is the module of dir: its own folder, and those it replaces. known keeps them by the folder of the go.mod. A
// folder under no go.mod provides nothing, and so does a go.mod that is a link to no file of the commit, refused.
func moduleOf(tree *revision.Tree, known map[string]module, dir string) (module, error) {
	for !present(tree, path.Join(dir, "go.mod")) {
		if dir == "." {
			return module{dir: dir}, nil
		}
		dir = path.Dir(dir)
	}
	if m, ok := known[dir]; ok {
		return m, nil
	}
	file := path.Join(dir, "go.mod")
	if !tree.IsFile(file) {
		target, _ := tree.Link(file)
		known[dir] = module{dir: dir, refused: []string{line(outside, file, target)}}
		return known[dir], nil
	}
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

// present tells whether the commit has the file, or a link in its place.
func present(tree *revision.Tree, file string) bool {
	_, link := tree.Link(file)
	return link || tree.IsFile(file)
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
		if path.Base(file) != "go.work" || testFolder(path.Dir(file)) {
			continue
		}
		if !tree.IsFile(file) {
			target, _ := tree.Link(file)
			w.refused = append(w.refused, line(outside, file, target))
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
		// go wants a go.mod in the folder it uses: one the commit does not show is not judged.
		at := path.Join(dir, use.Path)
		if path.IsAbs(use.Path) || !tree.IsFile(path.Join(at, "go.mod")) {
			w.refused = append(w.refused, line(outside, file, use.Path))
			continue
		}
		of, err := moduleOf(tree, known, at)
		if err != nil {
			return err
		}
		w.folders.add(of.folders)
	}
	w.refused = append(w.refused, replaced(w.folders, file, work.Replace)...)
	return nil
}
