package acceptance

import (
	"strings"
	"testing"
)

// crtSpec is a spec or a plan that defines the given criteria under the section of criteria.
func crtSpec(ids ...string) string {
	s := "# Design\n\n## Critères d'acceptation\n\n"
	for _, id := range ids {
		s += "### " + id + " — titre\n- **Étant donné** un état\n\n"
	}
	return s
}

// crtEntry is an entry of TESTS.md; impl is the text after "Implemented by:" (nil: no such line).
func crtEntry(id string, impl *string, extra ...string) string {
	s := "**" + id + " Titre**\n- Given a\n- When b\n- Then c\n"
	if impl != nil {
		s += "- Implemented by:" + *impl + "\n"
	}
	for _, e := range extra {
		s += e + "\n"
	}
	return s + "\n"
}

func implBy(path string) *string {
	s := " `" + path + "`"
	return &s
}

const crtRegistryHead = "# Registry\n\n"

// criteria runs `harness criteria --repo .` (and the extra arguments) in dir.
func criteria(t *testing.T, dir string, extra ...string) (int, string) {
	t.Helper()
	return run(t, dir, nil, harness, append([]string{"criteria", "--repo", "."}, extra...)...)
}

// naming reports whether a line of the output contains every word.
func naming(out string, words ...string) bool {
	for _, l := range lines(out) {
		if containsAll(l, words) {
			return true
		}
	}
	return false
}

func crtWantExit(t *testing.T, code, want int, out string) {
	t.Helper()
	if code != want {
		t.Errorf("exit %d, want %d:\n%s", code, want, out)
	}
}

// crtMissingFrom checks that a spec at specPath defining ABC-001 absent from TESTS.md fails and names both.
func crtMissingFrom(t *testing.T, specPath string) {
	t.Helper()
	dir := gitRepo(t, files{specPath: crtSpec("ABC-001"), "TESTS.md": crtRegistryHead})
	code, out := criteria(t, dir)
	crtWantExit(t, code, 1, out)
	if !naming(out, "ABC-001", specPath) {
		t.Errorf("no line names ABC-001 and %s:\n%s", specPath, out)
	}
}

// [CRT-001]
func TestCRT001_CriterionInSpecMissingFromRegistry(t *testing.T) {
	crtMissingFrom(t, "docs/superpowers/specs/x-design.md")
}

// [CRT-001]
func TestCRT001_CriterionInPlanMissingFromRegistry(t *testing.T) {
	crtMissingFrom(t, "docs/superpowers/plans/x-plan.md")
}

// [CRT-001]
func TestCRT001_CriterionInClaudeSpecMissingFromRegistry(t *testing.T) {
	crtMissingFrom(t, "claude/docs/specs/x-design.md")
}

// [CRT-002]
func TestCRT002_ReplacedCriterionIsAccepted(t *testing.T) {
	dir := gitRepo(t, files{
		"docs/superpowers/specs/x-design.md": crtSpec("ABC-001"),
		"TESTS.md":                           crtRegistryHead + crtEntry("ABC-002", implBy("tests/a_test.go"), "- Replaces: ABC-001"),
		"tests/a_test.go":                    "// [ABC-002]\n",
	})
	code, out := criteria(t, dir)
	crtWantExit(t, code, 0, out)
}

// [CRT-003]
func TestCRT003_EntryWithoutImplementedByLine(t *testing.T) {
	dir := gitRepo(t, files{"TESTS.md": crtRegistryHead + crtEntry("ABC-001", nil)})
	code, out := criteria(t, dir)
	crtWantExit(t, code, 1, out)
	if !hasLine(out, "TESTS.md:3:", "ABC-001") {
		t.Errorf("no line TESTS.md:3: naming ABC-001:\n%s", out)
	}
}

// [CRT-003]
func TestCRT003_EntryWithEmptyImplementedByLine(t *testing.T) {
	empty := ""
	dir := gitRepo(t, files{"TESTS.md": crtRegistryHead + crtEntry("ABC-001", &empty)})
	code, out := criteria(t, dir)
	crtWantExit(t, code, 1, out)
	if !hasLine(out, "TESTS.md:3:", "ABC-001") {
		t.Errorf("no line TESTS.md:3: naming ABC-001:\n%s", out)
	}
}

// [CRT-004]
func TestCRT004_NamedProofMustExistAndCiteTheEntry(t *testing.T) {
	registry := files{"TESTS.md": crtRegistryHead + crtEntry("ABC-001", implBy("tests/a_test.go"))}

	// The file exists but git does not track it.
	dir := gitRepo(t, registry)
	write(t, dir+"/tests/a_test.go", "// [ABC-001]\n")
	code, out := criteria(t, dir)
	crtWantExit(t, code, 1, out)
	if !naming(out, "tests/a_test.go") {
		t.Errorf("untracked proof: no line names tests/a_test.go:\n%s", out)
	}

	// Tracked, without the citation.
	dir = gitRepo(t, merge(registry, files{"tests/a_test.go": "// nothing\n"}))
	code, out = criteria(t, dir)
	crtWantExit(t, code, 1, out)
	if !naming(out, "tests/a_test.go", "ABC-001") {
		t.Errorf("uncited proof: no line names tests/a_test.go and ABC-001:\n%s", out)
	}

	// Tracked and citing.
	dir = gitRepo(t, merge(registry, files{"tests/a_test.go": "// [ABC-001]\n"}))
	code, out = criteria(t, dir)
	crtWantExit(t, code, 0, out)
}

