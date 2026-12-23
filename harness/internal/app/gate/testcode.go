package gate

import (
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
	all, err := buildOf(tree)
	if err != nil {
		return nil, err
	}
	lines := all.refused
	for _, file := range tree.Paths() {
		if !goProduction(file) {
			continue
		}
		found, err := all.fileLines(tree, file)
		if err != nil {
			return nil, err
		}
		lines = append(lines, found...)
	}
	return lines, nil
}

// fileLines are the lines of one production Go file: where it leads when it is a link, and its imports.
func (b *build) fileLines(tree *revision.Tree, file string) ([]string, error) {
	lines := linked(tree, file)
	if !tree.IsFile(file) {
		return lines, nil
	}
	src, err := tree.Read(file)
	if err != nil {
		return nil, err
	}
	for _, imported := range gofunc.Imports(src) {
		if verdict := b.verdictOn(tree, imported); verdict != "" {
			lines = append(lines, line(verdict, file, imported))
		}
	}
	return lines, nil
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

// vendoredOf are the folders of vendor/ that hold the package of an import path, or that the commit cannot follow.
func (b *build) vendoredOf(tree *revision.Tree, imported string) []string {
	var found []string
	for _, vendor := range b.vendors {
		vendored := path.Join(vendor, imported)
		if _, ok := tree.Follow(vendored); !ok || tree.HoldsGo(vendored) {
			found = append(found, vendored)
		}
	}
	return found
}

// verdictOn judges where an import path may lead: the folders of the modules of the repository, and those of vendor/.
// Empty when nothing is wrong, as when no folder of the repository provides it.
func (b *build) verdictOn(tree *revision.Tree, imported string) string {
	found := append(b.foldersOf(imported), b.vendoredOf(tree, imported)...)
	lost := slices.ContainsFunc(found, func(folder string) bool {
		_, ok := tree.Follow(folder)
		return !ok
	})
	held := slices.ContainsFunc(found, tree.HoldsGo)
	switch {
	case !held && !lost && b.required(imported):
	case slices.ContainsFunc(found, func(folder string) bool { return holdsTests(tree, folder) }):
		return testCode
	// One folder the commit cannot follow is enough, and so is having none that holds the package.
	case lost || !held && len(found) > 0:
		return outside
	}
	return ""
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

// build is what go may build any file of the repository with. It applies the replacements and the vendor/ of its main
// module to every module, so one table serves all the files.
type build struct {
	// folders are all those that may hold a module, by module path: go picks one, the gate reads them all. A module
	// replaced by another one is there with none.
	folders map[string][]string
	// requires are the module paths a go.mod requires; vendors the vendor/ beside each go.mod and go.work.
	requires, read   map[string]bool
	vendors, refused []string
}

// buildOf reads every go.mod and go.work outside the folders of tests.
func buildOf(tree *revision.Tree) (*build, error) {
	b := &build{folders: map[string][]string{}, requires: map[string]bool{}, read: map[string]bool{}}
	for _, file := range tree.Paths() {
		if testFolder(path.Dir(file)) {
			continue
		}
		var err error
		switch path.Base(file) {
		case "go.mod":
			// One go cannot read may be a scaffold: it stops the pass only when Go code is under it.
			if err = b.module(tree, file); err != nil && !hasGo(tree, path.Dir(file)) {
				err = nil
			}
		case "go.work":
			err = b.work(tree, file)
		}
		if err != nil {
			return nil, err
		}
	}
	return b, nil
}

// hasGo tells whether production Go code is under a folder.
func hasGo(tree *revision.Tree, dir string) bool {
	return slices.ContainsFunc(tree.Paths(), func(file string) bool {
		return goProduction(file) && (dir == "." || strings.HasPrefix(file, dir+"/"))
	})
}

// prefixes are the module paths an import path starts with, the longest first.
func prefixes(imported string) []string {
	parts := strings.Split(imported, "/")
	found := make([]string, 0, len(parts))
	for dropped := range parts {
		found = append(found, strings.Join(parts[:len(parts)-dropped], "/"))
	}
	return found
}

// foldersOf are the folders of the repository that may hold the package of an import path.
func (b *build) foldersOf(imported string) []string {
	var found []string
	for _, module := range prefixes(imported) {
		for _, at := range b.folders[module] {
			found = append(found, path.Join(at, strings.TrimPrefix(imported, module)))
		}
	}
	return found
}

// required tells whether an import is of a dependency: the longest module path it starts with is one a go.mod requires,
// that no module of the repository has and no replace names.
func (b *build) required(imported string) bool {
	for _, module := range prefixes(imported) {
		if _, ours := b.folders[module]; ours {
			return false
		}
		if b.requires[module] {
			return true
		}
	}
	return false
}

// module adds what a go.mod of the commit says: the folder of its module, those it replaces, what it requires. One that
// is a link to no file of the commit is refused.
func (b *build) module(tree *revision.Tree, file string) error {
	if b.read[file] {
		return nil
	}
	dir := path.Dir(file)
	b.vendors = append(b.vendors, path.Join(dir, "vendor"))
	if !tree.IsFile(file) {
		b.refuseLink(tree, file)
		return nil
	}
	mod, err := parseGoMod(tree, file)
	if err != nil {
		return err
	}
	b.read[file] = true
	if mod.Module != nil {
		b.folders[mod.Module.Mod.Path] = append(b.folders[mod.Module.Mod.Path], dir)
	}
	for _, r := range mod.Require {
		b.requires[r.Mod.Path] = true
	}
	b.replaced(file, mod.Replace)
	return nil
}

func (b *build) refuseLink(tree *revision.Tree, file string) {
	target, _ := tree.Link(file)
	b.refused = append(b.refused, line(outside, file, target))
}

// work adds what a go.work says: the modules it uses, those of folders of tests included, and its replacements.
func (b *build) work(tree *revision.Tree, file string) error {
	if !tree.IsFile(file) {
		b.refuseLink(tree, file)
		return nil
	}
	text, err := tree.Read(file)
	if err != nil {
		return err
	}
	work, err := modfile.ParseWork(file, []byte(text), anyVersion)
	if err != nil {
		return failf("cannot read the go.work: %v", err)
	}
	dir := path.Dir(file)
	b.vendors = append(b.vendors, path.Join(dir, "vendor"))
	for _, use := range work.Use {
		// go wants a go.mod in the folder it uses: one the commit does not show is not judged.
		mod := path.Join(dir, use.Path, "go.mod")
		if path.IsAbs(use.Path) || !tree.IsFile(mod) {
			b.refused = append(b.refused, line(outside, file, use.Path))
			continue
		}
		if err := b.module(tree, mod); err != nil {
			return err
		}
	}
	b.replaced(file, work.Replace)
	return nil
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

// replaced adds the folders that file puts in the place of modules; a module named is there even with none.
func (b *build) replaced(file string, replaces []*modfile.Replace) {
	for _, r := range replaces {
		b.folders[r.Old.Path] = append(b.folders[r.Old.Path], b.folderOf(file, r.New.Path)...)
	}
}

// folderOf is the folder of the repository a replacement names: none for another module, and none for a folder outside,
// refused: written from the root of the machine, or leading above that of the repository, even to come back.
func (b *build) folderOf(file, named string) []string {
	if !modfile.IsDirectoryPath(named) {
		return nil
	}
	// A folder of the repository is written from here: ./ or ../
	at := path.Join(path.Dir(file), named)
	if !strings.HasPrefix(named, ".") || strings.HasPrefix(at+"/", "../") {
		b.refused = append(b.refused, line(outside, file, named))
		return nil
	}
	return []string{at}
}
