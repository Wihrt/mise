package acceptance

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestOUT002_ToolledRepoPasses(t *testing.T) {
	for _, profile := range []string{"go", "chart", "none"} {
		t.Run(profile, func(t *testing.T) {
			dir := tooledRepo(t, profile)
			if profile == "go" {
				t.Log("tracked:", strings.Fields(run1(t, dir, "git", "ls-files")))
				_, out, errOut := runBoth(t, dir, []string{"MISE_TRUSTED_CONFIG_PATHS=" + dir, "MISE_YES=1"}, "mise", "tasks", "ls")
				t.Log("mise tasks ls:\n" + out + errOut)
			}

			code, out := tooling(t, dir)
			for _, l := range lines(out) {
				if strings.HasPrefix(l, "MISSING") {
					t.Errorf("unexpected line %q:\n%s", l, out)
				}
			}
			ends(t, code, out, 0, "PASS")
		})
	}
}

func TestOUT003_EachMissingRequirementIsNamed(t *testing.T) {
	cases := []struct {
		name   string
		change func(t *testing.T, dir string)
		words  []string
	}{
		{"mise task check is missing", func(t *testing.T, dir string) {
			editMise(t, dir, "[tasks.check]", "[tasks.gate]")
		}, []string{"mise.toml", "check"}},
		{"a tool is not pinned exactly", func(t *testing.T, dir string) {
			editMise(t, dir, `jq = "1.8.2"`, `jq = "latest"`)
		}, []string{"jq"}},
		{"a task has no description", func(t *testing.T, dir string) {
			editTask(t, dir, "lint/go", "#MISE description=\"Layer rules of the Go code\"\n", "")
		}, []string{"lint:go", "description"}},
		{"MISE.md is absent", func(t *testing.T, dir string) {
			run1(t, dir, "git", "rm", "-q", "MISE.md")
		}, []string{"MISE.md"}},
		{"MISE.md is stale", func(t *testing.T, dir string) {
			edit(t, dir, "mise-tasks/test/unit", "Unit tests", "Unit tests, reworded")
		}, []string{"MISE.md"}},
		{"an argument is declared without env", func(t *testing.T, dir string) {
			editTask(t, dir, "test/acceptance", ` env="TEST_ENV"`, "")
		}, []string{"test:acceptance", "env"}},
		{"the adr-dir file is absent", func(t *testing.T, dir string) {
			run1(t, dir, "git", "rm", "-q", ".adr-dir", "docs/adr/.adr-dir")
		}, []string{".adr-dir"}},
		{"the first decision record is absent", func(t *testing.T, dir string) {
			run1(t, dir, "git", "rm", "-q", "docs/adr/0001-record-decisions.md")
		}, []string{"adr"}},
		{"docs/README.md is absent", func(t *testing.T, dir string) {
			run1(t, dir, "git", "rm", "-q", "docs/README.md")
		}, []string{"docs/README.md"}},
		{"the prek configuration is absent", func(t *testing.T, dir string) {
			run1(t, dir, "git", "rm", "-q", ".pre-commit-config.yaml")
		}, []string{"prek"}},
		{"prek is not pinned in tools", func(t *testing.T, dir string) {
			editMise(t, dir, "prek = \"0.5.10\"\n", "")
		}, []string{"prek"}},
		{"a local hook does not run mise", func(t *testing.T, dir string) {
			edit(t, dir, ".pre-commit-config.yaml", "      - id: mise-lint-go\n",
				"      - id: custom-lint\n        name: custom lint\n        entry: ./scripts/lint.sh\n        language: system\n      - id: mise-lint-go\n")
		}, []string{"custom-lint"}},
		{"no Renovate configuration", func(t *testing.T, dir string) {
			run1(t, dir, "git", "rm", "-q", "renovate.json")
		}, []string{"renovate"}},
		{"Renovate configuration without a validating hook", func(t *testing.T, dir string) {
			edit(t, dir, ".pre-commit-config.yaml",
				"  - repo: https://github.com/renovatebot/pre-commit-hooks\n    rev: 45.5.0\n    hooks:\n      - id: renovate-config-validator\n", "")
		}, []string{"renovate", "hook"}},
		{"a Makefile is tracked at the root", func(t *testing.T, dir string) {
			write(t, dir+"/Makefile", "all:\n\ttrue\n")
		}, []string{"Makefile"}},
		{"legacy tasks are declared", func(t *testing.T, dir string) {
			edit(t, dir, "stack.toml", "[tests.unit]", "[legacy]\ntasks = [\"Makefile: build, test, lint\"]\n\n[tests.unit]")
		}, []string{"legacy"}},
		{"a need names a task that does not exist", func(t *testing.T, dir string) {
			edit(t, dir, "stack.toml", "task = \"mutation\"", "task = \"mutation:nowhere\"")
		}, []string{"mutation"}},
		{"a need names a task that check does not reach", func(t *testing.T, dir string) {
			write(t, dir+"/mise-tasks/test/e2e", fileTask("End to end tests", ""))
			regenDocs(t, dir)
			edit(t, dir, "stack.toml", "task = \"test:acceptance\"", "task = \"test:e2e\"")
		}, []string{"acceptance"}},
		{"a task is called only by a script that check launches", func(t *testing.T, dir string) {
			write(t, dir+"/mise-tasks/gate", "#!/usr/bin/env bash\n#MISE description=\"Chain the steps\"\nbash scripts/all.sh\n")
			regenDocs(t, dir)
			editMise(t, dir, `{ tasks = ["mutation", "test:acceptance"] }`, `{ tasks = ["gate", "test:acceptance"] }`)
			write(t, dir+"/scripts/all.sh", "#!/bin/sh\nmise run mutation\n")
		}, []string{"mutation"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir := tooledRepo(t, "go")
			mutate(t, dir, func(dir string) { c.change(t, dir) })

			code, out := tooling(t, dir)
			if !missingLine(out, c.words...) {
				t.Errorf("no MISSING line contains %v:\n%s", c.words, out)
			}
			ends(t, code, out, 1, "FAIL")
		})
	}
}

