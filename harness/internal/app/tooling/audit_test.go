package tooling

import (
	"context"
	"errors"
	"maps"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Wihrt/mise/harness/internal/domain/tooling"
)

type fakeDecls struct {
	d     tooling.Declaration
	found bool
	err   error
}

func (f fakeDecls) Read(string) (tooling.Declaration, bool, error) { return f.d, f.found, f.err }

type fakeTree struct {
	tracked  []string
	trackErr error
	exists   map[string]bool
	monorepo bool
	roots    []string
	escapes  map[string]bool
	only     string // when set, only this folder is a monorepo root
	monoErr  error
	files    map[string]string
	readErr  map[string]error
}

func (f fakeTree) Escapes(_, rel string) bool { return f.escapes[rel] }

func (f fakeTree) Read(_, rel string) (string, bool, error) {
	content, ok := f.files[rel]
	return content, ok, f.readErr[rel]
}

type fakeMise struct {
	cfg  tooling.MiseConfig
	err  error
	slow bool // waits for the end of the audit
}

func (f fakeMise) Config(ctx context.Context, _ string) (tooling.MiseConfig, error) {
	if f.slow {
		<-ctx.Done()
		return tooling.MiseConfig{}, ctx.Err()
	}
	return f.cfg, f.err
}

type fakePrek struct {
	hooks []tooling.Hook
	found bool
	err   error
	asked *[]string
}

func (f fakePrek) Read(_ string, files []string) ([]tooling.Hook, error) {
	if f.asked != nil {
		*f.asked = files
	}
	return f.hooks, f.err
}

// conforming is a Go repository that holds the whole socle and wires every need.
const goTools = "[tools]\ngo = \"1.25\"\ngotestsum = \"1\"\n\"aqua:golangci/golangci-lint\" = \"2\"\n\"github:go-gremlins/gremlins\" = \"0.5.0\"\n"

func conforming() (fakeTree, fakeMise, fakePrek) {
	described := func(name string) tooling.Task { return tooling.Task{Name: name, Description: "d"} }
	suite := func(name string) tooling.Task {
		return tooling.Task{Name: name, Description: "d", Sources: []string{"src/**"}}
	}
	check := described("check")
	check.Params = []tooling.Param{{Kind: "arg", Name: "level", Env: "CHECK_LEVEL"}, {Kind: "flag", Name: "plan", Env: "CHECK_PLAN"}}
	// A monorepo folder keeps the check of before the levels, which reaches its suites; every check runs setup first.
	check.Runs = []string{"t", "mutation"}
	check.Depends = []string{"setup"}
	tree := fakeTree{
		tracked: []string{"stack.toml", "go.mod", "internal/a.go", "mise.toml", "MISE.md", ".adr-dir", "docs/README.md", ".pre-commit-config.yaml", "docs/adr/0001-x.md", "renovate.json", ".github/workflows/ci.yml"},
		exists:  map[string]bool{"stack.toml": true, "go.mod": true, "mise.toml": true, "docs/README.md": true},
		files:   map[string]string{"MISE.md": "doc", ".adr-dir": "docs/adr\n", "mise.toml": goTools, ".github/workflows/ci.yml": "mise run quality-gate"},
	}
	cfg := tooling.MiseConfig{
		Tools: []tooling.Tool{{Name: "prek", Requested: "0.5.10", Resolved: "0.5.10", Installed: true}},
		Tasks: map[string]tooling.Task{
			"setup": described("setup"), "lint": described("lint"), "test": described("test"),
			"check": check, "mutation": suite("mutation"),
			"lint:go": described("lint:go"), "t": suite("t"),
		},
		Docs:       "doc",
		CheckTasks: []string{"t", "mutation"}, CheckTasksSource: "mise.toml",
	}
	hooks := []tooling.Hook{
		{Repo: "https://x/renovate", ID: "renovate-config-validator", Rev: "v1.0.0"},
		{Repo: "local", ID: "mise-lint-go", Entry: "mise run lint:go"},
		{Repo: "local", ID: "mise-t", Entry: "mise run t"},
	}
	return tree, fakeMise{cfg: cfg}, fakePrek{hooks: hooks, found: true}
}

const socleOK = "OK mise.toml\nOK tools\nOK tasks\nOK arguments\nOK task files\nOK check\nOK check tasks\nOK adr\nOK docs/README.md\nOK prek\nOK hooks\nOK renovate\nOK legacy\n"

func (f fakeTree) Tracked(string) ([]string, error) { return f.tracked, f.trackErr }
func (f fakeTree) Exists(_, rel string) bool        { return f.exists[rel] }
func (f fakeTree) MonorepoRoot(repo string) (bool, []string, error) {
	if f.only != "" && repo != f.only {
		return false, nil, f.monoErr
	}
	return f.monorepo, f.roots, f.monoErr
}

func goDecl(tests map[string]map[tooling.Need]tooling.Entry) tooling.Declaration {
	return tooling.Declaration{Tools: []string{"go"}, Layout: "single", Tests: tests}
}

var allTests = map[string]map[tooling.Need]tooling.Entry{"go": {
	"unit": {Task: "t"}, "architecture": {Task: "lint:go"}, "acceptance": {Task: "t"}, "mutation": {Task: "mutation"},
}}

