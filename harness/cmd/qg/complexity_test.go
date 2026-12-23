package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Wihrt/mise/harness/internal/app/gate"
	"github.com/Wihrt/mise/harness/internal/app/quality"
)

// complexFixture is a repository whose second commit adds a function of 11 ifs; it returns its folder.
func complexFixture(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	write := func(name, content string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	gitIn(t, dir, "init", "-q", "-b", "main")
	write("doc.go", "package m\n")
	gitIn(t, dir, "add", "-A")
	gitIn(t, dir, "commit", "-q", "-m", "base")
	write("big.go", "package m\n\nfunc Big() {\n"+strings.Repeat("if true {\n}\n", 11)+"}\n")
	gitIn(t, dir, "add", "-A")
	gitIn(t, dir, "commit", "-q", "-m", "change")
	return dir
}

const tooComplex = "TOO COMPLEX big.go:3 Big cyclomatic=12 cognitive=11"

func TestRunGateComplexity(t *testing.T) {
	dir := complexFixture(t)
	judge := func(args ...string) (int, string) {
		var stdout, stderr bytes.Buffer
		return run(append([]string{"gate", "complexity", "--repo", dir}, args...), &stdout, &stderr, noEnv), stdout.String()
	}
	if code, out := judge("--base", "HEAD~1"); code != 1 || out != tooComplex+"\nFAIL\n" {
		t.Errorf("exit %d, output %q", code, out)
	}
	if code, out := judge("--base", "HEAD"); code != 0 || out != "PASS\n" {
		t.Errorf("exit %d, output %q", code, out)
	}
	if code, out := judge("--base", "nope"); code != 2 || !strings.HasPrefix(out, "ERROR: ") || !strings.HasSuffix(out, "\nFAIL\n") {
		t.Errorf("exit %d, output %q", code, out)
	}
	// A renamed file is deleted and added whole: its function is still the one it was.
	gitIn(t, dir, "mv", "big.go", "moved.go")
	gitIn(t, dir, "commit", "-q", "-m", "rename")
	if code, out := judge("--base", "HEAD~1"); code != 0 || out != "PASS\n" {
		t.Errorf("renamed: exit %d, output %q", code, out)
	}
	if code, _ := judge(); code != 2 {
		t.Errorf("without a base: exit %d", code)
	}
	if err := os.WriteFile(filepath.Join(dir, "doc.go"), []byte("package m // edited\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if code, out := judge("--base", "HEAD"); code != 2 || !strings.Contains(out, "modified, commit first") {
		t.Errorf("modified tree: exit %d, output %q", code, out)
	}
}

func TestComplexityControl(t *testing.T) {
	dir := complexFixture(t)
	play := func(base string) quality.Verdict {
		control := complexityControl(context.Background(), gate.Range{Repo: dir, Base: base})
		if control.Name != "complexity" {
			t.Errorf("name %q", control.Name)
		}
		return control.Run()
	}
	if v := play("HEAD~1"); v.Broken || v.State != quality.Fail || len(v.Lines) != 1 || v.Lines[0] != tooComplex {
		t.Errorf("%+v", v)
	}
	if v := play("HEAD"); v.Broken || v.State != quality.Pass || len(v.Lines) != 0 {
		t.Errorf("%+v", v)
	}
	if v := play("nope"); !v.Broken || len(v.Lines) != 1 || !strings.HasPrefix(v.Lines[0], "ERROR: complexity: ") {
		t.Errorf("%+v", v)
	}
}

func TestChangedGates(t *testing.T) {
	var names []string
	static, late := changedGates(context.Background(), ".")("base", "head")
	for _, control := range append(static, late...) {
		names = append(names, control.Name)
	}
	if got := strings.Join(names, " "); len(static) != 2 || got != "complexity test code bodies" {
		t.Errorf("gates %q", got)
	}
}

// TestComplexityExceptionIsARuleChange: the exception excuses the function, and `qg rules` names the file that says so.
func TestComplexityExceptionIsARuleChange(t *testing.T) {
	dir := complexFixture(t)
	if err := os.WriteFile(filepath.Join(dir, "stack.toml"), []byte("[exceptions.complexity]\n\"big.go Big cyclomatic=12 cognitive=11\" = \"a table\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	gitIn(t, dir, "add", "-A")
	gitIn(t, dir, "commit", "-q", "-m", "exception")
	judge := func(args ...string) (int, string) {
		var stdout, stderr bytes.Buffer
		return run(args, &stdout, &stderr, noEnv), stdout.String()
	}
	code, out := judge("gate", "complexity", "--repo", dir, "--base", "HEAD~2")
	if code != 0 || out != "EXCEPTION big.go Big cyclomatic=12 cognitive=11 a table\nPASS\n" {
		t.Errorf("exit %d, output %q", code, out)
	}
	if code, out = judge("rules", "--repo", dir, "--base", "HEAD~1"); code != 1 || !strings.Contains(out, "stack.toml") {
		t.Errorf("rules: exit %d, output %q", code, out)
	}
}

func TestTestCodeControl(t *testing.T) {
	dir := t.TempDir()
	gitIn(t, dir, "init", "-q", "-b", "main")
	for file, text := range map[string]string{"go.mod": "module m\n", "a.go": "package a\n\nimport _ \"m/testdata/b\"\n"} {
		if err := os.WriteFile(filepath.Join(dir, file), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	gitIn(t, dir, "add", "-A")
	gitIn(t, dir, "commit", "-q", "-m", "chore(x): base")
	play := func(head string) quality.Verdict { return testCodeControl(gate.Range{Repo: dir, Head: head}).Run() }
	if v := play("HEAD"); v.Broken || v.State != quality.Fail || len(v.Lines) != 1 || v.Lines[0] != "TEST CODE IN PRODUCTION a.go m/testdata/b" {
		t.Errorf("%+v", v)
	}
	if v := play("nope"); !v.Broken || len(v.Lines) != 1 || !strings.HasPrefix(v.Lines[0], "ERROR: test code: ") {
		t.Errorf("%+v", v)
	}
	gitIn(t, dir, "rm", "-q", "a.go")
	gitIn(t, dir, "commit", "-q", "-m", "gone")
	if v := play("HEAD"); v.Broken || v.State != quality.Pass || len(v.Lines) != 0 {
		t.Errorf("%+v", v)
	}
}
