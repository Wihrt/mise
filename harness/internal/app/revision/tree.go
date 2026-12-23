package revision

import (
	"errors"
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"
)

// maxNames bounds the names walked for one path, those its links lead through included: links in a loop end there.
const maxNames = 1024

// Tree is the files of a commit under a directory of its repository, as paths from there.
type Tree struct {
	git      Git
	dir, sha string
	// modes are those of git, by path; paths the same, sorted once; packages the folders with a Go file of their own.
	modes    map[string]string
	paths    []string
	packages map[string]bool
}

// Open lists the files of a commit.
func Open(git Git, dir, sha string) (*Tree, error) {
	code, list := git.Run(dir, "ls-tree", "-r", "-z", sha)
	if code != 0 {
		return nil, fmt.Errorf("git ls-tree %s failed with exit %d", sha, code)
	}
	t := &Tree{git: git, dir: dir, sha: sha, modes: map[string]string{}, packages: map[string]bool{}}
	for _, entry := range strings.Split(list, "\x00") {
		// An entry is `<mode> <type> <object>\t<path>`.
		if meta, file, ok := strings.Cut(entry, "\t"); ok {
			t.modes[file], _, _ = strings.Cut(meta, " ")
			if path.Ext(file) == ".go" {
				t.packages[path.Dir(file)] = true
			}
		}
	}
	t.paths = slices.Sorted(maps.Keys(t.modes))
	return t, nil
}

// Paths are the files, sorted; symbolic links and submodules included.
func (t *Tree) Paths() []string { return t.paths }

// Follow walks a path one name after another, as the system does, through the links of the commit, and tells where it
// leads. It is false when the commit cannot say: the path or a link leaves the tree, a link is absolute, links turn in a
// loop or are too many, a submodule is on the way.
func (t *Tree) Follow(file string) (string, bool) {
	at, todo := ".", strings.Split(file, "/")
	for range maxNames {
		if len(todo) == 0 {
			return at, true
		}
		// From a folder already walked, `..` is the one above it.
		next := path.Join(at, todo[0])
		todo = todo[1:]
		if strings.HasPrefix(next+"/", "../") || t.modes[next] == "160000" {
			return "", false
		}
		target, link := t.Link(next)
		if !link {
			at = next
			continue
		}
		if target == "" || path.IsAbs(target) {
			return "", false
		}
		todo = append(strings.Split(target, "/"), todo...)
	}
	return "", false
}

// Link is what a file of the commit leads to when it is a symbolic link; empty when git cannot tell.
func (t *Tree) Link(file string) (string, bool) {
	if t.modes[file] != "120000" {
		return "", false
	}
	target, err := t.blob(file)
	if err != nil {
		return "", true
	}
	return target, true
}

// IsFile tells whether the path leads to a file.
func (t *Tree) IsFile(file string) bool {
	at, ok := t.Follow(file)
	return ok && strings.HasPrefix(t.modes[at], "100")
}

// HoldsGo tells whether the path leads to a folder that has a Go file of its own: a package.
func (t *Tree) HoldsGo(folder string) bool {
	at, ok := t.Follow(folder)
	return ok && t.packages[at]
}

// Read is the content of a file as git stores it: no filter of the repository.
func (t *Tree) Read(file string) (string, error) {
	if !t.IsFile(file) {
		return "", errors.New(file + " is not a file of the commit")
	}
	at, _ := t.Follow(file)
	return t.blob(at)
}

func (t *Tree) blob(file string) (string, error) {
	code, text := t.git.Run(t.dir, "cat-file", "blob", t.sha+":./"+file)
	if code != 0 {
		return "", fmt.Errorf("git cat-file %s:%s failed with exit %d", t.sha, file, code)
	}
	return text, nil
}