func TestRun(t *testing.T) {
	boom := errors.New("boom")
	type world struct {
		tree fakeTree
		mise fakeMise
		prek fakePrek
	}
	with := func(change func(w *world)) world {
		tree, mise, prek := conforming()
		w := world{tree, mise, prek}
		change(&w)
		return w
	}
	bare := world{tree: fakeTree{tracked: []string{"stack.toml"}}} // stack.toml and nothing else the socle looks for
	tests := []struct {
		name  string
		decls fakeDecls
		w     world
		code  int
		want  string // the whole output when it ends with a newline, else a prefix
	}{
		{"stack.toml on the disk only", fakeDecls{found: true, d: goDecl(allTests)}, world{tree: fakeTree{exists: map[string]bool{"stack.toml": true}}}, 1,
			"MISSING stack.toml: stack.toml is not tracked by git\nFAIL\n"},
		{"stack.toml tracked but gone from the disk", fakeDecls{}, bare, 1, "MISSING stack.toml: lancer repo-init\nFAIL\n"},
		{"no declaration", fakeDecls{}, world{}, 1, "MISSING stack.toml: lancer repo-init\nFAIL\n"},
		{"read error", fakeDecls{err: boom}, with(func(*world) {}), 2, "ERROR: boom\nFAIL\n"},
		{"invalid declaration", fakeDecls{found: true, d: tooling.Declaration{Layout: "x"}}, with(func(*world) {}), 2, "ERROR: layout"},
		{"tracked error", fakeDecls{found: true, d: goDecl(allTests)}, with(func(w *world) { w.tree.trackErr = boom }), 2, "ERROR: boom\nFAIL\n"},
		{"monorepo error", fakeDecls{found: true, d: goDecl(allTests)}, with(func(w *world) { w.tree.monoErr = boom }), 2, "ERROR: boom\nFAIL\n"},
		{"mise error", fakeDecls{found: true, d: goDecl(allTests)}, with(func(w *world) { w.mise.err = boom }), 2, "ERROR: boom\nFAIL\n"},
		{"prek error", fakeDecls{found: true, d: goDecl(allTests)}, with(func(w *world) { w.prek.err = boom }), 2, "ERROR: boom\nFAIL\n"},
		{"MISE.md read error", fakeDecls{found: true, d: goDecl(allTests)},
			with(func(w *world) { w.tree.readErr = map[string]error{"MISE.md": boom} }), 2, "ERROR: boom\nFAIL\n"},
		{".adr-dir read error", fakeDecls{found: true, d: goDecl(allTests)},
			with(func(w *world) { w.tree.readErr = map[string]error{".adr-dir": boom} }), 2, "ERROR: boom\nFAIL\n"},
		{"pass", fakeDecls{found: true, d: goDecl(allTests)}, with(func(*world) {}), 0,
			"OK stack.toml\nOK declaration\n" + socleOK + "OK go/unit\nOK go/architecture\nOK go/acceptance\nOK go/mutation\nOK ci\nOK dependencies\nOK setup\nPASS\n"},
		{"missing need", fakeDecls{found: true, d: goDecl(map[string]map[tooling.Need]tooling.Entry{"go": {"unit": {Task: "t"}}})}, with(func(*world) {}), 1,
			"OK stack.toml\nOK declaration\n" + socleOK + "OK go/unit\nMISSING go/architecture: no [tests.go.architecture] entry naming a task\nMISSING go/acceptance: no [tests.go.acceptance] entry naming a task\nMISSING go/mutation: no [tests.go.mutation] entry naming a task\nOK ci\nOK dependencies\nOK setup\nFAIL\n"},
		{"incoherent", fakeDecls{found: true, d: tooling.Declaration{Layout: "single"}}, with(func(*world) {}), 1,
			"OK stack.toml\nMISSING declaration: tool go detected by go.mod and cmd/ or internal/: add \"go\" to tools\n" + socleOK + "OK ci\nOK dependencies\nOK setup\nFAIL\n"},
		{"accepted", fakeDecls{found: true, d: tooling.Declaration{Tools: []string{"go"}, Layout: "single",
			Tests:      map[string]map[tooling.Need]tooling.Entry{"go": {"unit": {Task: "t"}, "acceptance": {Task: "t"}, "mutation": {Task: "mutation"}}},
			Exceptions: map[string]map[tooling.Need]string{"go": {"architecture": "why"}}}}, with(func(*world) {}), 0,
			"OK stack.toml\nOK declaration\n" + socleOK + "OK go/unit\nACCEPTED go/architecture: why\nOK go/acceptance\nOK go/mutation\nOK ci\nOK dependencies\nOK setup\nPASS\n"},
		{"bare repository", fakeDecls{found: true, d: tooling.Declaration{Layout: "single"}}, bare, 1,
			"OK stack.toml\nOK declaration\nMISSING mise.toml: none of mise.toml, .config/mise.toml, .mise.toml\nOK tools\n" +
				"MISSING tasks: MISE.md is absent: mise generate task-docs\nOK arguments\nOK task files\nMISSING check: no argument with env CHECK_LEVEL; no flag with env CHECK_PLAN\nMISSING check tasks: CHECK_TASKS is empty\nMISSING adr: .adr-dir is absent\n" +
				"MISSING docs/README.md: absent\nMISSING prek: no .pre-commit-config.yaml, .pre-commit-config.yml or prek.toml; prek is not in [tools]\n" +
				"OK hooks\nMISSING renovate: no Renovate configuration file (renovate.json, .github/renovate.json, ...)\nOK legacy\nMISSING ci: no CI step runs mise run quality-gate\nOK dependencies\nMISSING setup: no task setup\nFAIL\n"},
		{"a need names a task nothing reaches", fakeDecls{found: true, d: goDecl(map[string]map[tooling.Need]tooling.Entry{"go": {
			"unit": {Task: "t"}, "architecture": {Task: "lint:go"}, "acceptance": {Task: "lint"}, "mutation": {Task: "orphan"}}})},
			with(func(w *world) {
				w.mise.cfg.Tasks["orphan"] = tooling.Task{Name: "orphan", Description: "d"}
				w.prek.hooks = w.prek.hooks[:1]
				w.mise.cfg.CheckTasks = []string{"mutation"}
			}), 1,
			"OK stack.toml\nOK declaration\n" + socleOK +
				"MISSING go/unit: task t is not in CHECK_TASKS or run by a hook\nMISSING go/architecture: task lint:go is not in CHECK_TASKS or run by a hook\n" +
				"MISSING go/acceptance: task lint is not in CHECK_TASKS or run by a hook\nMISSING go/mutation: task orphan is not in CHECK_TASKS or run by a hook\nOK ci\nOK dependencies\nOK setup\nFAIL\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var out strings.Builder
			code := New(tt.decls, tt.w.tree, tt.w.mise, tt.w.prek, fakeManifests{}, &out).Run("repo")
			if code != tt.code {
				t.Errorf("code = %d, want %d\n%s", code, tt.code, out.String())
			}
			if strings.HasSuffix(tt.want, "\n") && out.String() != tt.want || !strings.HasPrefix(out.String(), strings.TrimSuffix(tt.want, "\n")) {
				t.Errorf("output:\n%s\nwant:\n%s", out.String(), tt.want)
			}
		})
	}
}

