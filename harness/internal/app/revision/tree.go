package revision

import (
	"errors"
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"
)

// maxLinks bounds the symbolic links followed for one path.
const maxLinks = 40

// Tree is the files of a commit under a directory of its repository, as paths from there.
type Tree struct {
	git      Git
	dir, sha string
	// modes are those of git, by path.
	modes map[string]string
}

// Open lists the files of a commit.
func Open(git Git, dir, sha string) (*Tree, error) {
	code, list := git.Run(dir, "ls-tree", "-r", "-z", sha)
	if code != 0 {
		return nil, fmt.Errorf("git ls-tree %s failed with exit %d", sha, code)
	}
	t := &Tree{git: git, dir: dir, sha: sha, modes: map[string]string{}}
	for _, entry := range strings.Split(list, "\x00") {
		// An entry is `<mode> <type> <object>\t<path>`.
		if meta, file, ok := strings.Cut(entry, "\t"); ok {
			t.modes[file], _, _ = strings.Cut(meta, " ")
		}
	}
	return t, nil
}

// Paths are the files, sorted; symbolic links and submodules included.
func (t *Tree) Paths() []string { return slices.Sorted(maps.Keys(t.modes)) }

// Resolve follows the symbolic links of the commit that a path goes through. A link that leaves the tree stays.
func (t *Tree) Resolve(file string) string {
	for range maxLinks {
		next, followed := t.follow(file)
		if !followed {
			break
		}
		file = next
	}
	return file
}

// follow replaces the first symbolic link on the way to file by what it leads to.
func (t *Tree) follow(file string) (string, bool) {
	parts := strings.Split(file, "/")
	for i := range parts {
		link := strings.Join(parts[:i+1], "/")
		if t.modes[link] != "120000" {
			continue
		}
		target, err := t.blob(link)
		if err != nil || path.IsAbs(target) {
			break
		}
		return path.Join(path.Dir(link), target, strings.Join(parts[i+1:], "/")), true
	}
	return file, false
}

// IsFile tells whether the path leads to a file.
func (t *Tree) IsFile(file string) bool { return strings.HasPrefix(t.modes[t.Resolve(file)], "100") }

// Holds tells whether the commit has a file under the folder, or under the one its links lead to.
func (t *Tree) Holds(folder string) bool {
	under := t.Resolve(folder) + "/"
	return slices.ContainsFunc(t.Paths(), func(file string) bool { return strings.HasPrefix(file, under) })
}

// Read is the content of a file as git stores it: no filter of the repository.
func (t *Tree) Read(file string) (string, error) {
	if !t.IsFile(file) {
		return "", errors.New(file + " is not a file of the commit")
	}
	return t.blob(t.Resolve(file))
}

func (t *Tree) blob(file string) (string, error) {
	code, text := t.git.Run(t.dir, "cat-file", "blob", t.sha+":./"+file)
	if code != 0 {
		return "", fmt.Errorf("git cat-file %s:%s failed with exit %d", t.sha, file, code)
	}
	return text, nil
}
