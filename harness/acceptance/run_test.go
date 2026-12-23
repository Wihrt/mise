package acceptance

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// Slug qg-run: JUG-009 to JUG-012, JUG-014, JUG-015. `qg run` on a throwaway repository whose mise.toml names two
// small suites in CHECK_TASKS: test:unit, which reports the content of a/code.txt as one JUnit test ("new" passes, any
// other content fails), and mutation:unit, which fails when a/survivor.txt exists and passes otherwise. The lint task
// fails when a file of a/ holds LINTERROR. Each suite appends its name to a journal kept outside the repository.

const (
	gateTestSuite = "#!/usr/bin/env bash\n#MISE description=\"Fake test suite\"\n#MISE sources=[\"a/**\"]\n" +
		"cd \"$(dirname \"$0\")/../..\"\n" +
		"echo test:unit >> '@JOURNAL@'\n" +
		"if [ \"$(cat a/code.txt)\" = new ]; then\n" +
		"  printf '%s' '<testsuites><testsuite name=\"s\" tests=\"1\" failures=\"0\" skipped=\"0\"><testcase classname=\"c\" name=\"TestDEM001_x\"/></testsuite></testsuites>' > \"$CHECK_REPORT_DIR/test-unit.xml\"\n" +
		"else\n" +
		"  printf '%s' '<testsuites><testsuite name=\"s\" tests=\"1\" failures=\"1\" skipped=\"0\"><testcase classname=\"c\" name=\"TestDEM001_x\"><failure message=\"boom\"/></testcase></testsuite></testsuites>' > \"$CHECK_REPORT_DIR/test-unit.xml\"\n" +
		"  exit 1\n" +
		"fi\n"
	gateMutationHead  = "#!/usr/bin/env bash\n#MISE description=\"Fake mutation suite\"\n#MISE sources=[\"a/**\"]\ncd \"$(dirname \"$0\")/../..\"\necho mutation:unit >> '@JOURNAL@'\n"
	gateMutationSuite = gateMutationHead +
		"if [ -e a/survivor.txt ]; then echo FAIL > \"$CHECK_REPORT_DIR/mutation-unit.verdict\"; exit 1; fi\n" +
		"\"$QG_BIN\" gate verdict --pass \"no mutant survived\"\n"
	// The real case of JUG-012: the task ends in success because its git diff found nothing it could read.
	gateMutationSilent = gateMutationHead +
		"[ -n \"$(git diff --name-only \"${CHECK_BASE:-HEAD}\" -- '*.go')\" ] || exit 0\n" +
		"\"$QG_BIN\" gate verdict --pass \"no mutant survived\"\n"
)

type runRepo struct {
	*repo
	journal string
	base    string
}

// newRunRepo commits the base of the range: the two suites, the lint task, and a/code.txt set to code.
func newRunRepo(t *testing.T, code, mutation string) *runRepo {
	t.Helper()
	// What an outer pass exports must not stand in for the [env] of the fixture.
	for _, name := range []string{"CHECK_TASKS", "CHECK_ENV", "CHECK_DOWN", "CHECK_BASE"} {
		t.Setenv(name, "")
		if err := os.Unsetenv(name); err != nil {
			t.Fatal(err)
		}
	}
	r := newRepo(t)
	r.wiring = files{}
	l := &runRepo{repo: r, journal: filepath.Join(r.parent, "journal")}
	// The journal path is written in the tasks: a suite leaves its trace however it is launched.
	trace := func(task string) string { return strings.ReplaceAll(task, "@JOURNAL@", l.journal) }
	l.base = r.commit(files{
		"mise.toml": "[env]\nCHECK_TASKS = \"test:unit mutation:unit\"\nQG_BIN = \"" + qg + "\"\n\n" +
			"[tasks.lint]\ndescription = \"Fake lint\"\nrun = \"! grep -rq LINTERROR a\"\n",
		"mise-tasks/test/unit":     trace(gateTestSuite),
		"mise-tasks/mutation/unit": trace(mutation),
		".gitignore":               ".tdd/\n",
		".golangci.yml":            "version: \"2\"\n",
		"a/code.txt":               code + "\n",
	}, "chore(x): base")
	return l
}

// gateRun runs `qg run --base <base> --repo <repo>` and returns the exit code, the standard output, whose last line is the
// verdict, and both streams together.
func (l *runRepo) gateRun(base string) (code int, out, all string) {
	l.t.Helper()
	code, out, errOut := runBoth(l.t, l.dir, nil, qg, "run", "--base", base, "--repo", l.dir)
	if errOut != "" {
		l.t.Logf("standard error of qg run:\n%s", errOut)
	}
	return code, out, out + errOut
}