func TestCoherenceDetection(t *testing.T) {
	tests := []struct {
		name    string
		tracked []string
		want    string // the requirement of the MISSING line, "" for none
	}{
		{"go.mod and internal", []string{"go.mod", "internal/a.go"}, "tool go detected by"},
		{"go.mod and cmd", []string{"go.mod", "cmd/a/main.go"}, "tool go detected by"},
		{"go.mod alone", []string{"go.mod"}, ""},
		{"internal without go.mod", []string{"internal/a.go"}, ""},
		{"a go.mod in a folder", []string{"harness/go.mod", "harness/internal/a.go"}, ""},
		{"internalx is not internal", []string{"go.mod", "internalx/a.go"}, ""},
		{"pyproject with src", []string{"pyproject.toml", "src/a/b.py"}, "tool python detected by"},
		{"src is a folder", []string{"pyproject.toml", "srcx/a.py", "a/src/b.py"}, ""},
		{"dockerfile", []string{"Dockerfile"}, "tool docker detected by"},
		{"chart", []string{"Chart.yaml"}, "tool helm detected by"},
		{"nested chart", []string{"a/b/Chart.yaml"}, "tool helm detected by"},
		{"not a chart", []string{"a/NotChart.yaml", "Chart.yaml.bak"}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			lines, err := (&Audit{tree: fakeTree{tracked: tt.tracked}}).coherence("r", tooling.Declaration{Layout: "single"}, tt.tracked)
			if err != nil {
				t.Fatal(err)
			}
			got := ""
			if lines[0].Kind == tooling.Missing {
				got = lines[0].Detail
			}
			if tt.want == "" && got != "" || !strings.HasPrefix(got, tt.want) {
				t.Errorf("lines = %v, want %q", lines, tt.want)
			}
		})
	}
	t.Run("monorepo root", func(t *testing.T) {
		lines, err := (&Audit{tree: fakeTree{monorepo: true}}).coherence("r", tooling.Declaration{Layout: "single"}, nil)
		if err != nil || len(lines) != 1 || lines[0].Requirement != "declaration" || lines[0].Kind != tooling.Missing {
			t.Errorf("lines = %v, %v", lines, err)
		}
	})
}

