package main

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"
)

// gateTests runs `qg gate tests` at the full level on the branch of the repository.
func gateTests(r ruledRepo) (int, string) {
	r.t.Helper()
	pass := newRuledRepo(r.t).dir
	ruledRepo{t: r.t, dir: pass}.commit(map[string]string{"r.json": `{"version":1,"status":"passed","tasks":[]}`})
	var stdout, stderr bytes.Buffer
	code := run([]string{"gate", "tests", "--repo", r.dir, "--base", "main", "--level", "full", "--report", filepath.Join(pass, "r.json")}, &stdout, &stderr, noEnv)
	return code, stdout.String() + stderr.String()
}

// No configuration nor history of the repository makes the added production lines disappear.
func TestProductionLinesCannotBeHidden(t *testing.T) {
	const code = "package a\n\nfunc F() {}\n"
	for name, change := range map[string]func(r ruledRepo){
		"a file declared binary, with an external diff": func(r ruledRepo) {
			r.git("config", "diff.hide.textconv", "true")
			r.git("config", "diff.external", "true")
			r.commit(map[string]string{".gitattributes": "*.go -diff diff=hide\n", "b.go": code})
		},
		"a renamed test file": func(r ruledRepo) {
			r.git("mv", "testdata/a.go", "b.go")
			r.commit(nil)
		},
		"code brought by a merge commit": func(r ruledRepo) {
			r.git("checkout", "-q", "-b", "side")
			r.commit(map[string]string{"c.md": "c\n"})
			r.git("checkout", "-q", "work")
			r.git("merge", "-q", "--no-ff", "--no-commit", "side")
			r.commit(map[string]string{"b.go": code})
		},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRuledRepo(t)
			r.branch(map[string]string{"testdata/a.go": code})
			change(r)
			if status, out := gateTests(r); status != 1 || !strings.Contains(out, "NO CRITERION b.go\n") {
				t.Errorf("exit %d\n%s", status, out)
			}
		})
	}
}