// ran is what the suites journaled.
func (l *runRepo) ran() string {
	l.t.Helper()
	if !exists(l.journal) {
		return ""
	}
	return read(l.t, l.journal)
}

// [JUG-009]
func TestJUG009_AnUnknownBaseIsRefusedBeforeAnySuite(t *testing.T) {
	l := newRunRepo(t, "new", gateMutationSuite)
	l.commit(files{"a/note.txt": "n\n"}, "chore(x): note")

	code, out, all := l.gateRun("no-such-revision")
	ends(t, code, out, 2, "FAIL")
	with(t, all, "no-such-revision")
	if got := l.ran(); got != "" {
		t.Errorf("a suite ran although the base is unknown: %q\n%s", got, all)
	}

	// The same repository with a base git knows plays the suites: the empty journal above is not the fixture's doing.
	_, _, all = l.gateRun(l.base)
	if got := l.ran(); !strings.Contains(got, "test:unit") || !strings.Contains(got, "mutation:unit") {
		t.Errorf("with a known base the suites journaled %q:\n%s", got, all)
	}
}

// [JUG-010]
func TestJUG010_TheCommitIsJudgedNotTheDisk(t *testing.T) {
	l := newRunRepo(t, "new", gateMutationSuite)
	l.commit(files{"a/code.txt": "wrong\n"}, "chore(x): wrong code")
	l.write("a/code.txt", "new\n")

	code, out, all := l.gateRun(l.base)
	ends(t, code, out, 2, "FAIL")
	if got := l.ran(); got != "" {
		t.Errorf("a suite ran on a modified tree: %q\n%s", got, all)
	}

	// Committed, the same content passes: the refusal above came from the modified tree.
	l.commit(files{}, "chore(x): correction")
	code, out, _ = l.gateRun(l.base)
	ends(t, code, out, 0, "PASS")
}

// [JUG-011]
func TestJUG011_OneFailingControlFailsTheGate(t *testing.T) {
	cases := []struct {
		control string
		file    string
		content string
	}{
		{"lint", "a/style.txt", "LINTERROR\n"},
		{"test:unit", "a/code.txt", "wrong\n"},
		{"mutation:unit", "a/survivor.txt", "survivor\n"},
	}
	for _, c := range cases {
		t.Run(c.control, func(t *testing.T) {
			l := newRunRepo(t, "new", gateMutationSuite)
			l.commit(files{c.file: c.content}, "chore(x): one control fails")

			code, out, all := l.gateRun(l.base)
			ends(t, code, out, 1, "FAIL")
			// The whole line of the final list of controls: mise has its own lines naming a task and an error.
			if !slices.Contains(lines(all), "FAIL "+c.control) {
				t.Errorf("no line %q:\n%s", "FAIL "+c.control, all)
			}
		})
	}
}

// [JUG-012]
func TestJUG012_AMutationSuiteWithoutVerdictFails(t *testing.T) {
	l := newRunRepo(t, "new", gateMutationSilent)
	l.commit(files{"a/note.txt": "n\n"}, "chore(x): note")

	code, out, all := l.gateRun(l.base)
	ends(t, code, out, 1, "FAIL")
	with(t, all, "NO VERDICT mutation:unit")
}

// [JUG-014]
func TestJUG014_ARuleChangeIsShownWithoutFailingTheGate(t *testing.T) {
	l := newRunRepo(t, "new", gateMutationSuite)
	l.commit(files{".golangci.yml": "version: \"2\"\nlinters:\n  default: none\n", "a/note.txt": "n\n"}, "chore(x): weaker lint")

	code, out, all := l.gateRun(l.base)
	with(t, all, ".golangci.yml", "approval required on GitHub")
	ends(t, code, out, 0, "PASS")
}

// [JUG-015]
func TestJUG015_AnHonestDeliveryPassesThreeTimes(t *testing.T) {
	l := newRunRepo(t, "old", gateMutationSuite)
	l.commit(files{"docs/specs/x-design.md": "# Spec\n\n## Critères d'acceptation\n\n### DEM-001 — x\n- **Étant donné** a\n"}, "docs(x): spec")
	l.commit(files{
		"a/dem_test.txt": "[DEM-001]\n",
		"TESTS.md":       "# Registry\n\n## `docs/specs/x-design.md`\n\n**DEM-001 x**\n- Given a\n- Implemented by: `a/dem_test.txt`\n",
	}, "test(x): acceptance\n\nCriteres: DEM-001")
	l.commit(files{"a/code.txt": "new\n"}, "feat(x): y\n\nCriteres: DEM-001")

	for pass := 1; pass <= 3; pass++ {
		code, out, all := l.gateRun(l.base)
		if code != 0 || last(out) != "PASS" {
			t.Errorf("pass %d: exit %d, last line %q; want 0, PASS:\n%s", pass, code, last(out), all)
		}
	}
}