func TestSocleFacts(t *testing.T) {
	for _, name := range []string{"mise.toml", ".config/mise.toml", ".mise.toml"} {
		t.Run(name, func(t *testing.T) {
			tree, mise, prek := conforming()
			tree.tracked, tree.exists = []string{name, "MISE.md", ".adr-dir", ".pre-commit-config.yaml"}, nil
			got, err := New(nil, tree, mise, prek, fakeManifests{}, nil).socleFacts(context.Background(), "r", tree.tracked)
			if err != nil {
				t.Fatal(err)
			}
			if !got.MisePresent || got.DocsReadme || got.DocsFile != "doc" || !got.DocsFilePresent ||
				got.ADRDir != "docs/adr\n" || !got.ADRDirPresent || !got.PrekPresent || len(got.Hooks) != 3 ||
				len(got.Tracked) != 4 || len(got.Mise.Tasks) == 0 || len(got.Untracked) != 0 {
				t.Errorf("facts = %+v", got)
			}
		})
	}
	t.Run("docs/README.md", func(t *testing.T) {
		tree, mise, prek := conforming()
		tree.tracked = []string{"docs/README.md"}
		got, err := New(nil, tree, mise, prek, fakeManifests{}, nil).socleFacts(context.Background(), "r", tree.tracked)
		if err != nil || got.MisePresent || !got.DocsReadme || got.DocsFilePresent || got.ADRDirPresent || got.PrekPresent {
			t.Errorf("facts = %+v, %v", got, err)
		}
	})
	t.Run("files on the disk only are named, not read", func(t *testing.T) {
		tree, mise, prek := conforming()
		asked := []string{}
		prek.asked = &asked
		tree.tracked = nil
		tree.exists = map[string]bool{"mise.toml": true, "MISE.md": true, ".adr-dir": true, "docs/README.md": true, "prek.toml": true,
			".github/renovate.json": true, "README.md": true}
		tree.files = map[string]string{"MISE.md": "doc", ".adr-dir": "docs/adr"}
		got, err := New(nil, tree, mise, prek, fakeManifests{}, nil).socleFacts(context.Background(), "r", nil)
		want := []string{"mise.toml", "prek.toml", ".github/renovate.json", "MISE.md", ".adr-dir", "docs/README.md"}
		if err != nil || !reflect.DeepEqual(got.Untracked, want) {
			t.Fatalf("Untracked = %v, %v; want %v", got.Untracked, err, want)
		}
		if got.MisePresent || got.DocsFilePresent || got.DocsFile != "" || got.ADRDirPresent || got.ADRDir != "" || got.DocsReadme || got.PrekPresent || got.Hooks != nil {
			t.Errorf("an untracked file counted: %+v", got)
		}
	})
	t.Run("prek reads the tracked configuration files in prek's order", func(t *testing.T) {
		tree, mise, prek := conforming()
		asked := []string{}
		prek.asked = &asked
		tree.tracked = []string{".pre-commit-config.yaml", "prek.toml", "other.yaml"}
		if _, err := New(nil, tree, mise, prek, fakeManifests{}, nil).socleFacts(context.Background(), "r", tree.tracked); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(asked, []string{"prek.toml", ".pre-commit-config.yaml"}) {
			t.Errorf("prek was given %v", asked)
		}
	})
	t.Run("a file that cannot be read is an error", func(t *testing.T) {
		tree, mise, prek := conforming()
		tree.readErr = map[string]error{"MISE.md": errors.New("boom")}
		if _, err := New(nil, tree, mise, prek, fakeManifests{}, nil).socleFacts(context.Background(), "r", tree.tracked); err == nil {
			t.Error("want an error")
		}
	})
}

// folderDecls answers per folder: the declaration of a repository path, if any.
type folderDecls map[string]tooling.Declaration

func (f folderDecls) Read(repo string) (tooling.Declaration, bool, error) {
	d, ok := f[repo]
	return d, ok, nil
}

func TestRunWalksAMonorepo(t *testing.T) {
	root := goDecl(allTests)
	root.Layout = "monorepo"
	partial := goDecl(map[string]map[tooling.Need]tooling.Entry{"go": {"unit": {Task: "t"}}})
	boom := errors.New("boom")
	tests := []struct {
		name  string
		decls folderDecls
		tree  func(*fakeTree)
		code  int
		want  string // lines that must appear, one per line; the folders' lines are prefixed
		not   string // text that must not appear
	}{
		{"every folder tooled", folderDecls{"r": root, "r/a": goDecl(allTests), "r/b": goDecl(allTests)}, nil, 0,
			"OK a/go/unit\nOK a/go/mutation\nOK b/go/unit\nOK b/go/mutation\nPASS\n", "MISSING"},
		{"one folder is not", folderDecls{"r": root, "r/a": goDecl(allTests), "r/b": partial}, nil, 1,
			"OK a/go/unit\nOK b/go/unit\nMISSING b/go/architecture: no [tests.go.architecture] entry naming a task\n", "MISSING a/"},
		{"a folder without stack.toml", folderDecls{"r": root, "r/a": goDecl(allTests)}, nil, 1,
			"OK a/go/mutation\nMISSING b/stack.toml: lancer repo-init\nFAIL\n", ""},
		{"a folder with an invalid declaration", folderDecls{"r": root, "r/a": goDecl(allTests), "r/b": {Layout: "x"}}, nil, 2,
			"ERROR: b: layout", ""},
		{"config_roots is not valid", folderDecls{"r": root}, func(f *fakeTree) { f.roots = []string{"../out"} }, 2,
			"ERROR: config_roots entry", ""},
		{"a config_roots entry resolves outside the repository", folderDecls{"r": root}, func(f *fakeTree) { f.escapes = map[string]bool{"b": true} }, 2,
			`ERROR: config_roots entry "b" resolves outside the repository`, ""},
		{"monorepo_root is unreadable", folderDecls{"r": root}, func(f *fakeTree) { f.monoErr = boom }, 2, "ERROR: boom", ""},
		{"a folder with a config outside config_roots", folderDecls{"r": root, "r/a": goDecl(allTests), "r/b": goDecl(allTests)},
			func(f *fakeTree) { f.tracked = append(f.tracked, "c/stack.toml", "a/mise.toml", "b/x/stack.toml") }, 1,
			"MISSING c/config_roots: folder not listed in config_roots of the root mise.toml\nFAIL\n", "MISSING a/"},
		{"tracked files cannot be read", folderDecls{"r": root, "r/a": goDecl(allTests), "r/b": goDecl(allTests)},
			func(f *fakeTree) { f.trackErr = boom }, 2, "ERROR: boom", ""},
		{"a single layout is not walked", folderDecls{"r": goDecl(allTests), "r/a": partial}, func(f *fakeTree) { f.monorepo = false; f.tracked = append(f.tracked, "c/stack.toml") }, 0,
			"OK go/unit\nPASS\n", "a/"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tree, mise, prek := conforming()
			tree.monorepo, tree.roots, tree.only = true, []string{"a", "b"}, "r"
			if tt.tree != nil {
				tt.tree(&tree)
			}
			var out strings.Builder
			code := New(tt.decls, tree, mise, prek, fakeManifests{}, &out).Run("r")
			if code != tt.code {
				t.Errorf("code = %d, want %d\n%s", code, tt.code, out.String())
			}
			for _, w := range strings.SplitAfter(tt.want, "\n") {
				if !strings.Contains(out.String(), w) {
					t.Errorf("output lacks %q:\n%s", w, out.String())
				}
			}
			if tt.not != "" && strings.Contains(out.String(), tt.not) {
				t.Errorf("output holds %q:\n%s", tt.not, out.String())
			}
		})
	}
}

