package local

import (
	"fmt"
	"path"
	"path/filepath"
	"strings"

	"github.com/Wihrt/mise/harness/internal/domain/catalog"
)

// Tools lists the identifiers detected at the root and in each of roots,
// once each, in catalogue order.
func Tools(has func(rel string) bool, named func(dir, name string) bool, roots []string, exposes []string, layout string) []string {
	found := map[string]bool{}
	for _, dir := range append([]string{"."}, roots...) {
		at := func(name string) bool { return has(path.Join(dir, name)) }
		below := func(name string) bool { return named(dir, name) }
		for _, t := range catalog.Detected(catalog.Inputs{Has: at, Named: below, Exposes: exposes, Layout: layout}) {
			found[t.ID] = true
		}
	}
	var out []string
	for _, t := range catalog.All() {
		if found[t.ID] {
			out = append(out, t.ID)
		}
	}
	return out
}

// Tools prints the tools detected in the repository, one per line.
func (l *Local) Tools(repo string) (int, error) {
	roots, err := l.roots(repo)
	if err != nil {
		return 2, err
	}
	has := func(rel string) bool { return l.files.Exists(filepath.Join(repo, rel)) }
	for _, root := range roots {
		if !has(root) {
			return 2, fmt.Errorf("config_roots entry %s is not a folder of the repository", root)
		}
	}
	named := func(dir, name string) bool { return l.files.HasNamed(filepath.Join(repo, dir), name) }
	for _, id := range Tools(has, named, roots, nil, "") {
		_, _ = fmt.Fprintln(l.stdout, id)
	}
	return 0, nil
}

// CatalogLines describes each entry. ok is false when a skill is missing or a
// stack entry has no row in the Detect table of repo-stack.
func CatalogLines(repo string, exists func(path string) bool, readFile func(path string) (string, error)) (lines []string, ok bool, err error) {
	if !exists(filepath.Join(repo, "claude", "skills")) {
		return nil, false, fmt.Errorf("%s has no claude/skills", repo)
	}
	table := detectSection(readFile(filepath.Join(repo, "claude", "skills", "repo-stack", "SKILL.md")))
	ok = true
	for _, t := range catalog.All() {
		diagram := "no"
		if t.Diagram {
			diagram = "yes"
		}
		lines = append(lines, fmt.Sprintf("%s kind=%s skill=%s needs=%s diagram=%s", t.ID, t.Kind, t.Skill, strings.Join(t.Needs, ","), diagram))
		if !exists(filepath.Join(repo, "claude", "skills", t.Skill, "SKILL.md")) {
			lines = append(lines, fmt.Sprintf("FAIL %s: skill %s has no SKILL.md", t.ID, t.Skill))
			ok = false
		}
		if t.Kind == catalog.Stack && !hasRow(table, t.Skill) {
			lines = append(lines, fmt.Sprintf("FAIL %s: no row naming %s in the Detect table of repo-stack", t.ID, t.Skill))
			ok = false
		}
	}
	return lines, ok, nil
}

// detectSection is the text of the ## Detect section; an unreadable file gives "".
func detectSection(text string, err error) string {
	_, after, found := strings.Cut(text, "\n## Detect")
	if err != nil || !found {
		return ""
	}
	section, _, _ := strings.Cut(after, "\n## ")
	return section
}

func hasRow(section, skill string) bool {
	for _, line := range strings.Split(section, "\n") {
		if strings.HasPrefix(line, "|") && strings.Contains(line, "`"+skill+"`") {
			return true
		}
	}
	return false
}

// Catalog prints the catalogue and returns 1 when it and the skills disagree.
func (l *Local) Catalog(repo string) (int, error) {
	lines, ok, err := CatalogLines(repo, l.files.Exists, l.files.Read)
	if err != nil {
		return 2, err
	}
	for _, line := range lines {
		_, _ = fmt.Fprintln(l.stdout, line)
	}
	if !ok {
		_, _ = fmt.Fprintln(l.stdout, "FAIL")
		return 1, nil
	}
	_, _ = fmt.Fprintln(l.stdout, "PASS")
	return 0, nil
}
