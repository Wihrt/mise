package acceptance

import "testing"

// [CAT-007]
func TestCAT007_AGoRepoWithoutGremlinsFailsTheAudit(t *testing.T) {
	dir := tooledRepo(t, "go")
	mutate(t, dir, func(dir string) {
		editMise(t, dir, "\"github:go-gremlins/gremlins\" = \"0.5.0\"\n", "")
	})

	code, out := tooling(t, dir)
	ends(t, code, out, 1, "FAIL")
	if !hasLine(out, "MISSING", "gremlins", "go") {
		t.Errorf("no MISSING line names gremlins and go:\n%s", out)
	}
}

// [CAT-010]
func TestCAT010_APythonRepoWithoutPytestGremlinsFailsTheAudit(t *testing.T) {
	dir := tooledRepo(t, "none")
	withStack(t, dir, "tools = []", "tools = [\"python\"]")
	withMiseTools(t, dir, "uv = \"0.9.0\"\nruff = \"0.14.0\"\nty = \"0.0.1\"\n")
	mutate(t, dir, func(dir string) {
		write(t, dir+"/pyproject.toml", "[project]\nname = \"x\"\nversion = \"0.1.0\"\n\n[dependency-groups]\ndev = [\"pytest\"]\n")
		write(t, dir+"/src/x/__init__.py", "")
		write(t, dir+"/uv.lock", "version = 1\n")
		write(t, dir+"/mise-tasks/setup", "#!/usr/bin/env bash\n#MISE description=\"Install the environment\"\nuv sync --frozen\n")
	})

	code, out := tooling(t, dir)
	if code != 1 {
		t.Errorf("exit code = %d, want 1:\n%s", code, out)
	}
	if !hasLine(out, "MISSING", "pytest-gremlins", "python") {
		t.Errorf("no MISSING line names pytest-gremlins and python:\n%s", out)
	}
}

// [CAT-011]
func TestCAT011_AChartRepoWhoseSetupLacksHelmUnittestFailsTheAudit(t *testing.T) {
	dir := tooledRepo(t, "chart")
	mutate(t, dir, func(dir string) {
		write(t, dir+"/mise-tasks/setup", fileTask("Install the environment", ""))
		regenDocs(t, dir)
	})

	code, out := tooling(t, dir)
	if code != 1 {
		t.Errorf("exit code = %d, want 1:\n%s", code, out)
	}
	if !hasLine(out, "MISSING", "helm-unittest", "helm") {
		t.Errorf("no MISSING line names helm-unittest and helm:\n%s", out)
	}
}

// [CAT-012]
func TestCAT012_CheckNotReachingSetupFailsTheAudit(t *testing.T) {
	dir := tooledRepo(t, "go")
	mutate(t, dir, func(dir string) {
		edit(t, dir, "mise-tasks/check", "#MISE depends=[\"setup\"]\n", "")
		regenDocs(t, dir)
	})

	code, out := tooling(t, dir)
	if code != 1 {
		t.Errorf("exit code = %d, want 1:\n%s", code, out)
	}
	if !hasLine(out, "MISSING", "setup") {
		t.Errorf("no MISSING line names setup:\n%s", out)
	}
}