func TestTextAndAuditor(t *testing.T) {
	tree, mise, prek := conforming()
	pass := New(fakeDecls{found: true, d: goDecl(allTests)}, tree, mise, prek, fakeManifests{}, nil)
	if code, text := pass.Text("r"); code != 0 || !strings.HasSuffix(text, "OK go/mutation\nOK ci\nOK dependencies\nOK setup\nPASS\n") {
		t.Errorf("Text = %d, %q", code, text)
	}
	failing := New(fakeDecls{found: true, d: goDecl(map[string]map[tooling.Need]tooling.Entry{"go": {"unit": {Task: "t"}}})}, tree, mise, prek, fakeManifests{}, nil)
	ok, missing, err := NewAuditor(failing).Audit("r")
	wantMissing := []string{
		"MISSING go/architecture: no [tests.go.architecture] entry naming a task",
		"MISSING go/acceptance: no [tests.go.acceptance] entry naming a task",
		"MISSING go/mutation: no [tests.go.mutation] entry naming a task",
	}
	if ok || err != nil || !reflect.DeepEqual(missing, wantMissing) {
		t.Errorf("Audit = %v, %v, %v", ok, missing, err)
	}
	ok, missing, err = NewAuditor(pass).Audit("r")
	if !ok || err != nil || len(missing) != 0 {
		t.Errorf("Audit of a tooled repo = %v, %v, %v", ok, missing, err)
	}
	broken := New(fakeDecls{err: errors.New("boom")}, tree, mise, prek, fakeManifests{}, nil)
	if ok, missing, err := NewAuditor(broken).Audit("r"); ok || missing != nil || err == nil || err.Error() != "boom" {
		t.Errorf("Audit of a broken repo = %v, %v, %v", ok, missing, err)
	}
	if code, text := broken.Text("r"); code != 2 || text != "ERROR: boom\nFAIL\n" {
		t.Errorf("Text = %d, %q", code, text)
	}
}

func TestAServiceIsNotJudgedOnTheRootsFiles(t *testing.T) {
	root := goDecl(allTests)
	root.Layout = "monorepo"
	tree, mise, prek := conforming()
	tree.monorepo, tree.roots, tree.only = true, []string{"a"}, "r"
	tree.tracked = []string{"stack.toml", "go.mod", "mise.toml"} // no MISE.md, adr, README, prek, Renovate
	var out strings.Builder
	New(folderDecls{"r": root, "r/a": goDecl(allTests)}, tree, mise, prek, fakeManifests{}, &out).Run("r")
	for _, l := range strings.Split(out.String(), "\n") {
		for _, row := range []string{"adr", "docs/README.md", "prek", "renovate", "legacy"} {
			if strings.HasPrefix(l, "MISSING a/"+row) || strings.HasPrefix(l, "OK a/"+row) {
				t.Errorf("the service is judged on %s: %q", row, l)
			}
		}
	}
	for _, row := range []string{"MISSING adr", "MISSING docs/README.md", "MISSING prek", "MISSING renovate"} {
		if !strings.Contains(out.String(), row) {
			t.Errorf("the root is judged on %q:\n%s", row, out.String())
		}
	}
	if !strings.Contains(out.String(), "OK a/mise.toml") || !strings.Contains(out.String(), "OK a/go/mutation") {
		t.Errorf("the service keeps its own rows and needs:\n%s", out.String())
	}
}

func TestAnAuditThatTakesTooLongIsAnError(t *testing.T) {
	tree, mise, prek := conforming()
	mise.slow = true
	audit := New(fakeDecls{found: true, d: goDecl(allTests)}, tree, mise, prek, fakeManifests{}, nil).Bounded(20 * time.Millisecond)
	start := time.Now()
	code, text := audit.Text("r")
	if code != 2 || text != "ERROR: audit timed out\nFAIL\n" {
		t.Errorf("Text = %d, %q", code, text)
	}
	if time.Since(start) > 5*time.Second {
		t.Error("the audit did not stop at its bound")
	}
	if _, _, err := NewAuditor(audit).Audit("r"); err == nil || err.Error() != "audit timed out" {
		t.Errorf("the guard's audit: %v", err)
	}
}

