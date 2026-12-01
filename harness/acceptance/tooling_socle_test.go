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
		req    string // the requirement the MISSING line starts with; "ERROR" for an unreadable declaration
		words  []string
	}{
		{"mise task check is missing", func(t *testing.T, dir string) {
			editMise(t, dir, "[tasks.check]", "[tasks.gate]")
		}, "mise.toml", []string{"mise.toml", "check"}},
		{"a tool is not pinned exactly", func(t *testing.T, dir string) {
			editMise(t, dir, `jq = "1.8.2"`, `jq = "latest"`)
		}, "tools", []string{"jq"}},
		{"a task has no description", func(t *testing.T, dir string) {
			editTask(t, dir, "lint/go", "#MISE description=\"Layer rules of the Go code\"\n", "")
		}, "tasks", []string{"lint:go", "description"}},
		{"MISE.md is absent", func(t *testing.T, dir string) {
			run1(t, dir, "git", "rm", "-q", "MISE.md")
		}, "tasks", []string{"MISE.md"}},
		{"MISE.md is stale", func(t *testing.T, dir string) {
			edit(t, dir, "mise-tasks/test/unit", "Unit tests", "Unit tests, reworded")
		}, "tasks", []string{"MISE.md"}},
		{"an argument is declared without env", func(t *testing.T, dir string) {
			editTask(t, dir, "test/acceptance", ` env="TEST_ENV"`, "")
		}, "arguments", []string{"test:acceptance", "env"}},
		{"the adr-dir file is absent", func(t *testing.T, dir string) {
			run1(t, dir, "git", "rm", "-q", ".adr-dir", "docs/adr/.adr-dir")
		}, "adr", []string{".adr-dir"}},
		{"the first decision record is absent", func(t *testing.T, dir string) {
			run1(t, dir, "git", "rm", "-q", "docs/adr/0001-record-decisions.md")
		}, "adr", []string{"adr"}},
		{"docs/README.md is absent", func(t *testing.T, dir string) {
			run1(t, dir, "git", "rm", "-q", "docs/README.md")
		}, "docs/README.md", []string{"docs/README.md"}},
		{"the prek configuration is absent", func(t *testing.T, dir string) {
			run1(t, dir, "git", "rm", "-q", ".pre-commit-config.yaml")
		}, "prek", []string{"prek"}},
		{"prek is not pinned in tools", func(t *testing.T, dir string) {
			editMise(t, dir, "prek = \"0.5.10\"\n", "")
		}, "prek", []string{"prek"}},
		{"a local hook does not run mise", func(t *testing.T, dir string) {
			edit(t, dir, ".pre-commit-config.yaml", "      - id: mise-lint-go\n",
				"      - id: custom-lint\n        name: custom lint\n        entry: ./scripts/lint.sh\n        language: system\n      - id: mise-lint-go\n")
		}, "hooks", []string{"custom-lint"}},
		{"no Renovate configuration", func(t *testing.T, dir string) {
			run1(t, dir, "git", "rm", "-q", "renovate.json")
		}, "renovate", []string{"renovate"}},
		{"Renovate configuration without a validating hook", func(t *testing.T, dir string) {
			edit(t, dir, ".pre-commit-config.yaml",
				"  - repo: https://github.com/renovatebot/pre-commit-hooks\n    rev: 45.5.0\n    hooks:\n      - id: renovate-config-validator\n", "")
		}, "renovate", []string{"renovate", "hook"}},
		{"a Makefile is tracked at the root", func(t *testing.T, dir string) {
			write(t, dir+"/Makefile", "all:\n\ttrue\n")
		}, "legacy", []string{"Makefile"}},
		{"legacy tasks are declared", func(t *testing.T, dir string) {
			edit(t, dir, "stack.toml", "[tests.unit]", "[legacy]\ntasks = [\"Makefile: build, test, lint\"]\n\n[tests.unit]")
		}, "legacy", []string{"legacy"}},
		{"a need names a task that does not exist", func(t *testing.T, dir string) {
			edit(t, dir, "stack.toml", "task = \"mutation\"", "task = \"mutation:nowhere\"")
		}, "mutation", []string{"mutation"}},
		{"a need names a task that check does not reach", func(t *testing.T, dir string) {
			write(t, dir+"/mise-tasks/test/e2e", fileTask("End to end tests", ""))
			regenDocs(t, dir)
			edit(t, dir, "stack.toml", "task = \"test:acceptance\"", "task = \"test:e2e\"")
		}, "acceptance", []string{"acceptance"}},
		{"a task is called only by a script that check launches", func(t *testing.T, dir string) {
			write(t, dir+"/mise-tasks/gate", "#!/usr/bin/env bash\n#MISE description=\"Chain the steps\"\nbash scripts/all.sh\n")
			regenDocs(t, dir)
			editMise(t, dir, `{ tasks = ["mutation", "test:acceptance"] }`, `{ tasks = ["gate", "test:acceptance"] }`)
			write(t, dir+"/scripts/all.sh", "#!/bin/sh\nmise run mutation\n")
		}, "mutation", []string{"mutation"}},
		{"an unknown key in stack.toml", func(t *testing.T, dir string) {
			edit(t, dir, "stack.toml", "layout = \"single\"\n", "layout = \"single\"\nflavour = \"x\"\n")
		}, "ERROR", nil},
		{"an unknown value in stack.toml", func(t *testing.T, dir string) {
			edit(t, dir, "stack.toml", "layout = \"single\"", "layout = \"triple\"")
		}, "ERROR", nil},
		{"a Dockerfile without docker in packages", func(t *testing.T, dir string) {
			write(t, dir+"/Dockerfile", "FROM scratch\n")
		}, "declaration", []string{"Dockerfile", "docker"}},
		{"a Chart.yaml without helm in packages", func(t *testing.T, dir string) {
			write(t, dir+"/deploy/Chart.yaml", "apiVersion: v2\nname: x\nversion: 0.1.0\n")
		}, "declaration", []string{"Chart.yaml", "helm"}},
		{"monorepo_root without layout monorepo", func(t *testing.T, dir string) {
			write(t, dir+"/svc/README.md", "x\n")
			edit(t, dir, "mise.toml", "[tools]", "monorepo_root = true\n\n[monorepo]\nconfig_roots = [\"svc\"]\n\n[tools]")
			regenDocs(t, dir)
		}, "declaration", []string{"monorepo"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir := tooledRepo(t, "go")
			mutate(t, dir, func(dir string) { c.change(t, dir) })

			code, out := tooling(t, dir)
			wantCode, prefix := 1, "MISSING "+c.req+":"
			if c.req == "ERROR" {
				wantCode, prefix = 2, "ERROR"
			}
			if !requirementLine(out, prefix, c.words...) {
				t.Errorf("no line starts with %q and contains %v:\n%s", prefix, c.words, out)
			}
			ends(t, code, out, wantCode, "FAIL")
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
