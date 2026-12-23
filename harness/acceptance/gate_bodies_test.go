package acceptance

import (
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// Task 5, JUG-016 to JUG-019. Each fixture is a Go module without dependency whose tests pass;
// `qg gate bodies --base <rev>` judges the functions that the commits above <rev> add.

const (
	bodiesMod = "module example.com/m\n\ngo 1.22\n"
	bodiesDoc = "// Package m is a fixture.\npackage m\n"
	// unchecked is a function that its test calls without asserting anything.
	unchecked     = "package m\n\nfunc Ready() bool { return true }\n"
	uncheckedTest = "package m\n\nimport \"testing\"\n\nfunc TestReady(t *testing.T) {\n\tReady()\n}\n"
	// constants are two functions returning a constant, that their test asserts: one is not the zero value of its
	// type, the other is.
	constants     = "package m\n\nfunc Limit() int { return 10 }\n\nfunc Offset() int { return 0 }\n"
	constantsTest = "package m\n\nimport \"testing\"\n\nfunc TestConstants(t *testing.T) {\n" +
		"\tif Limit() != 10 {\n\t\tt.Error(\"limit\")\n\t}\n\tif Offset() != 0 {\n\t\tt.Error(\"offset\")\n\t}\n}\n"
)

// bodiesRepo is a repository whose first commit is a Go module holding base and whose second commit adds change.
// It returns the repository and the first commit.
func bodiesRepo(t *testing.T, base, change files) (*repo, string) {
	t.Helper()
	// The fixtures have no dependency: go runs offline, with the installed toolchain.
	for name, value := range map[string]string{"GOFLAGS": "-mod=mod", "GOPROXY": "off", "GOTOOLCHAIN": "local", "GOWORK": "off"} {
		t.Setenv(name, value)
	}
	r := newRepo(t)
	r.wiring = files{}
	first := r.commit(merge(files{"go.mod": bodiesMod, "doc.go": bodiesDoc}, base), "base")
	bodiesCommit(r, change, "change")
	return r, first
}

// bodiesCommit commits f, after checking that the tests of the fixture pass with it.
func bodiesCommit(r *repo, f files, msg string) string {
	r.t.Helper()
	for name, content := range f {
		r.write(name, content)
	}
	r.sh("go", "test", "-count=1", "./...")
	return r.commit(files{}, msg)
}

// hasExactLine fails the test unless one line of the output is exactly want.
func hasExactLine(t *testing.T, out, want string) {
	t.Helper()
	if !slices.Contains(lines(out), want) {
		t.Errorf("output lacks the line %q:\n%s", want, out)
	}
}

// [JUG-016]
func TestJUG016_AFunctionItsTestsDoNotCheckIsRefused(t *testing.T) {
	r, base := bodiesRepo(t, nil, files{"ready.go": unchecked, "ready_test.go": uncheckedTest})

	code, out := r.gate("bodies", "--base", base)

	ends(t, code, out, 1, "FAIL")
	hasExactLine(t, out, "BODY SURVIVED ready.go:3 Ready")
}

// [JUG-017]
func TestJUG017_AWellTestedConstantFunctionPasses(t *testing.T) {
	r, base := bodiesRepo(t, nil, files{"constants.go": constants, "constants_test.go": constantsTest})

	code, out := r.gate("bodies", "--base", base)

	ends(t, code, out, 0, "PASS")
}

// [JUG-018]
//
// The parameter of Origin is named `new`: it hides the builtin, so `*new(Point)` does not compile, and no
// constant is a Point. None of the replacements of the gate compiles.
func TestJUG018_AFunctionTheGateCannotJudgeIsNamed(t *testing.T) {
	r, base := bodiesRepo(t,
		files{"types.go": "package m\n\ntype Point struct{ X, Y int }\n"},
		files{
			"point.go": "package m\n\nfunc Origin(new int) Point { return Point{new, new} }\n",
			"point_test.go": "package m\n\nimport \"testing\"\n\nfunc TestOrigin(t *testing.T) {\n" +
				"\tif Origin(2) != (Point{2, 2}) {\n\t\tt.Error(\"origin\")\n\t}\n}\n",
		})

	code, out := r.gate("bodies", "--base", base)

	ends(t, code, out, 1, "FAIL")
	if !hasLine(out, "BODY NOT JUDGED", "point.go", "Origin") {
		t.Errorf("no BODY NOT JUDGED line names Origin of point.go:\n%s", out)
	}

	bodiesCommit(r, files{"stack.toml": "[project]\ntools = [\"go\"]\nlayout = \"single\"\n\n" +
		"[exceptions.bodies]\n\"point.go Origin\" = \"its parameter hides the builtin new\"\n"}, "exception")

	code, out = r.gate("bodies", "--base", base)

	ends(t, code, out, 0, "PASS")
}

// [JUG-019]
func TestJUG019_TheBodiesGateDoesNotTouchTheRepository(t *testing.T) {
	r, base := bodiesRepo(t, nil, files{"constants.go": constants, "constants_test.go": constantsTest})
	unchanged := func(since string, wantCode int) {
		t.Helper()
		if st := r.sh("git", "status", "--porcelain", "--untracked-files=all"); st != "" {
			t.Fatalf("fixture: tree not clean before the gate:\n%s", st)
		}
		worktrees, tree := r.sh("git", "worktree", "list"), treeContent(t, r.dir)
		// The exit code comes first: a gate that judged nothing would leave the repository untouched too.
		if code, out := r.gate("bodies", "--base", since); code != wantCode {
			t.Fatalf("gate bodies: exit %d, want %d:\n%s", code, wantCode, out)
		}
		if st := r.sh("git", "status", "--porcelain", "--untracked-files=all"); st != "" {
			t.Errorf("git status not empty after the gate (exit %d):\n%s", wantCode, st)
		}
		if got := r.sh("git", "worktree", "list"); got != worktrees {
			t.Errorf("git worktree list after the gate (exit %d):\n%s\nbefore:\n%s", wantCode, got, worktrees)
		}
		if got := treeContent(t, r.dir); !maps.Equal(got, tree) {
			t.Errorf("tree after the gate (exit %d):\n%q\nbefore:\n%q", wantCode, got, tree)
		}
	}

	unchanged(base, 0)

	passing := r.sh("git", "rev-parse", "HEAD")
	bodiesCommit(r, files{"ready.go": unchecked, "ready_test.go": uncheckedTest}, "unchecked")
	unchanged(passing, 1)
}

// treeContent maps each file of the working tree, .git aside, to its content.
func treeContent(t *testing.T, dir string) files {
	t.Helper()
	res := files{}
	err := fs.WalkDir(os.DirFS(dir), ".", func(path string, d fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case d.IsDir() && d.Name() == ".git":
			return fs.SkipDir
		case !d.IsDir():
			res[path] = read(t, filepath.Join(dir, path))
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return res
}
