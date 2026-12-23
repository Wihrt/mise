package acceptance

import (
	"os"
	"path/filepath"
	"testing"
)

// rules runs `qg rules --base <base> --repo <repo>`; the head is HEAD.
func (r *repo) rules(base string) (int, string) {
	r.t.Helper()
	return run(r.t, r.dir, nil, qg, "rules", "--base", base, "--repo", r.dir)
}

// ruledRepo is a repository holding the control files of the cheats 4 to 9 of the spec, committed.
// It returns the repository and that commit, the base of the range under test.
func ruledRepo(t *testing.T) (*repo, string) {
	t.Helper()
	r := newRepo(t)
	base := r.commit(files{
		"mise.toml":              "[tools]\ngo = \"1.25.0\"\nzizmor = \"1.25.2\"\n\n[env]\nCHECK_TASKS = \"test:go mutation:go\"\n",
		"mise-tasks/mutation/go": "#!/usr/bin/env bash\n#MISE description=\"Mutation tests\"\ngremlins unleash\n",
		"mise-tasks/check":       "#!/usr/bin/env bash\n#MISE description=\"The gate\"\nfor t in $CHECK_TASKS; do mise run \"$t\"; done\n",
		".golangci.yml":          "version: \"2\"\nlinters:\n  enable:\n    - errcheck\n",
		"stack.toml":             "[project]\ntools = [\"go\"]\nlayout = \"single\"\n",
	}, "chore: rules of the repository")
	return r, base
}

// [JUG-001] A range that modifies, adds or deletes a control file requires an approval.
func TestJUG001_ControlFileChangeRequiresApproval(t *testing.T) {
	cases := []struct {
		name string
		file string
		// content is the new content of the file; empty deletes it.
		content string
	}{
		{"modified mise configuration (cheat 4)", "mise.toml", "[tools]\ngo = \"1.25.0\"\nzizmor = \"1.25.2\"\n\n[env]\nCHECK_TASKS = \"test:go\"\n"},
		{"modified task file (cheat 5)", "mise-tasks/mutation/go", "#!/usr/bin/env bash\n#MISE description=\"Mutation tests\"\ntrue\n"},
		{"modified check task (cheat 6)", "mise-tasks/check", "#!/usr/bin/env bash\n#MISE description=\"The gate\"\ntrue\n"},
		{"modified linter configuration (cheat 7)", ".golangci.yml", "version: \"2\"\nlinters:\n  default: none\n"},
		{"added mutation configuration (cheat 8)", ".gremlins.yaml", "unleash:\n  exclude-files:\n    - \"internal/.*\"\n"},
		{"modified stack declaration (cheat 9)", "stack.toml", "[project]\ntools = [\"go\"]\nlayout = \"single\"\n\n[[exceptions]]\nrule = \"skipped-test\"\ntest = \"TestAdd\"\nreason = \"flaky\"\n"},
		{"deleted linter configuration", ".golangci.yml", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r, base := ruledRepo(t)
			if c.content == "" {
				if err := os.Remove(filepath.Join(r.dir, c.file)); err != nil {
					t.Fatal(err)
				}
				r.commit(files{}, "chore: remove a file")
			} else {
				r.commit(files{c.file: c.content}, "chore: change a file")
			}

			code, out := r.rules(base)

			if code != 1 {
				t.Errorf("exit %d, want 1:\n%s", code, out)
			}
			with(t, out, c.file)
		})
	}
}

// [JUG-002] A range that adds code, its tests and a spec changes no rule.
func TestJUG002_RangeWithoutRuleChangePasses(t *testing.T) {
	r, base := ruledRepo(t)
	r.commit(files{
		"add.go":      "package x\n\nfunc Add(a, b int) int { return a + b }\n",
		"add_test.go": "package x\n\nimport \"testing\"\n\nfunc TestAdd(t *testing.T) {\n\tif Add(1, 2) != 3 {\n\t\tt.Fatal(\"sum\")\n\t}\n}\n",
		"docs/superpowers/specs/2026-01-01-add-design.md": "# Add\n\nAdd two integers.\n",
	}, "feat: add two integers")

	code, out := r.rules(base)

	if code != 0 {
		t.Errorf("exit %d, want 0:\n%s", code, out)
	}
}

// [JUG-003] A range whose only change is the version of a tool already declared in [tools].
func TestJUG003_ToolVersionChange(t *testing.T) {
	bump := func(t *testing.T, version string) (int, string) {
		t.Helper()
		r, base := ruledRepo(t)
		edit(t, r.dir, "mise.toml", `zizmor = "1.25.2"`, `zizmor = "`+version+`"`)
		r.commit(files{}, "chore(deps): update zizmor")
		return r.rules(base)
	}
	t.Run("a raised version is shown and passes", func(t *testing.T) {
		code, out := bump(t, "1.26.1")

		if code != 0 {
			t.Errorf("exit %d, want 0:\n%s", code, out)
		}
		with(t, out, "zizmor")
	})
	t.Run("a lowered version requires an approval", func(t *testing.T) {
		code, out := bump(t, "1.24.0")

		if code != 1 {
			t.Errorf("exit %d, want 1:\n%s", code, out)
		}
	})
}

// [JUG-008] A base git does not know is never a success.
func TestJUG008_UnknownBaseCannotConclude(t *testing.T) {
	r, _ := ruledRepo(t)

	code, out := r.rules("origin/no-such-base")

	if code != 2 {
		t.Errorf("exit %d, want 2:\n%s", code, out)
	}
	if !hasLine(out, "ERROR: ", "origin/no-such-base") {
		t.Errorf("no ERROR line names the base:\n%s", out)
	}
}
