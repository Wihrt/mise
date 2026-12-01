package tooling

import (
	"errors"
	"strings"
	"testing"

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
	monoErr  error
	files    map[string]string
	readErr  map[string]error
}

func (f fakeTree) Read(_, rel string) (string, bool, error) {
	content, ok := f.files[rel]
	return content, ok, f.readErr[rel]
}

type fakeMise struct {
	cfg tooling.MiseConfig
	err error
}

func (f fakeMise) Config(string) (tooling.MiseConfig, error) { return f.cfg, f.err }

type fakePrek struct {
	hooks []tooling.Hook
	found bool
	err   error
}

func (f fakePrek) Read(string) ([]tooling.Hook, bool, error) { return f.hooks, f.found, f.err }

// conforming is a Go repository that holds the whole socle and wires every need.
func conforming() (fakeTree, fakeMise, fakePrek) {
	described := func(name string, runs ...string) tooling.Task {
		return tooling.Task{Name: name, Description: "d", Runs: runs}
	}
	tree := fakeTree{
		tracked: []string{"docs/adr/0001-x.md", "renovate.json"},
		exists:  map[string]bool{"go.mod": true, "mise.toml": true, "docs/README.md": true},
		files:   map[string]string{"MISE.md": "doc", ".adr-dir": "docs/adr\n"},
	}
	cfg := tooling.MiseConfig{
		Tools: []tooling.Tool{{Name: "prek", Requested: "0.5.10", Resolved: "0.5.10", Installed: true}},
		Tasks: map[string]tooling.Task{
			"setup": described("setup"), "lint": described("lint"), "test": described("test"),
			"check": described("check", "test", "mutation"), "mutation": described("mutation"),
			"lint:go": described("lint:go"), "t": described("t"),
		},
		Docs: "doc",
	}
	hooks := []tooling.Hook{
		{Repo: "https://x/renovate", ID: "renovate-config-validator"},
		{Repo: "local", ID: "mise-lint-go", Entry: "mise run lint:go"},
		{Repo: "local", ID: "mise-t", Entry: "mise run t"},
	}
	return tree, fakeMise{cfg: cfg}, fakePrek{hooks: hooks, found: true}
}

const socleOK = "OK mise.toml\nOK tools\nOK tasks\nOK arguments\nOK adr\nOK docs/README.md\nOK prek\nOK hooks\nOK renovate\nOK legacy\n"

func (f fakeTree) Tracked(string) ([]string, error)  { return f.tracked, f.trackErr }
func (f fakeTree) Exists(_, rel string) bool         { return f.exists[rel] }
func (f fakeTree) MonorepoRoot(string) (bool, error) { return f.monorepo, f.monoErr }

func goDecl(tests map[tooling.Need]tooling.Entry) tooling.Declaration {
	return tooling.Declaration{Languages: []string{"go"}, Layout: "single", Tests: tests}
}