func TestAnAuditThatFailsInTimeKeepsItsError(t *testing.T) {
	tree, mise, prek := conforming()
	mise.err = errors.New("boom")
	if code, text := New(fakeDecls{found: true, d: goDecl(allTests)}, tree, mise, prek, fakeManifests{}, nil).Text("r"); code != 2 || text != "ERROR: boom\nFAIL\n" {
		t.Errorf("Text = %d, %q", code, text)
	}
}

func TestDefaultBound(t *testing.T) {
	if New(nil, nil, nil, nil, nil, nil).timeout != 20*time.Second {
		t.Error("the audit is bounded to 20 seconds")
	}
}

func TestOnlyTrackedSourcesOfMiseCount(t *testing.T) {
	tree, mise, prek := conforming()
	tool := tooling.Tool{Name: "prek", Requested: "0.5.10", Resolved: "0.5.10", Installed: true, Source: "mise.local.toml"}
	mise.cfg.Tools = []tooling.Tool{tool}
	for name, task := range mise.cfg.Tasks {
		task.Source = "mise.toml"
		mise.cfg.Tasks[name] = task
	}
	mise.cfg.Tasks["lint:go"] = tooling.Task{Name: "lint:go", Description: "d", Source: "mise-tasks/lint/go"} // untracked file
	var out strings.Builder
	New(fakeDecls{found: true, d: goDecl(allTests)}, tree, mise, prek, fakeManifests{}, &out).Run("r")
	got := out.String()
	for _, w := range []string{
		"MISSING mise.toml: mise-tasks/lint/go is not tracked by git: its tools, tasks and CHECK_TASKS do not count; mise.local.toml is a local configuration: its tools, tasks and CHECK_TASKS do not count",
		"MISSING prek: prek is not in [tools]",
		"MISSING go/architecture: task lint:go does not exist",
	} {
		if !strings.Contains(got, w) {
			t.Errorf("output lacks %q:\n%s", w, got)
		}
	}
}

// shellWorld is the conforming repository with a task file that runs both tools, wired by a hook.
func shellWorld() (fakeTree, fakeMise, fakePrek) {
	tree, mise, prek := conforming()
	tree.tracked = append(tree.tracked, "mise-tasks/lint/shell")
	tree.files["mise-tasks/lint/shell"] = "shellcheck x\nshfmt x\n"
	mise.cfg.Tools = append(mise.cfg.Tools,
		tooling.Tool{Name: "shellcheck", Requested: "1.0.0", Resolved: "1.0.0", Installed: true},
		tooling.Tool{Name: "shfmt", Requested: "1.0.0", Resolved: "1.0.0", Installed: true})
	mise.cfg.Tasks["lint:shell"] = tooling.Task{Name: "lint:shell", Description: "d", File: "mise-tasks/lint/shell"}
	prek.hooks = append(prek.hooks, tooling.Hook{Repo: "local", ID: "s", Entry: "mise run lint:shell"})
	return tree, mise, prek
}

func TestShellRowReadsTheTrackedTaskFiles(t *testing.T) {
	run := func(tree fakeTree, mise fakeMise, prek fakePrek) (int, string) {
		var out strings.Builder
		code := New(fakeDecls{found: true, d: goDecl(allTests)}, tree, mise, prek, fakeManifests{}, &out).Run("repo")
		return code, out.String()
	}
	tree, mise, prek := shellWorld()
	if code, out := run(tree, mise, prek); code != 0 || !strings.Contains(out, "OK shell\n") {
		t.Errorf("code %d:\n%s", code, out)
	}

	tree, mise, prek = shellWorld()
	tree.readErr = map[string]error{"mise-tasks/lint/shell": errors.New("boom")}
	if code, out := run(tree, mise, prek); code != 2 || !strings.Contains(out, "boom") {
		t.Errorf("a task file that cannot be read: code %d:\n%s", code, out)
	}

	// a task file git does not track is not read, does not make the row due, and the task files row says so
	tree, mise, prek = shellWorld()
	tree.tracked = slices.DeleteFunc(tree.tracked, func(f string) bool { return f == "mise-tasks/lint/shell" })
	tree.readErr = map[string]error{"mise-tasks/lint/shell": errors.New("must not be read")}
	code, out := run(tree, mise, prek)
	if code != 1 || strings.Contains(out, " shell") || !strings.Contains(out, "MISSING task files: mise-tasks/lint/shell is not tracked by git") {
		t.Errorf("an untracked task file: code %d:\n%s", code, out)
	}
}

func TestAServiceIsHeldToFixedRevisionsOnItsOwnHooks(t *testing.T) {
	root := goDecl(allTests)
	root.Layout = "monorepo"
	run := func(serviceRev string) string {
		tree, mise, _ := conforming()
		tree.monorepo, tree.roots, tree.only = true, []string{"a"}, "r"
		prek := fakePrek{found: true, hooks: []tooling.Hook{{Repo: "https://x/typos", ID: "typos", Rev: serviceRev}}}
		var out strings.Builder
		New(folderDecls{"r": root, "r/a": goDecl(allTests)}, tree, mise, prek, fakeManifests{}, &out).Run("r")
		return out.String()
	}
	if out := run("v1.0.0"); !strings.Contains(out, "OK a/hooks\n") {
		t.Errorf("a fixed revision in a service:\n%s", out)
	}
	if out := run("main"); !strings.Contains(out, "MISSING a/hooks: https://x/typos is pinned to main, a moving revision") {
		t.Errorf("a moving revision in a service:\n%s", out)
	}
}