// [CRT-005]
func TestCRT005_OrphanCitationFails(t *testing.T) {
	registry := files{
		"TESTS.md":        crtRegistryHead + crtEntry("ABC-001", implBy("tests/a_test.go")),
		"tests/a_test.go": "// [ABC-001]\n",
	}

	// Neither a Markdown citation nor an unknown prefix fails.
	dir := gitRepo(t, merge(registry, files{
		"docs/note.md": "see [ABC-099]\n",
		"tests/c.txt":  "[XYZ-001]\n",
	}))
	code, out := criteria(t, dir)
	crtWantExit(t, code, 0, out)

	// An orphan citation in a tracked non-Markdown file fails.
	dir = gitRepo(t, merge(registry, files{"tests/b.test.mjs": "// [ABC-099]\n"}))
	code, out = criteria(t, dir)
	crtWantExit(t, code, 1, out)
	if !naming(out, "tests/b.test.mjs", "ABC-099") {
		t.Errorf("no line names tests/b.test.mjs and ABC-099:\n%s", out)
	}
}

// [CRT-006]
func TestCRT006_RepositoryWithoutCriterionNorRegistryPasses(t *testing.T) {
	dir := gitRepo(t, files{"README.md": "# x\n"})
	code, out := criteria(t, dir)
	crtWantExit(t, code, 0, out)
}

// [CRT-006]
func TestCRT006_CriterionWithoutRegistryFails(t *testing.T) {
	dir := gitRepo(t, files{"docs/superpowers/specs/x-design.md": crtSpec("ABC-001")})
	code, out := criteria(t, dir)
	crtWantExit(t, code, 1, out)
}

// [CRT-006]
func TestCRT006_OutsideAGitRepositoryExitsWithTwo(t *testing.T) {
	dir := t.TempDir()
	code, out := criteria(t, dir)
	crtWantExit(t, code, 2, out)
}

// [CRT-009]
func TestCRT009_InconsistentRegistryFails(t *testing.T) {
	proof := files{"tests/a_test.go": "// [ABC-001] [ABC-002]\n"}
	cases := []struct {
		name     string
		registry string
		extra    files
	}{
		{"defined twice", crtEntry("ABC-001", implBy("tests/a_test.go")) + crtEntry("ABC-001", implBy("tests/a_test.go")), nil},
		{"entry and replaced", crtEntry("ABC-001", implBy("tests/a_test.go")) + crtEntry("ABC-002", implBy("tests/a_test.go"), "- Replaces: ABC-001"), nil},
		{"folder as proof", crtEntry("ABC-001", implBy("tests/dir")), files{"tests/dir/a_test.go": "// [ABC-001]\n"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir := gitRepo(t, merge(proof, c.extra, files{"TESTS.md": crtRegistryHead + c.registry}))
			code, out := criteria(t, dir)
			crtWantExit(t, code, 1, out)
			if !naming(out, "ABC-001") {
				t.Errorf("no line names ABC-001:\n%s", out)
			}
		})
	}
}

// crtBaseRepo commits f as the base of a repository and returns it with the base revision.
func crtBaseRepo(t *testing.T, f files) (*repo, string) {
	t.Helper()
	r := newRepo(t)
	r.wiring = files{}
	return r, r.commit(f, "base")
}

// [CRT-007]
func TestCRT007_BaseReportsOnlyWhatTheDiffTouches(t *testing.T) {
	r, base := crtBaseRepo(t, files{
		"TESTS.md":         crtRegistryHead + crtEntry("ABC-010", implBy("tests/p_test.go")),
		"tests/p_test.go":  "// [ABC-010]\n",
		"tests/a.test.mjs": "// [ABC-098]\n",
	})
	r.commit(files{"tests/b.test.mjs": "// [ABC-099]\n"}, "adds a violation")

	code, out := criteria(t, r.dir, "--base", base)
	crtWantExit(t, code, 1, out)
	if !naming(out, "tests/b.test.mjs") {
		t.Errorf("with --base, no line names tests/b.test.mjs:\n%s", out)
	}
	without(t, out, "tests/a.test.mjs")

	code, out = criteria(t, r.dir)
	crtWantExit(t, code, 1, out)
	with(t, out, "tests/a.test.mjs", "tests/b.test.mjs")
}

// [CRT-007]
func TestCRT007_BaseReportsLostCitationWithUnchangedRegistry(t *testing.T) {
	r, base := crtBaseRepo(t, files{
		"TESTS.md":        crtRegistryHead + crtEntry("ABC-001", implBy("tests/a_test.go")),
		"tests/a_test.go": "// [ABC-001]\n",
	})
	code, out := criteria(t, r.dir, "--base", base)
	crtWantExit(t, code, 0, out)

	r.commit(files{"tests/a_test.go": "// nothing\n"}, "drops the citation")
	code, out = criteria(t, r.dir, "--base", base)
	crtWantExit(t, code, 1, out)
	if !strings.Contains(out, "tests/a_test.go") {
		t.Errorf("no line names tests/a_test.go:\n%s", out)
	}
}
