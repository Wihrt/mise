// Package layout tells which folders a repository holds as services, and the
// stack skill each one follows.
package layout

import (
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/Wihrt/mise/harness/internal/domain/catalog"
)

// Line is the stack of a folder; Stack is "none" when the folder has none, and
// Image is then not reported.
type Line struct {
	Dir   string
	Stack string
	Image bool
}

func (l Line) String() string {
	if l.Stack == "none" {
		return l.Dir + " stack=none"
	}
	image := "no"
	if l.Image {
		image = "yes"
	}
	return fmt.Sprintf("%s stack=%s image=%s", l.Dir, l.Stack, image)
}

// Roots are the service folders of a monorepo (monorepoRoot is monorepo_root of
// the root mise.toml, configRoots its config_roots), or nil for a repository
// that is not a monorepo.
func Roots(monorepoRoot bool, configRoots []string) ([]string, error) {
	if !monorepoRoot {
		return nil, nil
	}
	if len(configRoots) == 0 {
		return nil, errors.New("monorepo_root = true without config_roots in mise.toml")
	}
	for i, root := range configRoots {
		if err := checkRoot(root, configRoots[:i]); err != nil {
			return nil, err
		}
	}
	return configRoots, nil
}

func checkRoot(root string, before []string) error {
	if path.IsAbs(root) || path.Clean(root) != root || root == "." || root == ".." || strings.HasPrefix(root, "../") {
		return fmt.Errorf("config_roots entry %q must be a clean relative path inside the repository", root)
	}
	for _, other := range before {
		if other == root {
			return fmt.Errorf("config_roots entry %q is listed twice", root)
		}
		if strings.HasPrefix(root, other+"/") || strings.HasPrefix(other, root+"/") {
			return fmt.Errorf("config_roots entries %q and %q are nested", other, root)
		}
	}
	return nil
}

// Detect names the stack of dir, one line per stack, a single "none" line when
// it has neither. has reports whether a path relative to the repository exists.
func Detect(has func(rel string) bool, dir string) []Line {
	in := catalog.InDir(dir, has, func(string, string) bool { return false })
	all := catalog.All()
	image := slices.ContainsFunc(all, func(t catalog.Tool) bool { return t.Image && t.Detect(in) })
	var lines []Line
	for _, t := range all {
		if t.Kind == catalog.Stack && t.Detect(in) {
			lines = append(lines, Line{Dir: dir, Stack: t.Skill, Image: image})
		}
	}
	if lines == nil {
		lines = []Line{{Dir: dir, Stack: "none"}}
	}
	return lines
}
