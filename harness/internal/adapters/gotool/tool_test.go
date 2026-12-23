package gotool

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// module writes a module of the files and returns its folder.
func module(t *testing.T, files map[string]string) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	files["go.mod"] = "module example.com/m\n\ngo 1.22\n"
	for name, content := range files {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

const (
	ready     = "package m\n\nfunc Ready() bool { return true }\n"
	readyTest = "package m\n\nimport \"testing\"\n\nfunc TestReady(t *testing.T) {\n\tif !Ready() {\n\t\tt.Error(\"no\")\n\t}\n}\n"
)

func TestCompiles(t *testing.T) {
	dir := module(t, map[string]string{
		"a.go": ready, "b.go": "//go:build never\n\npackage m\n", "_c.go": ready,
		"sub/d.go": "//go:build never\n\npackage sub\n", "c/e.go": "package c\n\nimport \"C\"\n",
	})
	tool := New(context.Background())
	for file, want := range map[string]bool{"a.go": true, "b.go": false, "_c.go": false, "sub/d.go": false, "c/e.go": true} {
		if got, err := tool.Compiles(dir, file); err != nil || got != want {
			t.Errorf("%s: %t %v, want %t", file, got, err, want)
		}
	}
}

func TestCompilesFailsWhenGoCannotAnswer(t *testing.T) {
	dir := module(t, map[string]string{"a.go": ready})
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("nonsense\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := New(context.Background()).Compiles(dir, "a.go"); err == nil || !strings.Contains(err.Error(), "go list") || !strings.Contains(err.Error(), "go.mod") {
		t.Errorf("error %v", err)
	}
	t.Setenv("PATH", "")
	if _, err := New(context.Background()).Compiles(dir, "a.go"); err == nil {
		t.Error("no go toolchain, no error")
	}
}

func TestBuildAndTestWithAnOverlay(t *testing.T) {
	dir := module(t, map[string]string{"a.go": ready, "a_test.go": readyTest, "cmd/main.go": "package main\n\nfunc main() {}\n"})
	tool := New(context.Background())
	passed, err := tool.Test(dir, ".", "", time.Minute)
	if !tool.Build(dir, ".", "") || !tool.Build(dir, "./cmd", "") || !passed || err != nil {
		t.Fatalf("as it is: passed %t, err %v", passed, err)
	}
	for source, want := range map[string]struct{ built, passed bool }{
		"package m\n\nfunc Ready() bool { return false }\n": {true, false},
		"package m\n\nfunc Ready() bool { return true }\n":  {true, true},
		"package m\n\nfunc Ready() bool { return 1 }\n":     {false, false},
	} {
		overlay, remove, err := tool.Overlay(filepath.Join(dir, "a.go"), source)
		if err != nil {
			t.Fatal(err)
		}
		if built := tool.Build(dir, ".", overlay); built != want.built {
			t.Errorf("%q: built %t", source, built)
		}
		if passed, err := tool.Test(dir, ".", overlay, time.Minute); passed != want.passed || err != nil {
			t.Errorf("%q: passed %t, err %v", source, passed, err)
		}
		remove()
		if _, err := os.Stat(filepath.Dir(overlay)); !os.IsNotExist(err) {
			t.Errorf("the overlay is still there: %v", err)
		}
	}
	if left, err := os.ReadDir(dir); err != nil || len(left) != 4 {
		t.Errorf("the module changed: %v %v", left, err)
	}
}

// A folder of vendor/ that modules.txt does not list is refused under its folder name, and compiled under its import
// path: the build takes it.
func TestAVendoredPackageIsReachedByItsImportPath(t *testing.T) {
	dir := module(t, map[string]string{
		"a.go":               "package m\n\nimport \"logic\"\n\nfunc Check() bool { return logic.Allowed() }\n",
		"vendor/modules.txt": "",
		"vendor/logic/l.go":  "package logic\n\nfunc Allowed() bool { return true }\n",
		"vendor/logic/l_test.go": "package logic\n\nimport \"testing\"\n\n" +
			"func TestAllowed(t *testing.T) {\n\tif !Allowed() {\n\t\tt.Error(\"no\")\n\t}\n}\n",
	})
	tool := New(context.Background())
	if got, err := tool.Compiles(dir, "vendor/logic/l.go"); err != nil || !got {
		t.Errorf("compiles %t, err %v", got, err)
	}
	// The import path of this one leads to the standard library: it is named by its folder, and nothing compiles it.
	shadowed := module(t, map[string]string{"a.go": ready, "vendor/modules.txt": "", "vendor/fmt/f.go": "package fmt\n"})
	if got, err := tool.Compiles(shadowed, "vendor/fmt/f.go"); err != nil || got {
		t.Errorf("shadowed: compiles %t, err %v", got, err)
	}
	overlay, remove, err := tool.Overlay(filepath.Join(dir, "vendor/logic/l.go"), "package logic\n\nfunc Allowed() bool { return false }\n")
	if err != nil {
		t.Fatal(err)
	}
	defer remove()
	for name, c := range map[string]struct {
		overlay string
		passed  bool
	}{"as it is": {"", true}, "replaced": {overlay, false}} {
		if !tool.Build(dir, "./vendor/logic", c.overlay) {
			t.Errorf("%s: does not build", name)
		}
		if passed, err := tool.Test(dir, "./vendor/logic", c.overlay, time.Minute); passed != c.passed || err != nil {
			t.Errorf("%s: passed %t, err %v", name, passed, err)
		}
	}
}

func TestAVendoredPackageGoCannotBeAskedAboutIsAnError(t *testing.T) {
	dir := module(t, map[string]string{"a.go": ready})
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("nonsense\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	tool := New(context.Background())
	if _, err := tool.Compiles(dir, "vendor/logic/l.go"); err == nil {
		t.Error("compiles: no error")
	}
	if tool.Build(dir, "./vendor/logic", "") {
		t.Error("built")
	}
	if passed, err := tool.Test(dir, "./vendor/logic", "", time.Minute); passed || err == nil || !strings.Contains(err.Error(), "go list") {
		t.Errorf("passed %t, err %v", passed, err)
	}
}

func TestBuildWantsTheTestsToCompileToo(t *testing.T) {
	// The package builds, its tests do not: one declares what a replacement needs, inside the package or out of it.
	inside := module(t, map[string]string{"a.go": "package m\n\nvar N int\n", "a_test.go": "package m\n\nvar X int = N\n"})
	outside := module(t, map[string]string{"a.go": "package m\n\nconst N = 1\n",
		"a_test.go": "package m_test\n\nimport \"example.com/m\"\n\nvar X = [m.N]int{}\n\nvar Y [1]int = X\n"})
	for name, c := range map[string]struct{ dir, source string }{
		"inside":  {inside, "package m\n\nvar N string\n"},
		"outside": {outside, "package m\n\nconst N = 2\n"},
	} {
		tool := New(context.Background())
		if !tool.Build(c.dir, ".", "") {
			t.Fatalf("%s: does not build as it is", name)
		}
		overlay, remove, err := tool.Overlay(filepath.Join(c.dir, "a.go"), c.source)
		if err != nil {
			t.Fatal(err)
		}
		if tool.Build(c.dir, ".", overlay) {
			t.Errorf("%s: built with tests that do not compile", name)
		}
		remove()
	}
}

func TestAKilledGoLeavesNothingInTheTemporaryFolder(t *testing.T) {
	dir := module(t, map[string]string{"a.go": ready, "a_test.go": "package m\n\nimport (\n\t\"testing\"\n\t\"time\"\n)\n\n" +
		"func TestHang(*testing.T) { time.Sleep(time.Hour) }\n"})
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	t.Setenv("GOTMPDIR", "")
	if passed, err := New(context.Background()).Test(dir, ".", "", 5*time.Second); passed || err != nil {
		t.Errorf("passed %t, err %v", passed, err)
	}
	if left, err := os.ReadDir(tmp); err != nil || len(left) != 0 {
		t.Errorf("left behind: %v %v", left, err)
	}
}

func TestGoBuildsInTheGOTMPDIRGiven(t *testing.T) {
	bin, tmp, seen := t.TempDir(), t.TempDir(), filepath.Join(t.TempDir(), "seen")
	script := "#!/bin/sh\necho \"$GOTMPDIR\" >" + seen + "\n"
	if err := os.WriteFile(filepath.Join(bin, "go"), []byte(script), 0o700); err != nil { //nolint:gosec // G306: a script
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	t.Setenv("GOTMPDIR", tmp)
	if passed, err := New(context.Background()).Test(t.TempDir(), ".", "", time.Minute); !passed || err != nil {
		t.Fatalf("passed %t, err %v", passed, err)
	}
	data, err := os.ReadFile(seen) //nolint:gosec // G304: written by the fixture
	if err != nil || filepath.Dir(strings.TrimSpace(string(data))) != tmp {
		t.Errorf("go built in %q, want a folder of %q (%v)", data, tmp, err)
	}
	if left, err := os.ReadDir(tmp); err != nil || len(left) != 0 {
		t.Errorf("left behind: %v %v", left, err)
	}
}

func TestRunWithoutATemporaryFolderIsAnError(t *testing.T) {
	t.Setenv("TMPDIR", filepath.Join(t.TempDir(), "none"))
	t.Setenv("GOTMPDIR", "")
	if passed, err := New(context.Background()).Test(t.TempDir(), ".", "", time.Minute); passed || err == nil {
		t.Errorf("passed %t, err %v", passed, err)
	}
}

func TestTestStopsAfterItsTimeoutWithItsChildren(t *testing.T) {
	// The test forks a child that keeps its output open and never ends.
	dir := module(t, map[string]string{"a.go": ready, "a_test.go": `package m

import (
	"os"
	"os/exec"
	"testing"
	"time"
)

func TestHang(t *testing.T) {
	child := exec.Command("sleep", "300")
	child.Stdout = os.Stdout
	if err := child.Start(); err != nil {
		t.Fatal(err)
	}
	time.Sleep(300 * time.Second)
}
`})
	start := time.Now()
	passed, err := New(context.Background()).Test(dir, ".", "", 5*time.Second)
	if passed || err != nil || time.Since(start) > time.Minute {
		t.Errorf("passed %t, err %v after %s", passed, err, time.Since(start))
	}
}

func TestTestKillsWhatThePassingTestsLeftBehind(t *testing.T) {
	pid := filepath.Join(t.TempDir(), "pid")
	dir := module(t, map[string]string{"a.go": ready, "a_test.go": `package m

import (
	"os"
	"os/exec"
	"strconv"
	"testing"
)

func TestLeave(t *testing.T) {
	child := exec.Command("sleep", "300")
	if err := child.Start(); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(` + "`" + pid + "`" + `, []byte(strconv.Itoa(child.Process.Pid)), 0o600)
}
`})
	if passed, err := New(context.Background()).Test(dir, ".", "", time.Minute); !passed || err != nil {
		t.Fatalf("passed %t, err %v", passed, err)
	}
	data, err := os.ReadFile(pid) //nolint:gosec // G304: written by the fixture
	if err != nil {
		t.Fatal(err)
	}
	// Gone, or dead and not yet reaped.
	for range 100 {
		stat, err := os.ReadFile("/proc/" + string(data) + "/stat") //nolint:gosec // G304: the process of the fixture
		if err != nil || strings.Contains(string(stat), ") Z ") {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Errorf("the child %s is still running", data)
}

// A go command whose output stays open is not waited for, nor taken for a success.
func TestCompilesDoesNotWaitForAnOpenOutput(t *testing.T) {
	bin := t.TempDir()
	script := "#!/bin/sh\necho '{\"GoFiles\":[\"a.go\"]}'\nsleep 20 &\n"
	if err := os.WriteFile(filepath.Join(bin, "go"), []byte(script), 0o700); err != nil { //nolint:gosec // G306: a script
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	start := time.Now()
	if _, err := New(context.Background()).Compiles(t.TempDir(), "a.go"); err == nil || time.Since(start) > 10*time.Second {
		t.Errorf("err %v after %s", err, time.Since(start))
	}
}

func TestInterruptedIsAnError(t *testing.T) {
	dir := module(t, map[string]string{"a.go": ready})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	tool := New(ctx)
	if passed, err := tool.Test(dir, ".", "", time.Minute); passed || err == nil {
		t.Errorf("passed %t, err %v", passed, err)
	}
	if tool.Build(dir, ".", "") {
		t.Error("built after the interruption")
	}
}

func TestTestWithoutGoIsAnError(t *testing.T) {
	t.Setenv("PATH", "")
	if passed, err := New(context.Background()).Test(t.TempDir(), ".", "", time.Minute); passed || err == nil {
		t.Errorf("passed %t, err %v", passed, err)
	}
}

func TestEnvironment(t *testing.T) {
	got := environment([]string{"A=1", "GOFLAGS=-mod=mod -tags=x"}, "/d")
	if want := []string{"A=1", "GOFLAGS=-tags=x", "PWD=/d"}; !slices.Equal(got, want) {
		t.Errorf("%q", got)
	}
}

// The tests under a replaced body must not speak for the pass: they get neither the verdict of a suite nor the files
// the pass writes.
func TestTestHidesWhatWritesForThePass(t *testing.T) {
	dir := module(t, map[string]string{"a.go": ready, "a_test.go": `package m

import (
	"os"
	"testing"
)

func TestEnv(t *testing.T) {
	for _, name := range []string{"CHECK_REPORT_DIR", "MISE_TASK_NAME", "CHECK_JUNIT", "GITHUB_STEP_SUMMARY"} {
		if value, set := os.LookupEnv(name); set {
			t.Errorf("%s=%s", name, value)
		}
	}
	if os.Getenv("CHECK_BASE") != "main" {
		t.Error("CHECK_BASE is gone")
	}
}
`})
	for _, name := range []string{"CHECK_REPORT_DIR", "MISE_TASK_NAME", "CHECK_JUNIT", "GITHUB_STEP_SUMMARY"} {
		t.Setenv(name, "x")
	}
	t.Setenv("CHECK_BASE", "main")
	if passed, err := New(context.Background()).Test(dir, ".", "", time.Minute); !passed || err != nil {
		t.Errorf("passed %t, err %v", passed, err)
	}
}
