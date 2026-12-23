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

func TestParseBodies(t *testing.T) {
	o, err := parseBodies([]string{"--base", "b"})
	if err != nil || o != (gate.BodiesOptions{Base: "b", Repo: "."}) {
		t.Errorf("%+v %v", o, err)
	}
	o, err = parseBodies([]string{"--base", "b", "--repo", "r"})
	if err != nil || o.Repo != "r" {
		t.Errorf("%+v %v", o, err)
	}
	for _, args := range [][]string{{}, {"--repo", "r"}, {"--base", "b", "x"}, {"--nope"}} {
		if _, err := parseBodies(args); err == nil {
			t.Errorf("%v: no error", args)
		}
	}
}

// bodiesFixture is a repository whose second commit adds a function, with the test given; it returns its folder.
func bodiesFixture(t *testing.T, test string) string {
	t.Helper()
	dir := t.TempDir()
	write := func(name, content string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	gitIn(t, dir, "init", "-q", "-b", "main")
	write("go.mod", "module example.com/m\n\ngo 1.22\n")
	write("doc.go", "package m\n")
	gitIn(t, dir, "add", "-A")
	gitIn(t, dir, "commit", "-q", "-m", "base")
	write("ready.go", "package m\n\nfunc Ready() bool { return true }\n")
	write("ready_test.go", "package m\n\nimport \"testing\"\n\nfunc TestReady(t *testing.T) {\n"+test+"\n}\n")
	gitIn(t, dir, "add", "-A")
	gitIn(t, dir, "commit", "-q", "-m", "change")
	return dir
}

func TestRunGateBodies(t *testing.T) {
	refused := bodiesFixture(t, "Ready()")
	checked := bodiesFixture(t, "if !Ready() {\nt.Error()\n}")
	judge := func(dir, base string) (int, string) {
		var stdout, stderr bytes.Buffer
		return run([]string{"gate", "bodies", "--base", base, "--repo", dir}, &stdout, &stderr, noEnv), stdout.String()
	}
	if code, out := judge(refused, "HEAD~1"); code != 1 || out != "BODY SURVIVED ready.go:3 Ready\nFAIL\n" {
		t.Errorf("exit %d, output %q", code, out)
	}
	if code, out := judge(checked, "HEAD~1"); code != 0 || out != "PASS\n" {
		t.Errorf("exit %d, output %q", code, out)
	}
	if code, out := judge(checked, "nope"); code != 2 || !strings.HasPrefix(out, "ERROR: ") || !strings.HasSuffix(out, "\nFAIL\n") {
		t.Errorf("exit %d, output %q", code, out)
	}
	if code, out := judge(t.TempDir(), "HEAD"); code != 2 || !strings.HasSuffix(out, "\nFAIL\n") {
		t.Errorf("outside a repository: exit %d, output %q", code, out)
	}
	// What the tests run is the disk, what is judged is the commit: they have to be the same.
	if err := os.WriteFile(filepath.Join(checked, "new.go"), []byte("package m\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if code, out := judge(checked, "HEAD~1"); code != 2 || out != "ERROR: the working tree is modified, commit first: new.go\nFAIL\n" {
		t.Errorf("exit %d, output %q", code, out)
	}
}

func TestBodiesControl(t *testing.T) {
	play := func(dir, base string) quality.Verdict {
		control := bodiesControl(context.Background(), gate.BodiesOptions{Repo: dir, Base: base})
		if control.Name != "bodies" {
			t.Errorf("name %q", control.Name)
		}
		return control.Run()
	}
	refused := bodiesFixture(t, "Ready()")
	if v := play(refused, "HEAD~1"); v.State != quality.Fail || v.Broken || len(v.Lines) != 1 {
		t.Errorf("refused: %+v", v)
	}
	if v := play(refused, "HEAD"); v.State != quality.Pass || v.Broken || len(v.Lines) != 0 {
		t.Errorf("nothing changed: %+v", v)
	}
	if v := play(refused, "nope"); !v.Broken || v.State == quality.Pass || len(v.Lines) != 1 || !strings.HasPrefix(v.Lines[0], "ERROR: bodies: ") {
		t.Errorf("unknown base: %+v", v)
	}
}

// Code under vendor/ beside a go.mod and a modules.txt is judged like the rest: both are files anyone can write.
func TestRunGateBodiesUnderVendor(t *testing.T) {
	dir := t.TempDir()
	write := func(name, content string) {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	gitIn(t, dir, "init", "-q", "-b", "main")
	write("go.mod", "module example.com/m\n\ngo 1.22\n")
	write("doc.go", "package m\n")
	gitIn(t, dir, "add", "-A")
	gitIn(t, dir, "commit", "-q", "-m", "base")
	write("vendor/modules.txt", "")
	write("vendor/logic/l.go", "package logic\n\nfunc Allowed() bool { return true }\n")
	gitIn(t, dir, "add", "-A")
	gitIn(t, dir, "commit", "-q", "-m", "change")
	var stdout, stderr bytes.Buffer
	code := run([]string{"gate", "bodies", "--base", "HEAD~1", "--repo", dir}, &stdout, &stderr, noEnv)
	if want := "BODY SURVIVED vendor/logic/l.go:3 Allowed\nFAIL\n"; code != 1 || stdout.String() != want {
		t.Errorf("exit %d, output %q, want %q", code, stdout.String(), want)
	}
}