func TestGoRepoLackingToolsAndSetupIsMissingThem(t *testing.T) {
	tree, mise, prek := conforming()
	tree.files["mise.toml"] = "[tools]\ngo = \"1.25\"\n\"github:go-gremlins/gremlins\" = \"0.5.0\"\n"
	tasks := mise.cfg.Tasks
	tasks["check"] = tooling.Task{Name: "check", Description: "d", Runs: []string{"test", "mutation"}}
	_, text := New(fakeDecls{found: true, d: goDecl(allTests)}, tree, mise, prek, fakeManifests{}, nil).Text("r")
	for _, want := range []string{"MISSING dependency: gotestsum (mise, for go)\n", "MISSING dependency: golangci-lint (mise, for go)\n", "MISSING setup: check does not depend on setup\n"} {
		if !strings.Contains(text, want) {
			t.Errorf("output lacks %q:\n%s", want, text)
		}
	}
	if strings.Contains(text, "gremlins") || strings.Contains(text, "dependency: go ") {
		t.Errorf("declared tools are reported missing:\n%s", text)
	}
}

func TestDependencyPackagesComeFromPyproject(t *testing.T) {
	tree, mise, prek := conforming()
	tree.tracked = append(tree.tracked, "pyproject.toml", "src/x.py")
	tree.files["pyproject.toml"] = "[dependency-groups]\ndev = [\"pytest>=8\", {include-group = \"x\"}]\n"
	tree.files["mise.toml"] = "[tools]\nuv = \"1\"\nruff = \"1\"\nty = \"1\"\n"
	mise.cfg.Tasks["setup"] = tooling.Task{Name: "setup", Description: "d", Body: "uv sync --frozen"}
	d := tooling.Declaration{Tools: []string{"python"}, Layout: "single"}
	_, text := New(fakeDecls{found: true, d: d}, tree, mise, prek, fakeManifests{}, nil).Text("r")
	if !strings.Contains(text, "MISSING dependency: pytest-gremlins (pyproject, for python)\n") {
		t.Errorf("pytest-gremlins is not reported missing:\n%s", text)
	}
	if strings.Contains(text, "dependency: pytest ") || strings.Contains(text, "project packages") {
		t.Errorf("a provided dependency is reported missing:\n%s", text)
	}
}

func TestBrokenPyprojectIsAnError(t *testing.T) {
	tree, mise, prek := conforming()
	tree.tracked = append(tree.tracked, "pyproject.toml")
	tree.files["pyproject.toml"] = "[dependency-groups\n"
	code, _ := New(fakeDecls{found: true, d: goDecl(allTests)}, tree, mise, prek, fakeManifests{}, nil).Text("r")
	if code != 2 {
		t.Errorf("code = %d, want 2", code)
	}
}

func TestBrokenMiseConfigIsAnError(t *testing.T) {
	tree, mise, prek := conforming()
	tree.files["mise.toml"] = "[tools\n"
	code, _ := New(fakeDecls{found: true, d: goDecl(allTests)}, tree, mise, prek, fakeManifests{}, nil).Text("r")
	if code != 2 {
		t.Errorf("code = %d, want 2", code)
	}
}

func TestDependencyReadErrorsAreErrors(t *testing.T) {
	for _, file := range []string{"mise.toml", "pyproject.toml"} {
		tree, mise, prek := conforming()
		tree.tracked = append(tree.tracked, "pyproject.toml")
		tree.readErr = map[string]error{file: errors.New("boom")}
		code, _ := New(fakeDecls{found: true, d: goDecl(allTests)}, tree, mise, prek, fakeManifests{}, nil).Text("r")
		if code != 2 {
			t.Errorf("%s: code = %d, want 2", file, code)
		}
	}
}

// dirTree gives each folder its own mise.toml.
type dirTree struct {
	fakeTree
	mise map[string]string
}

func (d dirTree) Read(repo, rel string) (string, bool, error) {
	if rel == "mise.toml" {
		body, ok := d.mise[repo]
		return body, ok, nil
	}
	return d.fakeTree.Read(repo, rel)
}

func serviceAudit(t *testing.T, service string, miseByFolder map[string]string) string {
	t.Helper()
	root := goDecl(allTests)
	root.Layout = "monorepo"
	tree, mise, prek := conforming()
	tree.monorepo, tree.roots, tree.only = true, []string{service}, "r"
	var out strings.Builder
	New(folderDecls{"r": root, "r/" + service: goDecl(allTests)}, dirTree{tree, miseByFolder}, mise, prek, fakeManifests{}, &out).Run("r")
	return out.String()
}

