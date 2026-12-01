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
}

func (f fakeTree) Tracked(string) ([]string, error)  { return f.tracked, f.trackErr }
func (f fakeTree) Exists(_, rel string) bool         { return f.exists[rel] }
func (f fakeTree) MonorepoRoot(string) (bool, error) { return f.monorepo, f.monoErr }

func goDecl(tests map[tooling.Need]tooling.Entry) tooling.Declaration {
	return tooling.Declaration{Languages: []string{"go"}, Layout: "single", Tests: tests}
}

var allTests = map[tooling.Need]tooling.Entry{
	"unit": {Task: "t"}, "architecture": {Task: "t"}, "acceptance": {Task: "t"}, "mutation": {Task: "m"},
}

func TestRun(t *testing.T) {
	boom := errors.New("boom")
	tests := []struct {
		name  string
		decls fakeDecls
		tree  fakeTree
		code  int
		want  string
	}{
		{"no declaration", fakeDecls{}, fakeTree{}, 1, "MISSING stack.toml: lancer repo-init\nFAIL\n"},
		{"read error", fakeDecls{err: boom}, fakeTree{}, 2, "ERROR: boom\nFAIL\n"},
		{"invalid declaration", fakeDecls{found: true, d: tooling.Declaration{Layout: "x"}}, fakeTree{}, 2, "ERROR: layout"},
		{"tracked error", fakeDecls{found: true, d: goDecl(allTests)}, fakeTree{trackErr: boom}, 2, "ERROR: boom\nFAIL\n"},
		{"monorepo error", fakeDecls{found: true, d: goDecl(allTests)}, fakeTree{monoErr: boom}, 2, "ERROR: boom\nFAIL\n"},
		{"pass", fakeDecls{found: true, d: goDecl(allTests)}, fakeTree{exists: map[string]bool{"go.mod": true}}, 0,
			"OK stack.toml\nOK declaration\nOK unit\nOK architecture\nOK acceptance\nOK mutation\nPASS\n"},
		{"missing need", fakeDecls{found: true, d: goDecl(map[tooling.Need]tooling.Entry{"unit": {Task: "t"}})}, fakeTree{}, 1,
			"OK stack.toml\nOK declaration\nOK unit\nMISSING architecture: no [tests.architecture] entry naming a task\nMISSING acceptance: no [tests.acceptance] entry naming a task\nMISSING mutation: no [tests.mutation] entry naming a task\nFAIL\n"},
		{"incoherent", fakeDecls{found: true, d: tooling.Declaration{Layout: "single"}}, fakeTree{exists: map[string]bool{"go.mod": true}}, 1,
			"OK stack.toml\nMISSING declaration: go.mod present: add \"go\" to languages\nFAIL\n"},
		{"accepted", fakeDecls{found: true, d: tooling.Declaration{Languages: []string{"go"}, Layout: "single",
			Tests:      map[tooling.Need]tooling.Entry{"unit": {Task: "t"}, "acceptance": {Task: "t"}, "mutation": {Task: "m"}},
			Exceptions: map[tooling.Need]string{"architecture": "why"}}}, fakeTree{}, 0,
			"OK stack.toml\nOK declaration\nOK unit\nACCEPTED architecture: why\nOK acceptance\nOK mutation\nPASS\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var out strings.Builder
			code := New(tt.decls, tt.tree, &out).Run("repo")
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
			got, err := (&Audit{tree: tt.tree}).facts("r")
			if err != nil || got != tt.want {
				t.Errorf("facts = %+v, %v; want %+v", got, err, tt.want)
			}
		})
	}
}