func TestOUT006_PASS_ExceptionOfARequiredNeedIsAcceptedWithItsReason(t *testing.T) {
	const reason = "bibliotheque a paquets racine"
	dir := tooledRepo(t, "go")
	mutate(t, dir, func(dir string) {
		edit(t, dir, "stack.toml", "[tests.architecture]\ntask = \"lint:go\"\n\n", "")
		edit(t, dir, "stack.toml", "[tests.mutation]\ntask = \"mutation\"\n", "[tests.mutation]\ntask = \"mutation\"\n\n[exceptions]\narchitecture = \""+reason+"\"\n")
	})

	code, out := tooling(t, dir)
	if !hasLine(out, "ACCEPTED", "architecture", reason) {
		t.Errorf("no ACCEPTED line carries architecture and its reason:\n%s", out)
	}
	if missingLine(out) {
		t.Errorf("a MISSING line is printed:\n%s", out)
	}
	ends(t, code, out, 0, "PASS")
}

func TestOUT014_AnUntrackedToolingFileDoesNotCount(t *testing.T) {
	for _, name := range []string{"stack.toml", "MISE.md", "docs/README.md"} {
		t.Run(name, func(t *testing.T) {
			dir := tooledRepo(t, "go")
			run1(t, dir, "git", "rm", "-q", "--cached", name)
			if !exists(filepath.Join(dir, name)) {
				t.Fatalf("%s must stay on disk", name)
			}

			code, out := tooling(t, dir)
			if !hasLine(out, "MISSING", name) {
				t.Errorf("no MISSING line names %s:\n%s", name, out)
			}
			ends(t, code, out, 1, "FAIL")
		})
	}
}