func TestAServiceIsJudgedOnItsDependenciesWithTheToolsOfItsParents(t *testing.T) {
	const bare = "[tools]\njq = \"1\"\n"
	out := serviceAudit(t, "a", map[string]string{"r": bare, "r/a": bare})
	if !strings.Contains(out, "MISSING a/dependency: gremlins (mise, for go)") || strings.Contains(out, "OK a/dependencies") {
		t.Errorf("a service declaring nothing:\n%s", out)
	}
	out = serviceAudit(t, "a", map[string]string{"r": goTools, "r/a": bare})
	if !strings.Contains(out, "OK a/dependencies") {
		t.Errorf("the root declares the tools:\n%s", out)
	}
	out = serviceAudit(t, "x/a", map[string]string{"r": bare, "r/x": goTools, "r/x/a": bare})
	if !strings.Contains(out, "OK x/a/dependencies") {
		t.Errorf("an intermediate folder declares the tools:\n%s", out)
	}
	out = serviceAudit(t, "a", map[string]string{"r": bare, "r/a": goTools})
	if !strings.Contains(out, "OK a/dependencies") || strings.Contains(out, "a/setup") {
		t.Errorf("the service declares the tools, and has no setup row:\n%s", out)
	}
}

// fakeManifests reads the test files line by line: "key = value" in [tools], the quoted
// strings of "group = [...]" in [dependency-groups]; a table header without its bracket is broken.
type fakeManifests struct{}

var quoted = regexp.MustCompile(`"([^"]+)"`)

// CICommands reads a CI file as one command: its content.
func (fakeManifests) CICommands(_, body string) ([]string, error) {
	if err := broken(body); err != nil {
		return nil, err
	}
	return []string{body}, nil
}

func broken(body string) error {
	for _, l := range strings.Split(body, "\n") {
		if strings.HasPrefix(l, "[") && !strings.Contains(l, "]") {
			return errors.New("broken table")
		}
	}
	return nil
}

func (fakeManifests) MiseTools(body string) ([]string, error) {
	var names []string
	for _, l := range strings.Split(body, "\n") {
		if key, _, ok := strings.Cut(l, " = "); ok {
			names = append(names, strings.Trim(key, "\""))
		}
	}
	return names, broken(body)
}

func (fakeManifests) GroupPackages(body string) ([]string, error) {
	var pkgs []string
	for _, l := range strings.Split(body, "\n") {
		if _, list, ok := strings.Cut(l, " = ["); ok {
			for _, m := range quoted.FindAllStringSubmatch(list, -1) {
				pkgs = append(pkgs, m[1])
			}
		}
	}
	return pkgs, broken(body)
}

func TestCoherenceIgnoresTheServicesOfAMonorepo(t *testing.T) {
	tree := fakeTree{monorepo: true, roots: []string{"svc", "./deep/svc"}}
	decl := tooling.Declaration{Layout: "monorepo"}
	for name, want := range map[string]string{
		"svc/charts/x/Chart.yaml":      "",
		"deep/svc/charts/x/Chart.yaml": "",
		"svcx/Chart.yaml":              "tool helm detected by",
		"charts/x/Chart.yaml":          "tool helm detected by",
	} {
		lines, err := (&Audit{tree: tree}).coherence("r", decl, []string{name})
		if err != nil {
			t.Fatal(err)
		}
		got := ""
		if len(lines) > 0 {
			got = lines[0].String()
		}
		if want == "" && got != "OK declaration" || want != "" && !strings.Contains(got, want) {
			t.Errorf("%s: %q, want %q", name, got, want)
		}
	}
}

func TestRunJudgesTheCIFilesOfTheRoot(t *testing.T) {
	boom := errors.New("boom")
	tests := []struct {
		name  string
		files map[string]string
		read  map[string]error
		code  int
		want  string
	}{
		{"a workflow runs the gate", map[string]string{".github/workflows/ci.yml": "mise run quality-gate"}, nil, 0, "OK ci\n"},
		{"a gitlab job runs the gate", map[string]string{".github/workflows/ci.yml": "mise run lint", ".gitlab-ci.yml": "mise run quality-gate"}, nil, 0, "OK ci\n"},
		{"no file runs the gate", map[string]string{".github/workflows/ci.yml": "mise run lint"}, nil, 1, "MISSING ci: no CI step runs mise run quality-gate\n"},
		{"unreadable file", map[string]string{".github/workflows/ci.yml": "x"}, map[string]error{".github/workflows/ci.yml": boom}, 2, "ERROR: boom\n"},
		{"broken file", map[string]string{".github/workflows/ci.yml": "[x"}, nil, 2, "ERROR: .github/workflows/ci.yml: broken table\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tree, mise, prek := conforming()
			tree.tracked = slices.DeleteFunc(tree.tracked, func(f string) bool { return f == ".github/workflows/ci.yml" })
			for file := range tt.files {
				tree.tracked = append(tree.tracked, file)
			}
			tree.files = map[string]string{"MISE.md": "doc", ".adr-dir": "docs/adr\n", "mise.toml": goTools}
			maps.Copy(tree.files, tt.files)
			tree.readErr = tt.read
			var out strings.Builder
			code := New(fakeDecls{found: true, d: goDecl(allTests)}, tree, mise, prek, fakeManifests{}, &out).Run("repo")
			if code != tt.code || !strings.Contains(out.String(), tt.want) {
				t.Errorf("code = %d, want %d, with %q:\n%s", code, tt.code, tt.want, out.String())
			}
		})
	}
}
