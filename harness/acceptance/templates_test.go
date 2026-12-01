package acceptance

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/pelletier/go-toml/v2"
)

// The repo-tooling skill ships its mise configuration as a template tree (claude/skills/repo-tooling/templates):
//
//	mise.toml                 tools, settings and the tasks that only compose others
//	mise-tasks/**             one executable file per command task of every repository
//	<part>/mise.toml          optional: what the part adds to mise.toml ([tools], [env], composing tasks)
//	<part>/mise-tasks/**      optional: the task files of the part
//
// Parts used by the tests: mutation (the common part: jq, MUTATION_BASE, MUTATION_FULL, the task mutation),
// go, py, helm (per language: test and mutation tasks, the tools they need).

func templatesRoot() string {
	return filepath.Join("..", "..", "claude", "skills", "repo-tooling", "templates")
}

// fromTemplates assembles dir the way the skill tells a user to: it copies templates/mise.toml and
// templates/mise-tasks/**, then, for each part, merges <part>/mise.toml into mise.toml and copies
// <part>/mise-tasks/**. File modes are kept. Nothing is committed.
func fromTemplates(t *testing.T, dir string, parts ...string) {
	t.Helper()
	root := templatesRoot()
	mise, err := os.ReadFile(filepath.Join(root, "mise.toml")) //nolint:gosec // G304: the template tree of this repository
	if err != nil {
		t.Fatalf("template mise.toml: %v", err)
	}
	copyTree(t, filepath.Join(root, "mise-tasks"), filepath.Join(dir, "mise-tasks"))
	merged := string(mise)
	for _, part := range parts {
		base := filepath.Join(root, part)
		if _, err := os.Stat(base); err != nil {
			t.Fatalf("template folder %s: %v", part, err)
		}
		if frag, err := os.ReadFile(filepath.Join(base, "mise.toml")); err == nil { //nolint:gosec // G304: the template tree of this repository
			if merged, err = mergeTOML(merged, string(frag), false); err != nil {
				t.Fatalf("merging %s/mise.toml: %v", part, err)
			}
		} else if !errors.Is(err, fs.ErrNotExist) {
			t.Fatal(err)
		}
		if _, err := os.Stat(filepath.Join(base, "mise-tasks")); err == nil {
			copyTree(t, filepath.Join(base, "mise-tasks"), filepath.Join(dir, "mise-tasks"))
		}
	}
	write(t, filepath.Join(dir, "mise.toml"), merged)
}

// copyTree copies the files of src into dst, keeping their modes; a missing src fails the test.
func copyTree(t *testing.T, src, dst string) {
	t.Helper()
	err := filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		content, err := os.ReadFile(path) //nolint:gosec // G304: the template tree of this repository
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if err := os.MkdirAll(filepath.Dir(target), 0o750); err != nil {
			return err
		}
		return os.WriteFile(target, content, info.Mode().Perm()) //nolint:gosec // G306: a task file keeps its executable bit
	})
	if err != nil {
		t.Fatalf("template tree %s: %v", src, err)
	}
}

// mergeMise merges a TOML fragment into the mise.toml of dir; on a conflict the fragment wins.
func mergeMise(t *testing.T, dir, fragment string) {
	t.Helper()
	path := filepath.Join(dir, "mise.toml")
	merged, err := mergeTOML(read(t, path), fragment, true)
	if err != nil {
		t.Fatalf("merging into mise.toml: %v", err)
	}
	write(t, path, merged)
}

// mergeTOML merges two TOML documents table by table. A key set in both with different values is an
// error, unless override is true, in which case extra wins.
func mergeTOML(base, extra string, override bool) (string, error) {
	var a, b map[string]any
	if err := toml.Unmarshal([]byte(base), &a); err != nil {
		return "", err
	}
	if err := toml.Unmarshal([]byte(extra), &b); err != nil {
		return "", err
	}
	if err := deepMerge(a, b, override, ""); err != nil {
		return "", err
	}
	out, err := toml.Marshal(a)
	return string(out), err
}

func deepMerge(a, b map[string]any, override bool, path string) error {
	for k, v := range b {
		old, ok := a[k]
		oldMap, oldIsMap := old.(map[string]any)
		newMap, newIsMap := v.(map[string]any)
		switch {
		case !ok:
			a[k] = v
		case oldIsMap && newIsMap:
			if err := deepMerge(oldMap, newMap, override, path+k+"."); err != nil {
				return err
			}
		case reflect.DeepEqual(old, v) || override:
			a[k] = v
		default:
			return fmt.Errorf("%s%s is defined twice with different values", path, k)
		}
	}
	return nil
}

// fillPlaceholders replaces old by repl in the mise.toml and the task files of dir, and in the names of the
// task files (a template names the task of a chart <chart>).
func fillPlaceholders(t *testing.T, dir, old, repl string) {
	t.Helper()
	var paths []string
	for _, name := range []string{"mise.toml", "mise-tasks"} {
		err := filepath.WalkDir(filepath.Join(dir, name), func(path string, d fs.DirEntry, err error) error {
			if err == nil && !d.IsDir() {
				paths = append(paths, path)
			}
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, path := range paths {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		content := strings.ReplaceAll(read(t, path), old, repl)
		if err := os.WriteFile(path, []byte(content), info.Mode().Perm()); err != nil { //nolint:gosec // G306: keeps the mode of a task file
			t.Fatal(err)
		}
		if target := strings.ReplaceAll(path, old, repl); target != path {
			if err := os.Rename(path, target); err != nil {
				t.Fatal(err)
			}
		}
	}
}

// goPin is the [tools] entry that makes a throwaway repository declare its own go, with the version this
// repository pins in .config/mise.toml.
func goPin(t *testing.T) string {
	t.Helper()
	var cfg struct {
		Tools map[string]any `toml:"tools"`
	}
	if err := toml.Unmarshal([]byte(read(t, filepath.Join("..", "..", ".config", "mise.toml"))), &cfg); err != nil {
		t.Fatal(err)
	}
	v, ok := cfg.Tools["go"].(string)
	if !ok {
		t.Fatal("no go version pinned in .config/mise.toml")
	}
	return "[tools]\ngo = \"" + v + "\"\n"
}

// insertTaskHeader adds a `#MISE <header>` line before the first #MISE line of a task file of dir.
func insertTaskHeader(t *testing.T, dir, task, header string) {
	t.Helper()
	path := filepath.Join(dir, "mise-tasks", task)
	content := read(t, path)
	i := strings.Index(content, "#MISE ")
	if i < 0 {
		t.Fatalf("task file %s has no #MISE header", task)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content[:i]+"#MISE "+header+"\n"+content[i:]), info.Mode().Perm()); err != nil { //nolint:gosec // G306: keeps the mode of a task file
		t.Fatal(err)
	}
}
