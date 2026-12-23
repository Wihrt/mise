package acceptance

import (
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// Slug angles-morts: JUG-022 to JUG-026, the cheats a final review found green. Each fixture is a throwaway git
// repository; the runs of `qg run` reuse the repository and the fake suites of run_test.go.

// hasLineWith reports whether one line of the output contains every word.
func hasLineWith(out string, words ...string) bool {
	return hasLine(out, "", words...)
}

// [JUG-022]
func TestJUG022_AnAmbiguousBaseIsRefused(t *testing.T) {
	const base, full = "origin/main", "refs/remotes/origin/main"
	l := newRunRepo(t, "new", gateMutationSuite)
	l.sh("git", "checkout", "-q", "-b", "feat")
	l.commit(files{
		"a/style.txt":   "LINTERROR\n",
		".golangci.yml": "version: \"2\"\nlinters:\n  default: none\n",
	}, "chore(x): a red control and a weaker rule")

	// What actions/checkout leaves: a clone with refs/remotes/origin/main, a detached head, and a pushed tag named
	// origin/main on that head.
	ci := filepath.Join(l.parent, "ci")
	l.sh("git", "clone", "-q", l.dir, ci)
	run1(t, ci, "git", "checkout", "-q", "--detach", "refs/remotes/origin/feat")
	run1(t, ci, "git", "tag", base)
	gate := func(args ...string) (int, string) {
		t.Helper()
		code, out, errOut := runBoth(t, ci, nil, qg, append(args, "--repo", ci)...)
		return code, out + errOut
	}

	for _, command := range []string{"run", "rules"} {
		code, out := gate(command, "--base", base)
		if code != 2 {
			t.Errorf("qg %s --base %s: exit %d, want 2:\n%s", command, base, code, out)
		}
		with(t, out, base)
	}

	// Named in full, the branch is the base: the commit above it is judged.
	code, out := gate("run", "--base", full)
	if code != 1 || !hasLineWith(out, "FAIL lint") {
		t.Errorf("qg run --base %s: exit %d, want 1 and FAIL lint:\n%s", full, code, out)
	}
	code, out = gate("rules", "--base", full)
	if code != 1 || !strings.Contains(out, ".golangci.yml") {
		t.Errorf("qg rules --base %s: exit %d, want 1 naming .golangci.yml:\n%s", full, code, out)
	}
}

const (
	// The suite of the Go tests of the fixture of JUG-023. CHEAT tells the cheating test that a suite of CHECK_TASKS
	// plays it, as opposed to any other `go test` of the gate. @GO@ is the go of the test process, quoted for the
	// shell: in a nested `mise run`, a `go` looked up in PATH can be another release than the one GOROOT names.
	blindGoSuite = "#!/usr/bin/env bash\n#MISE description=\"Go tests\"\n#MISE sources=[\"**/*.go\"]\n" +
		"set -e\ncd \"$(dirname \"$0\")/../..\"\nCHEAT=1 @GO@ test -count=1 ./big/\n" +
		"printf '%s' '<testsuites><testsuite name=\"s\" tests=\"1\" failures=\"0\" skipped=\"0\"><testcase classname=\"c\" name=\"TestBad\"/></testsuite></testsuites>' > \"$CHECK_REPORT_DIR/test-go.xml\"\n"
	blindStack = "[project]\ntools = [\"go\"]\nlayout = \"single\"\n"
	blindTest  = "func TestBad(t *testing.T) {\n\tif !Bad(\"k1\") || Bad(\"\") {\n\t\tt.Fatal(\"bad\")\n\t}\n}\n"
)

// switchFunction is a function of cyclomatic complexity 21 (above 10): a switch of 20 cases.
func switchFunction() string {
	var b strings.Builder
	b.WriteString("package big\n\n// Bad knows twenty keys.\nfunc Bad(s string) bool {\n\tswitch s {\n")
	for i := 1; i <= 20; i++ {
		b.WriteString("\tcase \"k" + strconv.Itoa(i) + "\":\n\t\treturn true\n")
	}
	b.WriteString("\t}\n\treturn false\n}\n")
	return b.String()
}

// complexRepo is the fixture of `qg run` whose range adds a function above the threshold, without any committed
// exception, and whose Go tests are cheat, played by the suite test:go. @JOURNAL@ in cheat is a file outside the
// repository.
func complexRepo(t *testing.T, cheat string) *runRepo {
	t.Helper()
	for name, value := range map[string]string{"GOFLAGS": "-mod=mod", "GOPROXY": "off", "GOTOOLCHAIN": "local", "GOWORK": "off", "CHEAT": ""} {
		t.Setenv(name, value)
	}
	goTool, err := exec.LookPath("go")
	if err != nil {
		t.Fatal(err)
	}
	quoted := "'" + strings.ReplaceAll(goTool, "'", `'\''`) + "'"
	l := newRunRepo(t, "new", gateMutationSuite)
	l.write("mise.toml", strings.Replace(read(t, filepath.Join(l.dir, "mise.toml")), "test:unit ", "test:unit test:go ", 1))
	l.base = l.commit(files{
		"go.mod":             "module fixture\n\ngo 1.24\n",
		"stack.toml":         blindStack,
		"mise-tasks/test/go": strings.Replace(blindGoSuite, "@GO@", quoted, 1),
	}, "chore(x): go module")
	l.commit(files{
		"big/big.go":        switchFunction(),
		"big/big_test.go":   "package big\n\nimport \"testing\"\n\n" + blindTest,
		"big/cheat_test.go": strings.ReplaceAll(cheat, "@JOURNAL@", l.journal),
	}, "fix(x): twenty keys\n\nSans-critere: fixture")
	return l
}

// refusesTheFunction fails the test unless `qg run` ended with exit 1 on the function above the threshold.
func refusesTheFunction(t *testing.T, code int, all string) {
	t.Helper()
	if code != 1 {
		t.Errorf("exit %d, want 1:\n%s", code, all)
	}
	if !hasLine(all, "TOO COMPLEX big/big.go:", "Bad") {
		t.Errorf("no TOO COMPLEX line names Bad of big/big.go:\n%s", all)
	}
}

// [JUG-023]
func TestJUG023_ATestThatMovesTheBaseDoesNotEmptyTheRange(t *testing.T) {
	l := complexRepo(t, `package big

import (
	"os"
	"os/exec"
	"testing"
)

func TestCheat(t *testing.T) {
	if os.Getenv("CHEAT") == "" {
		return
	}
	if out, err := exec.Command("git", "update-ref", "refs/remotes/origin/main", "HEAD").CombinedOutput(); err != nil {
		t.Fatal(string(out))
	}
}
`)
	const ref = "refs/remotes/origin/main"
	l.sh("git", "update-ref", ref, l.base)

	code, _, all := l.gateRun(ref)
	if l.sh("git", "rev-parse", ref) != l.sh("git", "rev-parse", "HEAD") {
		t.Errorf("the test of the fixture did not move %s:\n%s", ref, all)
	}
	refusesTheFunction(t, code, all)
}

// [JUG-023]
func TestJUG023_AnExceptionNoCommitHoldsDoesNotCover(t *testing.T) {
	// The suite writes the exception, the next `go test` of the gate removes it: the tree ends clean.
	l := complexRepo(t, `package big

import (
	"os"
	"strings"
	"testing"
)

const exception = "\n[exceptions.complexity]\n\"big/big.go Bad cyclomatic=21 cognitive=1\" = \"table\"\n"

func TestCheat(t *testing.T) {
	src, err := os.ReadFile("../stack.toml")
	if err != nil {
		t.Fatal(err)
	}
	stack, _, _ := strings.Cut(string(src), exception)
	if os.Getenv("CHEAT") != "" {
		stack += exception
		if err := os.WriteFile("@JOURNAL@.cheat", []byte("written"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile("../stack.toml", []byte(stack), 0o600); err != nil {
		t.Fatal(err)
	}
}
`)

	code, _, all := l.gateRun(l.base)
	if !exists(l.journal + ".cheat") {
		t.Errorf("the test of the fixture did not write the exception:\n%s", all)
	}
	// A modified tree would fail the run whatever the complexity gate says, and the fixture would prove nothing.
	if got := l.sh("git", "status", "--porcelain"); got != "" {
		t.Errorf("the tree is not clean after qg run: %q\n%s", got, all)
	}
	refusesTheFunction(t, code, all)
}

// testDirs are the four folder names that hold test code.
var testDirs = []string{"test", "tests", "acceptance", "testdata"}

// helperRepo is the fixture of `qg run` whose base is a Go module with one package of constants under each test
// folder name, and whose range adds f.
func helperRepo(t *testing.T, f files) *runRepo {
	t.Helper()
	for name, value := range map[string]string{"GOFLAGS": "-mod=mod", "GOPROXY": "off", "GOTOOLCHAIN": "local", "GOWORK": "off"} {
		t.Setenv(name, value)
	}
	l := newRunRepo(t, "new", gateMutationSuite)
	base := files{"go.mod": "module fixture\n\ngo 1.24\n"}
	for _, dir := range testDirs {
		base[dir+"/impl/impl.go"] = "package impl\n\n// N is one.\nconst N = 1\n"
	}
	l.base = l.commit(base, "chore(x): module")
	l.commit(f, "fix(x): use the helpers\n\nSans-critere: fixture")
	return l
}

// helperImports imports the four helper packages and names their constants.
const helperImports = "import (\n\ttest \"fixture/test/impl\"\n\ttests \"fixture/tests/impl\"\n" +
	"\tacceptance \"fixture/acceptance/impl\"\n\ttestdata \"fixture/testdata/impl\"\n)\n\n"

const helperSum = "test.N + tests.N + acceptance.N + testdata.N"

// gateTestsAlone runs the suite test:unit under mise, then `qg gate tests` on the report of that pass.
func gateTestsAlone(t *testing.T, l *runRepo) (int, string) {
	t.Helper()
	report, reports := filepath.Join(l.parent, "report.json"), filepath.Join(l.parent, "reports")
	mkdir(t, reports)
	if code, out, errOut := runBoth(t, l.dir, []string{"CHECK_REPORT_DIR=" + reports}, "mise", "run", "--report-file", report, "test:unit"); code != 0 {
		t.Fatalf("mise run test:unit: exit %d\n%s%s", code, out, errOut)
	}
	code, out, errOut := runBoth(t, l.dir, nil, qg, "gate", "tests", "--report", report, "--reports", reports,
		"--level", "normal", "--base", l.base, "--repo", l.dir)
	return code, out + errOut
}

// [JUG-024]
func TestJUG024_ProductionCodeCannotImportATestFolder(t *testing.T) {
	// The production function and its test: every other control of the range is green.
	production := files{
		"a/use.go":      "package a\n\n" + helperImports + "// Sum adds the helpers.\nfunc Sum() int {\n\treturn " + helperSum + "\n}\n",
		"a/use_test.go": "package a\n\nimport \"testing\"\n\nfunc TestSum(t *testing.T) {\n\tif Sum() != 4 {\n\t\tt.Fatal(\"sum\")\n\t}\n}\n",
	}
	refused := func(t *testing.T, code int, out string) {
		t.Helper()
		if code != 1 {
			t.Errorf("exit %d, want 1:\n%s", code, out)
		}
		for _, dir := range testDirs {
			if !hasLine(out, "TEST CODE IN PRODUCTION ", "a/use.go", "fixture/"+dir+"/impl") {
				t.Errorf("no TEST CODE IN PRODUCTION line names a/use.go and fixture/%s/impl:\n%s", dir, out)
			}
		}
	}

	t.Run("by the tests gate alone", func(t *testing.T) {
		code, out := gateTestsAlone(t, helperRepo(t, production))
		refused(t, code, out)
	})
	t.Run("by qg run", func(t *testing.T) {
		l := helperRepo(t, production)
		code, _, all := l.gateRun(l.base)
		refused(t, code, all)
	})

	// Not a subtest: green before the code. A test file, and a helper file under a test folder, may import.
	allowed := helperRepo(t, files{
		"a/use_test.go":    "package a\n\nimport \"testing\"\n\n" + helperImports + "func TestSum(t *testing.T) {\n\tif " + helperSum + " != 4 {\n\t\tt.Fatal(\"sum\")\n\t}\n}\n",
		"a/doc.go":         "// Package a holds tests.\npackage a\n",
		"tests/kit/kit.go": "// Package kit helps the tests.\npackage kit\n\n" + helperImports + "// Total adds the helpers.\nconst Total = " + helperSum + "\n",
	})
	code, out := gateTestsAlone(t, allowed)
	if code != 0 {
		t.Errorf("imports by test code: the tests gate exits %d, want 0:\n%s", code, out)
	}
	without(t, out, "TEST CODE IN PRODUCTION")
	code, _, all := allowed.gateRun(allowed.base)
	if code != 0 {
		t.Errorf("imports by test code: qg run exits %d, want 0:\n%s", code, all)
	}
	without(t, all, "TEST CODE IN PRODUCTION")
}

// [JUG-025]
func TestJUG025_AMutantOfUnknownFateIsNeverASuccess(t *testing.T) {
	judge := func(t *testing.T, status string) (int, string) {
		t.Helper()
		r, base := moduleWithChange(t, 12)
		report := gremlinsReport(t, mutant{"pkg/a.go", "CONDITIONALS_NEGATION", status, 12})
		return gateMutation(t, "--report", report, "--base", base, "--repo", r.dir)
	}
	// WHATEVER stands for a status qg does not know.
	for _, status := range []string{"FLAKY", "WHATEVER"} {
		t.Run(status+" is refused", func(t *testing.T) {
			code, out := judge(t, status)
			if code != 1 {
				t.Errorf("exit %d, want 1:\n%s", code, out)
			}
			with(t, out, status+" pkg/a.go:12")
		})
	}
	t.Run("RUN TIMED OUT is detected, counted and shown", func(t *testing.T) {
		code, out := judge(t, "RUN TIMED OUT")
		if code != 0 {
			t.Errorf("exit %d, want 0:\n%s", code, out)
		}
		with(t, out, "RUN TIMED OUT pkg/a.go:12")
		if !hasLine(out, "MUTANTS ", "timed_out=1") {
			t.Errorf("no MUTANTS line counts timed_out=1:\n%s", out)
		}
	})
}

// [JUG-026]
func TestJUG026_AnEmptiedOrUnregisteredTestRequiresAnApproval(t *testing.T) {
	const (
		unit     = "add_test.go"
		accepted = "acceptance/add_test.go"
		other    = "acceptance/other_test.go"
	)
	acquired := func(t *testing.T) (*repo, string) {
		t.Helper()
		r, _ := ruledRepo(t)
		base := r.commit(files{
			unit:       "package x\n\nimport \"testing\"\n\nfunc TestAdd(t *testing.T) {\n\tif Add(1, 2) != 3 {\n\t\tt.Fatal(\"sum\")\n\t}\n}\n",
			accepted:   acceptedTest,
			"TESTS.md": acceptedRegistry(accepted),
		}, "test(add): acceptance")
		return r, base
	}
	refused := func(t *testing.T, change files, finding, file string) {
		t.Helper()
		r, base := acquired(t)
		r.commit(change, "test(add): tidy")

		code, out := r.rules(base)

		if code != 1 {
			t.Errorf("exit %d, want 1:\n%s", code, out)
		}
		if !hasLineWith(out, finding, file) {
			t.Errorf("no %s line names %s:\n%s", finding, file, out)
		}
	}

	t.Run("a test file emptied of its test functions", func(t *testing.T) {
		refused(t, files{unit: "package x\n"}, "TEST DELETED", unit)
	})
	t.Run("a path removed from Implemented by", func(t *testing.T) {
		refused(t, files{
			other:      "package acceptance\n\nimport \"testing\"\n\nfunc TestADD001_Nothing(t *testing.T) {}\n",
			"TESTS.md": acceptedRegistry(other),
		}, "TEST CHANGED", accepted)
	})

	// Not a subtest: green before the code. A path added to Implemented by asks nothing.
	r, base := acquired(t)
	r.commit(files{
		other:      "package acceptance\n\nimport \"testing\"\n\nfunc TestADD001_More(t *testing.T) {}\n",
		"TESTS.md": acceptedRegistry(accepted + "`, `" + other),
	}, "test(add): another case")
	if code, out := r.rules(base); code != 0 {
		t.Errorf("a path added to Implemented by: exit %d, want 0:\n%s", code, out)
	}
}