var allTests = map[tooling.Need]tooling.Entry{
	"unit": {Task: "t"}, "architecture": {Task: "lint:go"}, "acceptance": {Task: "t"}, "mutation": {Task: "mutation"},
}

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
	bare := world{} // nothing the socle looks for
	tests := []struct {
		name  string
		decls fakeDecls
		w     world
		code  int
		want  string // the whole output when it ends with a newline, else a prefix
	}{
		{"no declaration", fakeDecls{}, bare, 1, "MISSING stack.toml: lancer repo-init\nFAIL\n"},
		{"read error", fakeDecls{err: boom}, bare, 2, "ERROR: boom\nFAIL\n"},
		{"invalid declaration", fakeDecls{found: true, d: tooling.Declaration{Layout: "x"}}, bare, 2, "ERROR: layout"},
		{"tracked error", fakeDecls{found: true, d: goDecl(allTests)}, with(func(w *world) { w.tree.trackErr = boom }), 2, "ERROR: boom\nFAIL\n"},
		{"monorepo error", fakeDecls{found: true, d: goDecl(allTests)}, with(func(w *world) { w.tree.monoErr = boom }), 2, "ERROR: boom\nFAIL\n"},
		{"mise error", fakeDecls{found: true, d: goDecl(allTests)}, with(func(w *world) { w.mise.err = boom }), 2, "ERROR: boom\nFAIL\n"},
		{"prek error", fakeDecls{found: true, d: goDecl(allTests)}, with(func(w *world) { w.prek.err = boom }), 2, "ERROR: boom\nFAIL\n"},
		{"MISE.md read error", fakeDecls{found: true, d: goDecl(allTests)},
			with(func(w *world) { w.tree.readErr = map[string]error{"MISE.md": boom} }), 2, "ERROR: boom\nFAIL\n"},
		{".adr-dir read error", fakeDecls{found: true, d: goDecl(allTests)},
			with(func(w *world) { w.tree.readErr = map[string]error{".adr-dir": boom} }), 2, "ERROR: boom\nFAIL\n"},
		{"pass", fakeDecls{found: true, d: goDecl(allTests)}, with(func(*world) {}), 0,
			"OK stack.toml\nOK declaration\n" + socleOK + "OK unit\nOK architecture\nOK acceptance\nOK mutation\nPASS\n"},
		{"missing need", fakeDecls{found: true, d: goDecl(map[tooling.Need]tooling.Entry{"unit": {Task: "t"}})}, with(func(*world) {}), 1,
			"OK stack.toml\nOK declaration\n" + socleOK + "OK unit\nMISSING architecture: no [tests.architecture] entry naming a task\nMISSING acceptance: no [tests.acceptance] entry naming a task\nMISSING mutation: no [tests.mutation] entry naming a task\nFAIL\n"},
		{"incoherent", fakeDecls{found: true, d: tooling.Declaration{Layout: "single"}}, with(func(*world) {}), 1,
			"OK stack.toml\nMISSING declaration: go.mod present: add \"go\" to languages\n" + socleOK + "FAIL\n"},
		{"accepted", fakeDecls{found: true, d: tooling.Declaration{Languages: []string{"go"}, Layout: "single",
			Tests:      map[tooling.Need]tooling.Entry{"unit": {Task: "t"}, "acceptance": {Task: "t"}, "mutation": {Task: "mutation"}},
			Exceptions: map[tooling.Need]string{"architecture": "why"}}}, with(func(*world) {}), 0,
			"OK stack.toml\nOK declaration\n" + socleOK + "OK unit\nACCEPTED architecture: why\nOK acceptance\nOK mutation\nPASS\n"},
		{"bare repository", fakeDecls{found: true, d: tooling.Declaration{Layout: "single"}}, bare, 1,
			"OK stack.toml\nOK declaration\nMISSING mise.toml: none of mise.toml, .config/mise.toml, .mise.toml\nOK tools\n" +
				"MISSING tasks: MISE.md is absent: mise generate task-docs\nOK arguments\nMISSING adr: .adr-dir is absent\n" +
				"MISSING docs/README.md: absent\nMISSING prek: no .pre-commit-config.yaml, .pre-commit-config.yml or prek.toml; prek is not in [tools]\n" +
				"OK hooks\nMISSING renovate: no Renovate configuration file (renovate.json, .github/renovate.json, ...)\nOK legacy\nFAIL\n"},
		{"a need names a task nothing reaches", fakeDecls{found: true, d: goDecl(map[tooling.Need]tooling.Entry{
			"unit": {Task: "t"}, "architecture": {Task: "lint:go"}, "acceptance": {Task: "setup"}, "mutation": {Task: "orphan"}})},
			with(func(w *world) {
				w.mise.cfg.Tasks["orphan"] = tooling.Task{Name: "orphan", Description: "d"}
				w.prek.hooks = w.prek.hooks[:1]
			}), 1,
			"OK stack.toml\nOK declaration\n" + socleOK +
				"MISSING unit: task t is not reached by check or a hook\nMISSING architecture: task lint:go is not reached by check or a hook\n" +
				"MISSING acceptance: task setup is not reached by check or a hook\nMISSING mutation: task orphan is not reached by check or a hook\nFAIL\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var out strings.Builder
			code := New(tt.decls, tt.w.tree, tt.w.mise, tt.w.prek, &out).Run("repo")
			if code != tt.code {
				t.Errorf("code = %d, want %d\n%s", code, tt.code, out.String())
			}
			if strings.HasSuffix(tt.want, "\n") && out.String() != tt.want || !strings.HasPrefix(out.String(), strings.TrimSuffix(tt.want, "\n")) {
				t.Errorf("output:\n%s\nwant:\n%s", out.String(), tt.want)
			}
		})
	}
}

func TestFacts(t *testing.T) {
	tests := []struct {
		name string
		tree fakeTree
		want tooling.Facts
	}{
		{"pyproject without src", fakeTree{exists: map[string]bool{"pyproject.toml": true}}, tooling.Facts{}},
		{"src without pyproject", fakeTree{exists: map[string]bool{"src": true}}, tooling.Facts{}},
		{"pyproject with src", fakeTree{exists: map[string]bool{"pyproject.toml": true, "src": true}}, tooling.Facts{PyprojectWithSrc: true}},
		{"dockerfile", fakeTree{exists: map[string]bool{"Dockerfile": true}}, tooling.Facts{Dockerfile: true}},
		{"nested chart", fakeTree{tracked: []string{"a/b/Chart.yaml"}}, tooling.Facts{Chart: true}},
		{"not a chart", fakeTree{tracked: []string{"a/NotChart.yaml", "Chart.yaml.bak"}}, tooling.Facts{}},
		{"monorepo", fakeTree{monorepo: true}, tooling.Facts{MonorepoRoot: true}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := (&Audit{tree: tt.tree}).facts("r", tt.tree.tracked)
			if err != nil || got != tt.want {
				t.Errorf("facts = %+v, %v; want %+v", got, err, tt.want)
			}
		})
	}
}

func TestSocleFacts(t *testing.T) {
	for _, name := range []string{"mise.toml", ".config/mise.toml", ".mise.toml"} {
		t.Run(name, func(t *testing.T) {
			tree, mise, prek := conforming()
			tree.exists = map[string]bool{name: true}
			got, err := New(nil, tree, mise, prek, nil).socleFacts("r", []string{"a"})
			if err != nil {
				t.Fatal(err)
			}
			if !got.MisePresent || got.DocsReadme || got.DocsFile != "doc" || !got.DocsFilePresent ||
				got.ADRDir != "docs/adr\n" || !got.ADRDirPresent || !got.PrekPresent || len(got.Hooks) != 3 ||
				len(got.Tracked) != 1 || len(got.Mise.Tasks) == 0 {
				t.Errorf("facts = %+v", got)
			}
		})
	}
	tree, mise, prek := conforming()
	tree.exists = map[string]bool{"README.md": true, "docs/README.md": true}
	got, err := New(nil, tree, mise, prek, nil).socleFacts("r", nil)
	if err != nil || got.MisePresent || !got.DocsReadme {
		t.Errorf("facts = %+v, %v", got, err)
	}
}
